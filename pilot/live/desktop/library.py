"""Read bounded tails of desktop rollouts. Media IDs are local to a single consent."""
import tempfile, base64, concurrent.futures, contextlib, datetime, fcntl, json, os, re, secrets, sqlite3, stat, subprocess, time
from pathlib import Path
from urllib.parse import unquote, urlsplit
import hashlib

ROOT=Path(__file__).resolve().parent
OUT=ROOT.parent/"Helpers"
HOME=Path.home()
CODEX=HOME/".codex"
TEST=None
LINK=re.compile(r'(!?)\[([^\]\n]{0,180})\]\(<?([^\n)]+?)>?\)')
def token():return secrets.token_hex(16)
def millis():return int(time.time()*1000)
def without_annotations(text):
    """Drop opaque Codex annotations before parsing Markdown, including truncated blocks."""
    if not isinstance(text,str) or not any(c in text for c in "\ue200\ue201\ue202"):
        return text
    out=[]
    depth=start=0
    for m in re.finditer(r"[\ue200-\ue202]",text):
        c=m[0]
        if not depth:
            if c=="\ue201":return ""  # orphan end, possibly a truncated prefix
            out.append(text[start:m.start()])
            depth=1
        elif c=="\ue200":depth+=1
        elif c=="\ue201":
            depth-=1
            start=m.end()
    if not depth:out.append(text[start:])
    return "".join(out)

def redact_code(text):
    text=without_annotations(text)
    return re.sub(r'(?s)```.*?(?:```|\Z)','〔代码〕',text)

def clean(t,limit):
    t=LINK.sub(lambda m: "" if m[1] else m[2],redact_code(t or ""))
    return scrub(t).replace("**","").replace("`","").strip()[:limit]

def scrub(t):
    t=re.sub(r'(?i)(?:https?://|/Users/|/private/|/var/|/tmp/)\S+','〔链接〕',t)
    t=re.sub(r'(?i)\b(?:sk-|ghp_|bearer +|password\s*[=:]|token\s*[=:]|api_key\s*[=:])\S+','〔已隐藏〕',t)
    t=re.sub(r'[\x00-\x09\x0b-\x1f\x7f\u202a-\u202e\u2066-\u2069]','',t)
    return re.sub(r'\n{3,}','\n\n',t)
NEXT = re.compile(r'^(?:(?:我建议|建议)?(?:接下来|下一步|后续建议)|我建议|建议[：:]|Next steps?\b|I recommend\b|Recommendation:)',re.I)
HEADING = re.compile(r'(?:下一步(?:建议)?|接下来|后续建议|建议|Next steps?|Recommendation)[：:]?',re.I)

# Only a quoted prompt immediately following an explicit handoff is a draft.
# Never use ordinary quotations, file contents or the desktop composer's text.
HANDOFF=re.compile(
    r"(?:你可以|可以|请)(?:直接)?(?:将|把)(?:下面|以下)(?:这|的)?(?:一)?(?:句(?:话)?|段(?:话|文字|提示词)?|提示词)"
    r"(?:发给|发送给|发到|发送到|粘贴到)(?:另一个|对应的|新的|原|其他)?(?:开发|工作|Codex)?会话[。:：]?"
    r"|(?:you can |please )?(?:send|paste) (?:this|the following)(?: message| prompt)? "
    r"(?:to|into) (?:the |your )?(?:development |codex )?(?:chat|thread|session)[.:]?",re.I)

def quoted_prompt(lines,start):
    parts=[]
    for line in lines[start:]:
        if not line.startswith(">"):break
        part=line[1:].strip()
        if not part or part.startswith(">") or "〔" in part:return ""
        parts.append(part)
    value=" ".join(parts)
    return value if 2<=len(value)<=320 and not value.endswith(("：",":")) else ""

def suggestion(text):
    # Only quote an explicit next step from this turn, even beyond the display excerpt.
    lines = [re.sub(r'^(?:[-*•]|\d+[.)、])\s*', '', line.strip(' #\t'))
             for line in clean(text,len(text)).splitlines() if line.strip()]
    for i in reversed(range(len(lines))):
        value = lines[i]
        if HANDOFF.fullmatch(value):
            return quoted_prompt(lines,i+1)
        if HEADING.fullmatch(value):
            if i+1 == len(lines):continue
            value = lines[i+1]
            if value.startswith(">"):return quoted_prompt(lines,i+1)
        elif not NEXT.match(value):
            continue
        if 2 <= len(value) <= 320 and '〔' not in value and not value.endswith(('：',':')):
            return value
    return ""

def events(path,remaining=256<<20,*,contexts=False,inputs=False):
    limit=(12<<20) if inputs else 300000
    with path.open("rb") as f:
        end=f.seek(0,2)
        carry=b""
        while end and remaining>0:
            n=min(1<<20,end)
            end-=n
            remaining-=n
            f.seek(end)
            lines=f.read(n).split(b"\n")
            lines[-1]+=carry
            carry=lines.pop(0) if end else b""
            if len(carry)>limit:carry=b'!oversize'
            for b in reversed(lines):
                if len(b)>limit:continue
                if inputs and b'"event_msg"' not in b[:140]:continue
                if contexts:
                    if b'"turn_context"' not in b[:140]:continue
                elif not (b'"event_msg"' in b[:140] or b'"response_item"' in b[:140]):continue
                try:r=json.loads(b)
                except (ValueError,RecursionError):continue
                if not isinstance(r,dict) or not isinstance(r.get("payload"),dict):continue
                p=r["payload"]
                stamp=r.get("timestamp")
                if contexts:
                    if r.get("type")=="turn_context":yield p,stamp
                elif r.get('type')=='event_msg':
                    yield p,stamp
                elif (r.get("type")=="response_item" and p.get("type")=="message" and
                      p.get("role")=="assistant" and p.get("phase") in ("commentary","final_answer")
                      and isinstance(p.get("content"),list)):
                    pieces=[c["text"] for c in p.get("content") or [] if isinstance(c,dict) and
                            c.get("type")=="output_text" and isinstance(c.get("text"),str)]
                    yield dict(type="agent_message",phase=p["phase"],message="\n".join(pieces),
                               turn_id=p.get("turn_id")),stamp

