"""Mac-only, read-only history projections. No catalog or user messages on disk."""
import base64
import hashlib
import json
import os
import re
from collections import OrderedDict
import library

DAY = 86400000
MAX_SCAN = 256 << 20
MAX_BODY = 700 << 10
ERRORS = (ValueError, OSError, RuntimeError, TypeError, KeyError, IndexError, AttributeError, OverflowError)
SKIP = ("<send_user_message_question_reply>", "<environment_context>", "<instructions>",
        "# AGENTS.md instructions", "<codex_delegation>", "<system_reminder>")
IMAGE = re.compile(r"^data:image/(?:png|jpeg|webp|heic);base64,")
# Only the outer rollout envelope. Never treat a nested replacement_history
# message (or a string inside an ordinary event) as a timeline event.
COMPACTED = re.compile(rb'^\s*\{\s*(?:"timestamp"\s*:\s*"[^"\\]*"\s*,\s*)?"type"\s*:\s*"compacted"\s*[,}]')


def handles(op, key):
    return isinstance(key, str) and ((op == "history" and key.startswith(("t1:", "p1:"))) or
                                    (op in ("tiny", "preview") and key.startswith("tm")))


def tag(*parts):
    return hashlib.sha256(json.dumps(parts, separators=(",", ":")).encode()).hexdigest()[:32]


def edge(fd, size):
    return hashlib.sha256(os.pread(fd, min(size, 512), max(0, size-512))).digest()


def visible(text):
    # Do not convert Markdown in user text into a file or network permission.
    text = library.LINK.sub(lambda m: m[2], library.without_annotations(text))
    return "\n".join(library.scrub(line) for line in text.split("\n"))


def spans(fd, start, end):
    """Reverse JSONL offsets without copying unrelated large image/tool records."""
    limit = end
    while end > start:
        pos = max(start, end - (512 << 10))
        block = os.pread(fd, end - pos, pos)
        if len(block) != end - pos:
            raise ValueError("short read")
        stop = len(block)
        while stop:
            sep = block.rfind(b"\n", 0, stop)
            if sep < 0 and pos != start:
                break
            offset = pos + sep + 1
            if limit > offset:
                yield offset, limit - offset
            limit = offset
            stop = max(0, sep)
        end = pos


def record(fd, offset, length):
    head = os.pread(fd, min(length, 512), offset)
    if not head.strip() and length <= 512:
        return
    # Compaction replaces the model's context, not the visible task lifecycle.
    # Skip large summaries without decoding or retaining their private contents.
    if COMPACTED.match(head):
        return
    # Other user-role entries include injected context, not verified prompts.
    if b'"response_item"' in head[:140]:
        if b'"assistant"' not in head or length > 300000:
            return
    elif b'"event_msg"' not in head[:140]:
        if b'"turn_context"' in head[:140] or b'"session_meta"' in head[:140]:
            return
        if length > 300000:
            raise ValueError("unknown boundary")
    if length > 300000 and not (b'"UserMessage"' in head or b'"user_message"' in head):
        if b'"event_msg"' in head and (b'"item_completed"' in head or b'"token_count"' in head):
            return
        raise ValueError("oversize event")
    if length > 64 << 20:
        raise ValueError("oversize input")
    obj = json.loads(os.pread(fd, length, offset))
    p = obj["payload"]
    if obj["type"] == "response_item":
        if (p.get("type") != "message" or p.get("role") != "assistant" or
                p.get("phase") not in ("commentary", "final_answer")):
            return
        p = dict(type="agent_message", phase=p["phase"], turn_id=p.get("turn_id"),
                 message="\n".join(x["text"] for x in p["content"] if x.get("type") == "output_text"))
    elif obj["type"] != "event_msg":
        return
    kind = p.get("type")
    if kind in ("thread_rolled_back", "thread_rollback"):
        raise ValueError("branch boundary")
    if kind == "context_compacted":
        return
    if kind == "item_completed" and p.get("item", {}).get("type") != "UserMessage":
        return
    if kind not in library.BOUNDARIES and kind not in ("item_completed", "user_message", "agent_message"):
        return
    return p, library.instant(obj["timestamp"])