def prompt_parts(part,turn,tid):
    if part.get("thread_id") not in (None,tid) or part.get("turn_id") not in (None,turn):return
    if part.get("type")=="user_message":
        return part.get("message"),part.get("local_images"),part.get("images"),None
    if (part.get("type")!="item_completed" or part.get("turn_id")!=turn or
            part.get("thread_id")!=tid):return
    item=part.get("item")
    if not isinstance(item,dict) or item.get("type")!="UserMessage":return
    content=item.get("content")
    if not isinstance(content,list) or not isinstance(item.get("id"),str) or not item["id"]:return
    texts,local,images=[],[],[]
    for element in content:
        if not isinstance(element,dict):continue
        kind=element.get("type")
        if kind=="text" and isinstance(element.get("text"),str):texts.append(element["text"])
        elif kind=="image":images.append(element.get("image_url"))
        elif kind=="local_image":local.append(element.get("path"))
    return "\n".join(texts),local,images,item["id"]

def turn_input(path,turn,cwd,tid):
    # Only explicit user events inside the matching lifecycle. In particular,
    # role=user response items may also contain injected project instructions.
    messages,seen=[],set()
    last=None
    for part,stamp in events(path,inputs=True):
        kind=part.get("type")
        if kind=="task_complete" and part.get("turn_id")==turn:continue
        if kind in BOUNDARIES:
            if kind=="task_started" and part.get("turn_id")==turn:return messages[::-1]
            return []
        parts=prompt_parts(part,turn,tid)
        if not parts:continue
        raw,local,images,uid=parts
        if not isinstance(raw,str) or len(raw)>65536:continue
        if raw.lstrip().startswith(("<send_user_message_question_reply>","<environment_context>","<instructions>","# AGENTS.md instructions")):continue
        if uid:
            if uid in seen:continue
            seen.add(uid)
        # Preserve whitespace and line breaks while applying the feed's privacy filters.
        text="\n".join(scrub(line) for line in without_annotations(raw).split("\n"))
        photos=[]
        for name in (local[:8] if isinstance(local,list) else []):
            if not isinstance(name,str):continue
            ref=image_ref(name,cwd,tid)
            if ref and ref not in photos:photos.append(ref)
        for url in (images[:8] if isinstance(images,list) else []):
            if not isinstance(url,str) or not re.match(r"^data:image/(?:png|jpeg|webp|heic);base64,",url):continue
            try:data=base64.b64decode(url.partition(",")[2],validate=True)
            except ValueError:continue
            if data and data not in photos:photos.append(data)
        if not text and not photos:continue
        # Transitional rollouts can emit both representations of one input.
        if last and last[0]!=kind and last[1:]==(raw,photos):
            last=None
            continue
        last=kind,raw,photos
        messages.append((instant(stamp),text,photos))
        if len(messages)>32 or sum(len(x) for _,_,pics in messages for x in pics if isinstance(x,bytes))>16<<20:return []
    return []

def excerpt(message):
    if not isinstance(message,str):return ""
    value=" ".join(clean(message.partition("```")[0],4096).split())
    return value if len(value)<=180 else value[:179].rstrip()+"…"

BOUNDARIES=("turn_aborted","task_started","task_complete","task_failed","task_cancelled")

def completed(event,stamp,older):
    # A missing terminal body is not permission to use another turn's answer.
    turn=event.get("turn_id")
    if not isinstance(turn,str) or not turn.strip():return None
    body=event.get("last_agent_message")
    if isinstance(body,str) and body.strip():return event,stamp
    candidate=""
    for part,_ in older:
        if part.get("type") in BOUNDARIES:
            if part["type"]=="task_started" and part.get("turn_id")==turn:
                return dict(event,last_agent_message=candidate),stamp
            break
        if (not candidate and part.get("type")=="agent_message" and part.get("phase")=="final_answer"
                and part.get("role","assistant")=="assistant" and part.get("turn_id") in (None,turn)):
            text=part.get("message")
            if isinstance(text,str) and text.strip():candidate=text
    return dict(event,last_agent_message=""),stamp

def execution_status(event,stamp):
    """Display-only execution metadata. Never return names, arguments or output."""
    kind=event.get("type")
    if kind not in ("item_started","item_completed"):return
    item=event.get("item")
    if not isinstance(item,dict):return
    types={"CommandExecution":"command","commandExecution":"command",
           "McpToolCall":"tool","mcpToolCall":"tool","DynamicToolCall":"tool",
           "dynamicToolCall":"tool","FileChange":"tool","fileChange":"tool"}
    category=types.get(item.get("type"))
    if not category:return
    try:at=stamp if isinstance(stamp,int) else instant(stamp)
    except (TypeError,ValueError,OverflowError,OSError):return
    state="running" if kind=="item_started" else "completed"
    if state=="completed":
        status=item.get("status")
        code=item.get("exit_code",item.get("exitCode"))
        if status in ("failed","error","declined") or type(code) is int and code!=0:state="failed"
    return dict(At=at,State=state,Kind=category)

def tail(path,prior=None,*,updates=None,activity=None):
    # Keep the prior argument for earlier callers, but never reuse an old
    # completion across a rotation or a new task boundary.
    last=progress=None
    progress_turn=None
    stream=events(path)
    for event,stamp in stream:
        typ=event.get("type")
        if activity is not None and not last and len(activity)<8:
            status=execution_status(event,stamp)
            if status:activity.append((event.get("thread_id"),event.get("turn_id"),status))
        if (typ=="agent_message" and not last and
                event.get("phase") in (None,"commentary") and event.get("role","assistant")=="assistant"):
            message=without_annotations(event.get("message"))
            if progress and (updates is None or len(updates)>=80):continue
            try:instant(stamp)
            except (ValueError,TypeError,AttributeError,OverflowError,OSError):continue
            if not progress:
                progress=excerpt(message)
                progress_turn=event.get("turn_id")
            if updates is not None and len(updates)<80 and isinstance(message,str):
                raw=message.partition("```")[0].strip()[:4096]
                if raw and (not updates or updates[-1][1]!=raw or
                            (event.get("turn_id") and updates[-1][2] and updates[-1][2]!=event.get("turn_id"))):
                    updates.append((stamp,raw,event.get("turn_id")))
        if typ not in BOUNDARIES:continue
        if not last:
            last=(event,stamp)
            if typ!="task_started" or (progress_turn and progress_turn!=event.get("turn_id")):
                progress=None
            if updates is not None:
                updates[:]=[(t,m) for t,m,k in updates if typ=="task_started" and
                            (not k or k==event.get("turn_id"))][:40]
            if typ=="task_started":return last,None,progress
        if typ=="task_complete":return last,completed(event,stamp,stream),None
    if updates is not None:updates.clear()
    return last,None,None

VIDEO={".mp4",".mov",".m4v"}
AUDIO={".wav",".mp3",".m4a",".aac",".flac",".aif",".aiff",".caf"}
DOCUMENT={".pdf",".doc",".docx",".rtf",".md",".txt",".csv",".tsv",".xls",".xlsx",".ppt",".pptx",
          ".pages",".numbers",".keynote",".epub",".odt",".ods",".odp",".zip",".json"}
PICTURE={".png",".jpg",".jpeg",".webp",".heic"}
BLOCK_SIZE=128<<10
PIECE_SIZE=16<<10

def web_file(value,*,page=False):
    # Never fetch a link on the Mac. Resolve the full URL only for a user-initiated request.
    if not value.lower().startswith("https://") or len(value)>4096 or re.search(r"[\\\s\x00-\x1f]",value):return
    try:
        u=urlsplit(value)
        if (not u.hostname or u.username is not None or u.password is not None or u.port not in (None,443)
            or not re.fullmatch(r"[A-Za-z0-9.-]+\.[A-Za-z]{2,}",u.hostname) or u.hostname.endswith(".local")):return
        path=Path(unquote(u.path))
        if page or (not path.name.startswith(".") and path.suffix.lower() in DOCUMENT|PICTURE|AUDIO|VIDEO):
            return (path,u.hostname,value)
    except ValueError:return


BARE_WEB=re.compile(r'https://[^\s<>()\[\]，。；、！？「」]+',re.I)

def formatted_output(text,placements,previous):
    # Only opaque references enter the document. Resolve an HTTPS destination
    # on a deliberate tap, just as for a file download. Never send raw rollouts.
    if len(text)>65536:return "",{}
    pages={}
    prior={value:key for key,value in previous.items()}
    def web(value,label):
        target=web_file(value,page=True)
        if not target or len(pages)>=32:return label or "〔链接〕"
        key=prior.setdefault(target,token())
        pages[key]=target
        return "["+(label or target[1])+"](ct-web://"+key+")"
    def plain(value):
        def bare(match):
            address=match[0].rstrip(".,;!")
            return web(address,"")+match[0][len(address):]
        return scrub(BARE_WEB.sub(bare,value))
    # Keep sentences and table rows intact. A standalone media link becomes
    # its card, while a link in prose retains its caption above the card.
    lines=[]
    offset=0
    queued=[]
    for line in text.split("\n"):
        table=line.count("|")>=2
        if queued and not table:
            lines.extend(queued)
            queued=[]
        parts=[]
        start=0
        standalone=not LINK.sub("",line).strip(" \t·•|")
        for match in LINK.finditer(line):
            parts.append(plain(line[start:match.start()]))
            start=match.end()
            pos=offset+match.start()
            label=scrub(match[2]).strip()
            if pos in placements:
                if placements[pos]:queued.append("ct-file:"+placements[pos])
                if not standalone:parts.append(label)
            elif match[3].lower().startswith("https://") and not web_file(match[3]):
                parts.append(web(match[3],label))
            elif not match[1]:
                parts.append(label)
        parts.append(plain(line[start:]))
        value="".join(parts).strip()
        if not standalone or value.strip(" \t·•|"):lines.append(value)
        elif not line.strip():lines.append("")
        if queued and not table:
            lines.extend(queued)
            queued=[]
        offset+=len(line)+1
    body=re.sub(r'\n{3,}', '\n\n',"\n".join(lines+queued)).strip()
    return (body,pages) if len(body.encode())<=65536 else ("",{})


@contextlib.contextmanager
def scratch(video=False,root=None):
    prefix="ct-live-video-" if video else "ct-live-"
    with tempfile.TemporaryDirectory(prefix=prefix,dir=root) as folder:
        with (Path(folder)/".codetinue").open("xb") as lock:
            fcntl.flock(lock,fcntl.LOCK_EX)
            yield Path(folder)