class Index:
    """One visible thread, newest segment first. Extend only when explicitly read."""
    def __init__(self, scope, src):
        self.scope = scope
        self.path, _, self.cwd, self.tid = src
        self.session = tag(scope, self.tid)
        self.version = None
        self.segments = []
        self.photos = {}
        self.before = 0
        self.scanned = 0

    def entry(self, text, stamp, refs):
        ids = []
        for ref in refs:
            key = "tm" + tag(self.session, stamp, str(ref))[:30]
            self.photos[key] = ref
            if key not in ids:
                ids.append(key)
        return dict(Time=stamp, Text=visible(text), Images=ids)

    def output(self, raw, stamp):
        text = library.redact_code(raw)
        refs = []
        for match in library.LINK.finditer(text):
            ref = library.image_ref(match[3].removeprefix("sandbox:"), self.cwd, self.tid)
            if ref and ref not in refs:
                refs.append(ref)
            if len(refs) >= 6:
                break
        return self.entry(text[:65536], stamp, refs)

    def prompt(self, p, stamp, offset, length, turn):
        parts = library.prompt_parts(p, turn, self.tid)
        if not parts:
            raise ValueError("unverified input")
        raw, local, urls, uid = parts
        if not isinstance(raw, str) or len(raw) > 65536:
            raise ValueError("invalid input")
        if raw.lstrip().startswith(SKIP):
            return
        refs = []
        for name in local[:8] if isinstance(local, list) else []:
            ref = library.image_ref(name, self.cwd, self.tid) if isinstance(name, str) else None
            if ref and ref not in refs:
                refs.append(ref)
        for i, url in enumerate(urls[:8] if isinstance(urls, list) else []):
            if isinstance(url, str) and IMAGE.match(url) and len(url) <= 16 << 20:
                # Keep only a locator. Decode user images solely on a media request.
                refs.append((offset, length, i, hashlib.sha256(url.encode()).hexdigest()))
        entry = self.entry(raw, stamp, refs)
        if not entry["Text"].strip() and not entry["Images"]:
            raise ValueError("empty input")
        return uid, entry

    def apply(self, part, stamp, offset, length):
        kind = part["type"]
        if part.get("thread_id") not in (None, self.tid) or part.get("turn_id") not in (None, self.turn):
            raise ValueError("mismatched event")
        if self.terminal:
            raise ValueError("unexpected event after terminal")
        if kind in ("item_completed", "user_message"):
            data = self.prompt(part, stamp, offset, length, self.turn)
            if not data:
                return
            uid, prompt = data
            if uid and uid in self.seen:
                return
            if uid:
                self.seen.add(uid)
            prev = self.segments[0] if self.segments and self.segments[0]["State"] == "running" else None
            # Pair the two log representations, never deduplicate two genuine submissions.
            fingerprint = (prompt["Text"], [self.photos[k][-1] if isinstance(self.photos[k][0], int)
                                             else self.photos[k] for k in prompt["Images"]])
            if prev and self.last and self.last[0] != kind and self.last[1] == fingerprint:
                self.last = None
                return
            self.last = kind, fingerprint
            if prev:
                prev["State"] = "continued"
                prev["EndedAt"] = (prev["Updates"] or [prev["Prompt"]])[-1]["Time"]
            self.segments.insert(0, dict(Segment=tag(self.session, self.turn, uid, offset, stamp),
                                         State="running", StartedAt=stamp, EndedAt=0,
                                         ExpiresAt=stamp+DAY, Prompt=prompt, Updates=[]))
            self.final = None
            if len(self.segments) > 512:
                raise ValueError("history limit")
            return
        if kind in library.BOUNDARIES:
            if part.get("turn_id") != self.turn or kind == "task_started":
                raise ValueError("bad boundary")
            self.terminal = True
        if not self.segments or self.segments[0]["State"] != "running":
            return
        seg = self.segments[0]
        if kind == "agent_message":
            if part.get("role", "assistant") != "assistant" or part.get("phase") not in (None,"commentary","final_answer"):
                return
            item = self.output(part.get("message") or "", stamp)
            if part.get("phase") == "final_answer":
                self.final = item
            elif item["Text"] or item["Images"]:
                updates = seg["Updates"]
                if not updates or (updates[-1]["Text"],updates[-1]["Images"]) != (item["Text"],item["Images"]):
                    updates.append(item)
                    del updates[:-40]
                    while len(updates) > 1 and sum(len(u["Text"]) for u in updates) > 95000:
                        del updates[0]
            return
        if self.terminal:
            seg["EndedAt"] = stamp
            if kind == "task_complete":
                seg["State"] = "completed"
                raw = part.get("last_agent_message")
                result = self.output(raw, stamp) if isinstance(raw,str) and raw.strip() else self.final
                if result:
                    seg["Result"] = result
                    # Completion adds a result; it does not erase public progress.
                    # Keep the full normal window, bounded so prompt+result still
                    # fit the existing 700 KiB page even for multi-byte text.
                    while seg["Updates"] and sum(len(u["Text"].encode()) for u in seg["Updates"])>128<<10:
                        del seg["Updates"][0]
                        seg["ProgressTruncated"]=True
            else:
                seg["State"] = "interrupted"

    def scan_turn(self, fd, end, target=None):
        # First locate a complete lifecycle, then project its events in order.
        locations = []
        for off, length in spans(fd, max(0, end-MAX_SCAN), end):
            self.scanned += length
            head = os.pread(fd, min(length, 512), off)
            if b'"task_started"' in head and b'"event_msg"' in head[:140]:
                event = record(fd, off, length)
                if event and event[0]["type"] == "task_started":
                    turn = event[0].get("turn_id")
                    if (not turn or (target and turn != target) or
                            event[0].get("thread_id") not in (None, self.tid)):
                        raise ValueError("wrong lifecycle")
                    self.turn, self.before = turn, off
                    self.seen, self.last, self.final, self.terminal = set(), None, None, False
                    break
            if len(locations) >= 100000:
                raise ValueError("too many events")
            locations.append((off,length))
        else:
            raise ValueError("unknown beginning")
        for off, length in reversed(locations):
            event = record(fd, off, length)
            if event:
                self.apply(*event, off, length)
        if not self.segments or (not target and not self.terminal):
            raise ValueError("unverified turn")

    def refresh(self, fd, version, turn):
        if self.version == version and self.turn == turn:
            return
        size = version[2]
        if not size or os.pread(fd, 1, size-1) != b"\n":
            raise ValueError("incomplete tail")
        if self.version and self.turn == turn and self.version[:2] == version[:2] and self.version[2] < size:
            prior = self.version[2]
            if size-prior <= MAX_SCAN and edge(fd, prior) == self.edge:
                appended = []
                for loc in spans(fd, prior, size):
                    if len(appended) >= 100000:
                        raise ValueError("too many events")
                    appended.append(loc)
                for off, length in reversed(appended):
                    self.scanned += length
                    event = record(fd, off, length)
                    if event:
                        self.apply(*event, off, length)
                self.version = version
                self.edge = edge(fd, size)
                return
        self.segments, self.photos = [], {}
        self.scan_turn(fd, size, turn)
        self.version = version
        self.edge = edge(fd, size)
        self.turns = {self.turn}

    def older(self, fd, now):
        if not self.before or len(self.segments) >= 512:
            return False
        previous = Index(self.scope, (self.path, None, self.cwd, self.tid))
        try:
            previous.scan_turn(fd, self.before)
            if previous.turn in self.turns or previous.segments[0]["ExpiresAt"] <= now:
                raise ValueError("old or repeated turn")
        except ERRORS:
            self.before = 0
            return False
        self.before = previous.before
        self.turns.add(previous.turn)
        self.scanned += previous.scanned
        self.segments.extend(previous.segments)
        self.photos.update(previous.photos)
        return True

    def page(self, fd, row, cursor, now):
        def version(seg):
            return tag(seg["Segment"],seg["Prompt"],seg["Updates"],seg.get("Result"),
                       seg["State"],seg["EndedAt"])

        def link(index):
            seg = self.segments[index]
            return self.session[:12] + tag(self.segments[index-1]["Segment"],seg["Segment"],version(seg))[:20]

        index = 0
        start = self.scanned
        if cursor:
            # Resolve a cached link after a service restart, only within the
            # freshly re-authorized visible thread and its contiguous chain.
            while True:
                index += 1
                if index == len(self.segments) and (self.scanned-start >= MAX_SCAN or not self.older(fd,now)):
                    raise ValueError("expired cursor")
                if self.segments[index]["ExpiresAt"] <= now:
                    raise ValueError("expired segment")
                if link(index) == cursor:
                    break
        seg = self.segments[index]
        if seg["ExpiresAt"] <= now or seg["StartedAt"] > now+60000:
            raise ValueError("outside window")
        body = dict(seg, Session=self.session, Version=version(seg), Conversation=row["Conversation"],
                    Round=row["Round"], Revision=row["revision"])
        if index+1 < len(self.segments) or self.older(fd,now):
            older = self.segments[index+1]
            if now < older["ExpiresAt"] and older["StartedAt"] <= now+60000:
                body.update(Previous=older["Segment"],PreviousVersion=version(older),Cursor=link(index+1))
                if older["State"] == "continued":
                    # The phone may have seen this exact content before a steer
                    # closed the segment. Never promote a stale progress snapshot.
                    body["PreviousOpenVersion"] = version(dict(older, State="running", EndedAt=0))
        raw = json.dumps(body,ensure_ascii=False,separators=(",",":"))
        if len(raw.encode()) > MAX_BODY:
            raise ValueError("too large")
        return dict(Status="ok",Body=raw)

    def media(self, fd, op, key, now, render):
        for segment in self.segments:
            if segment["ExpiresAt"] <= now:
                continue
            items = [segment["Prompt"],*segment["Updates"],segment.get("Result",{})]
            if any(key in item.get("Images",()) for item in items):
                break
        else:
            raise ValueError("expired media")
        ref = self.photos[key]
        if isinstance(ref[0],int):
            offset, length, i, digest = ref
            p, _ = record(fd, offset, length)
            parts = library.prompt_parts(p,p.get("turn_id"),self.tid)
            url = parts[2][i]
            if not IMAGE.match(url) or hashlib.sha256(url.encode()).hexdigest() != digest:
                raise ValueError("image changed")
            ref = base64.b64decode(url.partition(",")[2],validate=True)
        elif library.image_ref(str(ref[0]),self.cwd,self.tid) != ref:
            raise ValueError("source changed")
        data = render(key,ref,"preview" if op=="preview" else "thumbs")
        if data is None:return dict(Status="notReady")
        if not data:
            raise ValueError("unavailable")
        return dict(Status="ok",Images={key:base64.b64encode(data).decode()})