def reap_scratch(root=None):
    # Only marked, private directories from this service. Never traverse links.
    cutoff=time.time()-3600
    for path in Path(root or tempfile.gettempdir()).glob("ct-live-*"):
        if not re.fullmatch(r"ct-live-(video-)?[a-z0-9_]{8}",path.name):continue
        try:
            with contextlib.ExitStack() as stack:
                fd=os.open(path,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
                stack.callback(os.close,fd)
                st=os.fstat(fd)
                if st.st_uid!=os.getuid() or st.st_mode & 0o077 or st.st_mtime>=cutoff:continue
                names=set(os.listdir(fd))
                known={"part.mp4"} if path.name.startswith("ct-live-video-") else {
                    "ledger.sqlite","ledger.sqlite-journal","ledger.sqlite-wal","ledger.sqlite-shm"}
                if ".codetinue" not in names or names-known-{".codetinue"}:continue
                files=[os.stat(n,dir_fd=fd,follow_symlinks=False) for n in names]
                if any(not stat.S_ISREG(f.st_mode) or f.st_uid!=os.getuid() or f.st_nlink!=1 or f.st_mtime>=cutoff for f in files):continue
                lock=os.open(".codetinue",os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=fd)
                stack.callback(os.close,lock)
                fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
                for name in names-{".codetinue"}:os.unlink(name,dir_fd=fd)
                os.unlink(".codetinue",dir_fd=fd)
                path.rmdir()
        except OSError:continue

def image_ref(filename,cwd,tid,video=False,audio=False,document=False):
    path=Path(unquote(filename))
    if not path.is_absolute():path=cwd/path
    if path.suffix.lower() not in (VIDEO if video else AUDIO if audio else DOCUMENT if document else PICTURE):return
    try:
        real=path.resolve(strict=True)
        if path!=real or not real.is_file():return
        relative=real.relative_to(cwd) if real.is_relative_to(cwd) and cwd not in [HOME,Path('/'),HOME/'Documents',HOME/'Desktop'] else None
        if relative is None:
            for base in [CODEX/'visualizations',CODEX/'generated_images']:
                if real.is_relative_to(base) and tid in real.relative_to(base).parts[:-1]:
                    relative=real.relative_to(base)
        if relative is None or any(s.startswith('.') for s in relative.parts):return
        st=real.stat()
        if st.st_nlink!=1 or st.st_uid!=os.getuid() or not 0<st.st_size<=((512 if video or audio or document else 32)<<20):return
        return (real,st.st_dev,st.st_ino,st.st_size,st.st_mtime_ns)
    except (ValueError,OSError,RuntimeError):return

def original_bytes(ref,offset,length):
    path,*expected=ref
    try:
        if path.resolve(strict=True)!=path:return b""
        with os.fdopen(os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK),"rb") as f:
            def matches():
                st=os.fstat(f.fileno())
                return (stat.S_ISREG(st.st_mode) and st.st_nlink==1 and st.st_uid==os.getuid()
                    and [st.st_dev,st.st_ino,st.st_size,st.st_mtime_ns]==expected)
            if not matches():return b""
            data=os.pread(f.fileno(),length,offset)
            return data if matches() else b""
    except (OSError,RuntimeError):return b""

def media_header(ref):
    # A recognizable container is sufficient even when AVFoundation cannot export it.
    head=original_bytes(ref,0,12)
    if len(head)<12:return False
    ext=ref[0].suffix.lower()
    if ext in VIDEO or ext==".m4a":return head[4:8] in (b"ftyp",b"moov",b"mdat",b"wide",b"free")
    if ext==".wav":return head[:4] in (b"RIFF",b"RF64",b"RIFX") and head[8:]==b"WAVE"
    if ext in (".mp3",".aac"):return head.startswith(b"ID3") or head[0]==255 and head[1]&224==224
    if ext in (".aiff",".aif"):return head[:4]==b"FORM" and head[8:] in (b"AIFF",b"AIFC")
    return (ext==".flac" and head.startswith(b"fLaC")) or (ext==".caf" and head.startswith(b"caff"))

def thumbnail(ref,kind,index=0):
    if isinstance(ref,bytes):
        if kind not in ("preview","thumbs"):return b""
        try:
            r=subprocess.run([OUT/"Media",kind],input=ref,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,timeout=6)
            return r.stdout if not r.returncode else b""
        except (OSError,subprocess.TimeoutExpired):return b""
    path,*expected=ref
    try:
        with os.fdopen(os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK),'rb') as f:
            st=os.fstat(f.fileno())
            if not stat.S_ISREG(st.st_mode) or [st.st_dev,st.st_ino,st.st_size,st.st_mtime_ns]!=expected:return b""
            options=dict(stdin=f,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,timeout=6)
            if kind in ("clip","probe","cover"):
                args=[OUT/"Clip",kind,path.suffix.lower()]
                if kind=="clip":
                    with scratch(video=True) as tmp:
                        r=subprocess.run([*args,str(index),Path(tmp)/"part.mp4"],**options)
                else:r=subprocess.run(args,**options)
            else:r=subprocess.run([OUT/"Media",kind],**options)
            return r.stdout if not r.returncode else b""
    except (OSError,subprocess.TimeoutExpired):return b""

def bounded_media(ref,kind,index=0):
    data=thumbnail(ref,kind,index)
    return data if isinstance(data,bytes) and len(data)<=2<<20 else b""

def instant(stamp):
    # System Python 3.9 only accepts three or six fractional digits.
    iso=re.sub(r'(?<=\d)\.(\d+)',lambda m:'.'+m[1][:6].ljust(6,'0'),stamp.replace('Z','+00:00'))
    return int(datetime.datetime.fromisoformat(iso).timestamp()*1000)

def last_limits(path):
    # Reuse the desktop's most recent local observation. Don't send account
    # identifiers, plan, credits, token counts or raw event payloads to the phone.
    try:
        for event,stamp in events(path,1<<20):
            limits=event.get("rate_limits")
            if event.get("type")!="token_count" or not isinstance(limits,dict) or limits.get("limit_id")!="codex":
                continue
            observed=instant(stamp)
            if observed>millis()+60000:continue
            windows={}
            # Only explicit durations, never derive a monthly balance from a weekly one.
            periods={300:"Short",10080:"Weekly",43200:"Monthly"}
            for field in ("primary","secondary"):
                w=limits.get(field)
                if not isinstance(w,dict):continue
                minutes=w.get("window_minutes")
                if type(minutes)!=int or minutes not in periods:continue
                used,reset=w.get("used_percent"),w.get("resets_at")
                if type(used) not in (float,int) or not 0<=used<=100:continue
                if type(reset)!=int or not observed//1000<reset<=observed//1000+minutes*60+60:continue
                windows[periods[minutes]]=dict(Remaining=round(100-used),ResetsAt=reset)
            return observed,windows
    except (ValueError,KeyError,AttributeError,TypeError,OverflowError,OSError,RuntimeError):pass
    return 0,{}

def prompt_changed(path,old,new):
    if old==new:return False
    if not old or not new or old[:2]!=new[:2] or not 0<new[2]-old[2]<=1<<20:return True
    try:
        with path.open("rb") as stream:
            stream.seek(max(0,old[2]-1))
            if old[2] and stream.read(1)!=b"\n":return True
            tail=stream.read(new[2]-old[2])
        return b'"UserMessage"' in tail or b'"user_message"' in tail
    except OSError:return True

def file_version(path):
    try:st=path.stat()
    except OSError:return None
    return st.st_dev,st.st_ino,st.st_size,st.st_mtime_ns,st.st_ctime_ns

class IndexUnavailable(Exception):
    """A failed query has no snapshot. Never put SQLite details on the wire."""

def _query_index(uri,deadline):
    if time.monotonic()>=deadline:raise IndexUnavailable
    with contextlib.closing(sqlite3.connect(uri,uri=True,timeout=.09)) as con:
        con.execute("PRAGMA query_only=ON")
        # Invalid UTF-8 must invalidate one record, not the entire SELECT.
        con.text_factory=lambda b:b.decode("utf-8","surrogateescape")
        con.set_progress_handler(lambda: int(time.monotonic()>=deadline),2000)
        return con.execute("""SELECT id,rollout_path,cwd,CASE WHEN name!=first_user_message THEN substr(name,1,64) ELSE '' END
                FROM threads WHERE archived=0 AND source='vscode' AND updated_at>? ORDER BY updated_at DESC LIMIT 80""",(int(time.time()-86400),)).fetchall()

def _exists(path):
    try:os.lstat(path)
    except FileNotFoundError:return False
    return True

def _index_attempt(db,retry,deadline):
    # The live database always uses SQLite's normal read-only WAL handling.
    with db.open("rb") as source:
        st=os.fstat(source.fileno())
        if not stat.S_ISREG(st.st_mode):raise IndexUnavailable
        header=source.read(20)
        if len(header)!=20:raise IndexUnavailable
        sides=[str(db)+suffix for suffix in ("-wal","-shm","-journal")]
        if header[18:20]!=b"\x02\x02" or (_exists(sides[0]) and _exists(sides[1])):
            return _query_index(db.as_uri()+"?mode=ro",deadline)
        if not retry or any(map(_exists,sides)):raise IndexUnavailable
        # Only the bundled Mac runtime can make an atomic CoW clone. A partial
        # WAL pair, another SQLite owner or a changing index invalidates it.
        try:import _ctindex
        except ImportError:raise IndexUnavailable from None
        def quiet():
            if not _ctindex.unlocked(source.fileno()) or any(map(_exists,sides)):
                raise IndexUnavailable
            v=os.lstat(db)
            if not os.path.samestat(st,v) or (st.st_size,st.st_mtime_ns,st.st_ctime_ns)!=(v.st_size,v.st_mtime_ns,v.st_ctime_ns):
                raise IndexUnavailable
        quiet()
        with tempfile.TemporaryDirectory(prefix="codetinue-index-") as folder:
            path=Path(folder)/"snapshot"
            _ctindex.clone(source.fileno(),os.fsencode(path))
            with path.open("rb") as clone:
                path.unlink()
                quiet()
                rows=_query_index(f"file:/dev/fd/{clone.fileno()}?mode=ro&immutable=1",deadline)
                quiet()
                return rows

def read_index(db):
    deadline=time.monotonic()+1.5
    for delay in (0,.06,.18,.30):
        if time.monotonic()+delay>=deadline:break
        if delay:time.sleep(delay)
        try:return _index_attempt(db,delay>0,deadline)
        except PermissionError:break
        except sqlite3.Error as error:
            if getattr(error,"sqlite_errorcode",0)&255 in (1,3,17,23,26):break
        except (OSError,IndexUnavailable):pass
    raise IndexUnavailable from None