class Reader:
    def __init__(self):
        self.active = OrderedDict()
        self.scope = ""

    def request(self, ev, lib, rows):
        key, op, scope = ev["ID"], ev["Op"], ev.get("Value","")
        if not re.fullmatch(r"[0-9a-f]{64}",scope):
            return dict(Status="denied")
        if scope != self.scope:
            self.active.clear()
            self.scope = scope
        try:
            now = library.millis()
            visible = {}
            for row in rows:
                src = lib.rounds.get(row.get("Round"))
                if src:
                    visible[tag(scope,src[3])] = row,src
            for ident in list(self.active):
                if ident not in visible:
                    del self.active[ident]
            cursor = None
            if op != "history":
                ident, = [s for s,idx in self.active.items() if key in idx.photos]
            elif key.startswith("p1:"):
                cursor = key[3:]
                ident, = [s for s in visible if s.startswith(cursor[:12])]
            else:
                ident, = [s for s,(r,_) in visible.items() if r["revision"]==key[3:]]
            row, src = visible[ident]
            path, turn, cwd, _ = src
            version = lib.watched.get(path)
            if not version or library.file_version(path) != version:
                raise ValueError("outdated projection")
            with open(path,"rb",opener=lambda name,flags:os.open(name,flags|os.O_NOFOLLOW)) as stream:
                fd = stream.fileno()
                stat = os.fstat(fd)
                if (stat.st_dev,stat.st_ino,stat.st_size) != version[:3]:
                    raise ValueError("rotated")
                # Leave the last verified index in place while a record is being
                # written. Return no stale page and recheck the edge on retry.
                if not stat.st_size or os.pread(fd,1,stat.st_size-1) != b"\n":
                    return dict(Status="expired")
                idx = self.active.pop(ident,None)
                if not idx or idx.path != path or idx.cwd != cwd:
                    idx = Index(scope,src)
                idx.refresh(fd,version,turn)
                if op == "history":
                    result = idx.page(fd,row,cursor,now)
                else:
                    result = idx.media(fd,op,key,now,lib.render)
                if library.file_version(path) != version:
                    raise ValueError("retry changed projection")
            self.active[ident] = idx
            if len(self.active)>4:
                self.active.popitem(last=False)
            return result
        except ERRORS:
            return dict(Status="expired")