class Library:
    def __init__(self):
        self.cache={}
        self.pool=concurrent.futures.ThreadPoolExecutor(3)
        self.media_jobs={}
        self.refs={}
        self.items={}
        self.outputs={}
        self.running={}
        self.live_targets={}
        self.turns={}
        self.history={}
        self.display_salt=secrets.token_bytes(32)
        self.rounds={}
        self.inputs={}
        self.input_refs={}
        self.videos={}
        self.originals={}
        self.documents={}
        self.probes={}
        self.probe_jobs={}
        self.quota={}
        self.rows=[]
        self.version=token()
        self.updated=-10
        self.index_failed=False
        self.partial=False
        self.watched={}
    def close(self):
        self.pool.shutdown(wait=False,cancel_futures=True)
        self.probe_jobs.clear()
        self.media_jobs.clear()
    def probe(self,video):
        if video in self.probes:return self.probes[video]
        future=self.probe_jobs.get(video)
        if future is None:
            # At most three outstanding probes; never put a conversion wait
            # in the feed IPC. The file identity is part of video's tuple.
            if len(self.probe_jobs)>=3:return None
            future=self.probe_jobs[video]=self.pool.submit(thumbnail,video,"probe")
        if not future.done():return None
        self.probe_jobs.pop(video,None)
        try:raw=future.result()
        except (OSError,ValueError,RuntimeError,subprocess.SubprocessError):return 0
        return int(raw.strip()) if raw.strip().isdigit() else 0
    def refresh(self,force=False):
        # A phone poll may arrive before the periodic rescan. Rollout appends
        # need not change SQLite, and newly indexed threads have no cached path.
        if (not force and not self.partial and not any(f.done() for f in self.probe_jobs.values())
                and time.monotonic()-self.updated<3 and self.watched
                and all(file_version(p)==v for p,v in self.watched.items())):return
        db=CODEX/"state_5.sqlite"
        watched={p:file_version(p) for p in (db,db.with_name(db.name+"-wal"),db.with_name(db.name+"-shm"),db.with_name(db.name+"-journal"))}
        rows,refs,items,running,outputs=[],{},{},{},{}
        history,turns,videos,probes={},{},{},{}
        rounds={}
        def identity(*parts):
            return hashlib.blake2b(json.dumps(parts).encode(),key=self.display_salt,digest_size=16).hexdigest()
        live_targets={}
        originals={}
        documents={}
        newest,windows=0,{}
        wanted_probes=set()
        def identify(photo):
            key=next((k for k,v in self.refs.items() if v==photo),None) or next((k for k,v in refs.items() if v==photo),None) or token()
            refs[key]=photo
            return key
        try:entries=read_index(db)
        except IndexUnavailable:
            self.watched={}
            self.index_failed=True
            raise
        partial=False
        visible={x[0] for x in entries if isinstance(x[0],str)}
        self.cache={k:v for k,v in self.cache.items() if k in visible}
        for tid,path,directory,name in entries:
            try:
                if not isinstance(tid,str) or not re.fullmatch('[0-9a-f-]{36}',tid):
                    raise ValueError
                if not all(isinstance(x,str) and x.startswith("/") and "\0" not in x for x in (path,directory)):
                    raise ValueError
                for value in (directory,path,name or ""):value.encode("utf-8")
                cwd=Path(directory).resolve()
                p=Path(path).resolve()
                if not p.is_relative_to(CODEX/'sessions') or tid not in p.name or not p.is_file():
                    raise ValueError
                watched[p]=file_version(p)
                if watched[p] is None:raise ValueError
                sig=(p,watched[p])
                if self.cache.get(tid,(None,))[0]!=sig:
                    updates=[]
                    execution=[]
                    activity=tail(p,updates=updates,activity=execution)
                    if activity[0] is None and watched[p][2]>0:
                        # No lifecycle is normal for a newly created session. Distinguish
                        # it from unreadable or malformed JSON without sending the log.
                        if next(events(p),None) is None:
                            with p.open("rb") as source:
                                head=source.readline(300001)
                            if len(head)<=300000 and not isinstance(json.loads(head),dict):raise ValueError
                    try:limits=last_limits(p)
                    except (OSError,ValueError,KeyError,TypeError,RuntimeError,OverflowError):
                        limits=(0,{})
                    self.cache[tid]=(sig,activity,updates,limits,execution)
                observed,limits=self.cache[tid][3]
                if observed>newest:newest,windows=observed,limits
                last,finished,progress=self.cache[tid][1]
                if not last:continue
                active=last[0]['type']=='task_started'
                info=(tid,p,cwd,last[0].get('turn_id'),last[0]['type'])
                title=clean(name,256) or "会话 "+tid[-5:]
                project=clean(cwd.name,45)
                target=info[3] if active else (finished[0].get("turn_id") if finished else None)
                display=dict(Conversation=identity(tid))
                if isinstance(target,str) and target:
                    display["Round"]=identity(tid,target)
                    rounds[display["Round"]]=(p,target,cwd,tid)
                if active:
                    turns[tid]=(info[3],last[1])
                    ref=self.running[tid] if self.turns.get(tid)==turns[tid] else token()
                    running[tid]=ref
                    if info[3]:
                        live_targets[ref]=info
                    lines=[]
                    for stamp,raw in self.cache[tid][2]:
                        images=[]
                        for m in LINK.finditer(raw):
                            photo=image_ref(m[3],cwd,tid)
                            if photo:
                                pic=identify(photo)
                                if pic not in images:images.append(pic)
                            if len(images)>=4:break
                        body=scrub(LINK.sub(lambda m: "" if m[1] else m[2],raw))[:4096]
                        if body or images:lines.append(dict(Time=instant(stamp),Text=body,Images=images))
                    prior=next((r.get("History") for r in self.rows if r["revision"]==ref),None)
                    key=prior if prior and self.history.get(prior)==lines else token()
                    history[key]=lines
                    status=next((value for thread,turn,value in self.cache[tid][4]
                                 if thread in (None,tid) and turn in (None,info[3]) and
                                 instant(last[1])<=value["At"]<=millis()+60000),None)
                    updated=max(lines[0]["Time"] if lines else 0,status["At"] if status else 0)
                    rows.append(dict(**display,Job=True,Title=title,Project=project,
                      Summary=excerpt(lines[0]["Text"]) if lines else "",Ended=instant(last[1]),
                      Updated=updated,History=key if lines else "",revision=ref,
                      **({"Activity":status} if status else {})))
                    continue
                if not finished or len(items)>=16:continue
                ended=instant(finished[1])
                if not 0<=millis()-ended<86400000:continue
                text=redact_code(finished[0]['last_agent_message'])
                can_edit=bool(text and (info[-1]=="task_complete" or tid==TEST))
                key=(info,finished[0]['turn_id'])
                old=next((r for r,k in self.items.items() if k==key),None)
                ref=old or token()
                previous=next((r for r in self.rows if r["revision"]==ref),{})
                images,clips,files=[],[],{}
                placements={}
                video_count=audio_count=other_count=0
                prior_files=self.originals.get(old,{})
                for m in LINK.finditer(text):
                    name=m[3].removeprefix("sandbox:")
                    ext=Path(unquote(name)).suffix.lower()
                    if name.lower().startswith("https://") or ext in DOCUMENT:
                        if other_count>=24:continue
                        source=web_file(name) if name.lower().startswith("https://") else image_ref(name,cwd,tid,document=True)
                        if not source:continue
                        if source in files.values():
                            placements[m.start()]=None
                            continue
                        keyID=next((k for k,v in prior_files.items() if v==source),None) or token()
                        files[keyID]=source
                        placements[m.start()]=keyID
                        other_count+=1
                    elif ext in VIDEO or ext in AUDIO:
                        movie=ext in VIDEO
                        if (movie and video_count>=2) or (not movie and audio_count>=24):continue
                        source=image_ref(name,cwd,tid,video=movie,audio=not movie)
                        if not source or not media_header(source):continue
                        if source in files.values():
                            placements[m.start()]=None
                            continue
                        keyID=next((k for k,v in prior_files.items() if v==source),None) or token()
                        files[keyID]=source
                        placements[m.start()]=keyID
                        if not movie:
                            audio_count+=1
                            continue
                        video_count+=1
                        video=source
                        wanted_probes.add(video)
                        duration=self.probe(video)
                        if duration is not None:probes[video]=duration
                        if duration:
                            videos[keyID]=(video,duration,ref)
                            clips.append(dict(ID=keyID,Millis=duration))
                    elif len(images)<6:
                        photo=image_ref(name,cwd,tid)
                        if photo:
                            pic=identify(photo)
                            if pic not in images:
                                images.append(pic)
                                placements[m.start()]=pic
                            files[pic]=photo
                output=clean(text,len(text)) or "已完成"
                document=formatted_output(text,placements,self.documents.get(old,("",{}))[1])
                # Resolve files/links only in prose. Restore closed, scrubbed code
                # fences in the rich document, never in summaries or suggestions.
                raw=without_annotations(finished[0]["last_agent_message"])
                if "```" in raw and "〔代码〕" not in raw and len(raw.encode())<=65536:
                    fences=iter(re.findall(r"(?s)```.*?(?:```|\Z)",raw))
                    def restore(match):
                        value=next(fences,"")
                        if not re.fullmatch(r"```[\w+.-]*[ \t]*\n[\s\S]*\n[ \t]*```",value):return match[0]
                        if re.search(r"(?i)\b(?:secret|password|token|api[_-]?key|bearer)\b|PRIVATE KEY",value):return match[0]
                        return scrub(value).replace("\nct-file:","\n ct-file:")
                    rich=re.sub("〔代码〕",restore,document[0])
                    if len(rich.encode())<=65536:document=(rich,document[1])
                if tid==TEST and info[-1]=="turn_aborted":
                    output="上轮已中断。此前结果 · "+output
                    document=("",{})
                proposed=suggestion(text)
                if old and (previous.get("Suggestion")!=proposed or self.outputs.get(old)!=output or previous.get("Images")!=images or
                            self.documents.get(old)!=document or
                            previous.get("Videos")!=clips or previous.get("CanEdit")!=can_edit or
                            list(prior_files.items())!=list(files.items())):
                    ref,previous=token(),{}
                    for clip in clips:
                        vid=clip["ID"]
                        videos[vid]=(*videos[vid][:2],ref)
                if files:originals[ref]=files
                documents[ref]=document
                outputs[ref]=output
                detail=output if len(output)<=1400 else output[:1399]+"…"
                items[ref]=key
                row=dict(**display,revision=ref,threadRef=previous.get('threadRef') or token(),turnRef=previous.get('turnRef') or token(),
                    actionRef=previous.get('actionRef') or token(),Title=title,Project=project,
                    Summary=detail[:104],Detail=detail[104:],Suggestion=proposed,Images=images,Videos=clips,Ended=ended,
                    CanEdit=can_edit,
                    Blocked="上次操作中断" if info[-1]!="task_complete" and tid!=TEST else "")
                rows.append(row)
            except (OSError,ValueError,KeyError,TypeError,AttributeError,OverflowError,RuntimeError,IndexError):
                partial=True
                if isinstance(tid,str):self.cache.pop(tid,None)
        if partial and not rows:
            self.watched={}
            self.index_failed=True
            raise IndexUnavailable
        now=millis()
        quota={k:w for k,w in windows.items() if now-newest<86400000 and w["ResetsAt"]*1000>now}
        changed={key for key,(p,*_) in rounds.items() if key in self.rounds and
                 (self.rounds[key]!=rounds[key] or prompt_changed(p,self.watched.get(p),watched.get(p)))}
        if changed or self.index_failed or self.partial!=partial or rows!=self.rows or quota!=self.quota:self.version=token()
        self.index_failed=False
        self.partial=partial
        self.quota=quota
        self.rows,self.items,self.refs,self.running=rows,items,refs,running
        self.live_targets=live_targets
        self.rounds=rounds
        self.inputs={k:v for k,v in self.inputs.items() if k in rounds and k not in changed and v}
        for entries in self.inputs.values():
            for entry in entries:
                for key in entry["Images"]:refs[key]=self.input_refs[key]
        self.input_refs={k:v for k,v in self.input_refs.items() if k in refs}
        self.history,self.turns,self.videos,self.probes=history,turns,videos,probes
        for video in list(self.probe_jobs):
            if video not in wanted_probes:
                self.probe_jobs.pop(video).cancel()
        self.originals=originals
        self.documents=documents
        self.outputs=outputs
        self.watched=watched
        self.updated=time.monotonic()
    def page(self,key):
        ident,_,offset=key.partition(":")
        if not offset.isdecimal() or len(offset)>2:return dict(Status="expired")
        start=int(offset)
        if ident in self.rounds:
            if ident not in self.inputs:
                try:parts=turn_input(*self.rounds[ident])
                except (OSError,TypeError,ValueError,OverflowError,AttributeError):return dict(Status="expired")
                entries=[]
                used=sum(len(v) for v in self.input_refs.values() if isinstance(v,bytes))
                for stamp,text,photos in parts:
                    ids=[]
                    for ref in photos:
                        if isinstance(ref,bytes):
                            used+=len(ref)
                            if used>32<<20:continue
                        k=token()
                        self.refs[k]=self.input_refs[k]=ref
                        ids.append(k)
                    entries.append(dict(Time=stamp,Text=text,Images=ids))
                if not entries:return dict(Status="expired")
                self.inputs[ident]=entries
            items=self.inputs[ident]
        elif ident in self.history:items=self.history[ident]
        else:return dict(Status="expired")
        return dict(Status="ok",Body=json.dumps(dict(Entries=items[start:start+5],More=start+5<len(items)),ensure_ascii=False))
    def render(self,key,ref,kind,index=0):
        def value(future):
            try:data=future.result()
            except (OSError,ValueError,RuntimeError,subprocess.SubprocessError):return b""
            return data if isinstance(data,bytes) else b""
        cache=(kind,key,index)
        identity=("inline",len(ref),hashlib.sha256(ref).digest()) if isinstance(ref,bytes) else ref
        old=self.media_jobs.get(cache)
        if not isinstance(ref,bytes):
            try:
                path=ref[0]
                st=path.lstat()
                valid=(path.resolve(strict=True)==path and stat.S_ISREG(st.st_mode) and st.st_uid==os.getuid()
                    and st.st_nlink==1 and (st.st_dev,st.st_ino,st.st_size,st.st_mtime_ns)==tuple(ref[1:]))
            except (OSError,ValueError,RuntimeError):valid=False
            if not valid:
                if old:old[1].cancel();self.media_jobs.pop(cache)
                return b""
        if old and old[0]!=identity:
            old[1].cancel()
            self.media_jobs.pop(cache)
            old=None
        if old is None:
            if sum(not f.done() for _,f in self.media_jobs.values())>=3:return None
            # Reserve the worker's maximum output before it starts, so futures
            # finishing between polls cannot silently exceed the cache budget.
            occupied=sum(len(value(f)) if f.done() else 2<<20 for _,f in self.media_jobs.values())
            for k,(_,future) in list(self.media_jobs.items()):
                if occupied+(2<<20)<=8<<20:break
                if future.done():
                    occupied-=len(value(future))
                    self.media_jobs.pop(k)
            if occupied+(2<<20)>8<<20:return None
            if len(self.media_jobs)>=16:
                oldest=next((k for k,(_,f) in self.media_jobs.items() if f.done()),None)
                if oldest is None:return None
                self.media_jobs.pop(oldest)
            # Completed entries keep a digest, not another full inline image.
            old=(identity,self.pool.submit(bounded_media,ref,kind,index))
            self.media_jobs[cache]=old
        if not old[1].done():return None
        data=value(old[1])
        if not data:
            self.media_jobs.pop(cache,None)
            return b""
        if len(data)>8<<20:
            self.media_jobs.pop(cache,None)
            return b""
        # Whole converted objects, never slices. Keep a small memory-only LRU
        # bound; source authorization is rechecked before every call to render.
        total=sum(len(value(f)) for _,f in self.media_jobs.values() if f.done())
        for k,(_,future) in list(self.media_jobs.items()):
            if total<=8<<20:break
            if k!=cache and future.done():
                total-=len(value(future))
                self.media_jobs.pop(k)
        self.media_jobs.pop(cache,None)
        self.media_jobs[cache]=old
        return data
    def small(self,key):
        if key in self.refs:return self.render(key,self.refs[key],"thumbs")
        if key in self.videos:return self.render(key,self.videos[key][0],"cover")
        return b""
    def originals_for(self,revision,*,rich=False):
        files=[]
        groups={}
        for key,ref in self.originals.get(revision,{}).items():
            path=ref[0]
            group=groups.setdefault(path.with_suffix(""),len(groups))
            stem=clean(path.stem,60).replace("/","-").replace(":","-").replace("\n"," ")
            remote=len(ref)==3
            ext=path.suffix.lower()
            files.append(dict(ID=key,Name=(stem or "File")+path.suffix,Bytes=0 if remote else ref[3],
                              Movie=not remote and ext in VIDEO,Group=group,
                              Document=remote or ext in DOCUMENT,Photo=not remote and ext in PICTURE,
                              Host=ref[1] if remote else None))
        payload=files
        if rich:
            body,pages=self.documents.get(revision,("",{}))
            payload=dict(Files=files,Markdown=body,Links={k:v[1] for k,v in pages.items()})
        return dict(Status="ok",Body=json.dumps(payload,ensure_ascii=False))

    def block(self,key,rows,op="block"):
        ident,_,index=key.partition(":")
        if not re.fullmatch(r"[0-9a-f]{32}",ident):return dict(Status="expired")
        for row in rows:
            if op=="source" and key==ident:
                page=self.documents.get(row["revision"],("",{}))[1].get(ident)
                if page:return dict(Status="ok",Body=page[2])
            ref=self.originals.get(row["revision"],{}).get(ident)
            if not ref:continue
            if len(ref)==3:
                if op=="source" and key==ident:return dict(Status="ok",Body=ref[2])
                break
            if op not in ("block","piece","prefix") or not re.fullmatch(r"[0-9]{1,5}",index):break
            unit=BLOCK_SIZE if op=="block" else PIECE_SIZE
            offset=int(index)*unit
            if offset>=ref[3]:break
            if op=="prefix":
                # Re-pairing issues new IDs. Match already received bytes before continuing.
                digest=hashlib.sha256()
                for start in range(0,offset,1<<20):
                    length=min(1<<20,offset-start)
                    data=original_bytes(ref,start,length)
                    if len(data)!=length:return dict(Status="expired")
                    digest.update(data)
                return dict(Status="ok",Body=digest.hexdigest())
            size=min(unit,ref[3]-offset)
            data=original_bytes(ref,offset,size)
            if len(data)==size:
                return dict(Status="ok",Images={ident:base64.b64encode(data).decode()})
        return dict(Status="expired")

    def media(self,op,key):
        if op=='thumbs':
            ids=next((r.get('Images',[]) for r in self.rows if r['revision']==key),[])
            result={k:self.small(k) for k in ids if k in self.refs}
        elif op in ("tiny","cover"):
            result={key:self.small(key)}
        elif op=="clip":
            ident,_,offset=key.partition(":")
            result={}
            if ident in self.videos and offset.isdecimal() and len(offset)<=5:
                ref,duration,_=self.videos[ident]
                if int(offset)*4000<duration:result[ident]=self.render(ident,ref,"clip",int(offset))
        else:
            result={key:self.render(key,self.refs[key],"preview")} if key in self.refs else {}
        if any(data is None for data in result.values()):return dict(Status="notReady")
        return dict(Status="ok",Images={k:base64.b64encode(data).decode() for k,data in result.items() if data})
