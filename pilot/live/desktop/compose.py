"""Optional read-only catalog and explicit direct-turn selection. No account data."""
import json
import time
ERRORS=(OSError,RuntimeError,ValueError,TypeError,KeyError,TimeoutError,AttributeError)
def catalog(client):
    rows=[]
    cursor=None
    for _ in range(4):
        reply=client.call("model/list",limit=50,includeHidden=False,**({"cursor":cursor} if cursor else {}))
        for model in reply["data"]:
            if model.get("hidden"):continue
            identifier=model["model"]
            if not isinstance(identifier,str) or not 0<len(identifier)<=128:continue
            efforts=model["supportedReasoningEfforts"]
            if not isinstance(efforts,list):continue
            rows.append(dict(model=identifier,displayName=model["displayName"],
                supportedReasoningEfforts=efforts,defaultReasoningEffort=model["defaultReasoningEffort"],
                inputModalities=model.get("inputModalities",[])))
        cursor=reply.get("nextCursor")
        if not cursor:return rows
    raise ValueError("catalog limit")
def selection(client,ev):
    model,effort=ev.get("Model",""),ev.get("Effort","")
    if not model and not effort:return {}
    if not model:raise ValueError("model required")
    hits=[m for m in catalog(client) if m["model"]==model]
    if len(hits)!=1:raise ValueError("model unavailable")
    m=hits[0]
    if effort and effort not in [e["reasoningEffort"] for e in m["supportedReasoningEfforts"]]:
        raise ValueError("effort unavailable")
    if (ev.get("Photo") or ev.get("Photos")) and "image" not in m["inputModalities"]:raise ValueError("images unavailable")
    return dict(model=model,**({"effort":effort} if effort else {}))
def capabilities(models=(),selection="inherit"):
    return dict(Models=list(models),ModelSelection=selection,
        Photos=dict(MaxCount=4,MaxEach=393216,MaxTotal=1048576),FIFO=dict(Enabled=True,MaxCount=8))

def query(bridge,revision,models=None):
    view=bridge.sync()
    if bridge.lib.partial or view.get("Phase")=="approval":return dict(Status="unavailable")
    rows=view["Rows"]+([view["Current"]] if view.get("Current") else [])
    matches=[r for r in rows if r["revision"]==revision]
    if len(matches)!=1:return dict(Status="expired")
    client=None
    owned=False
    try:
        client=bridge.client
        if client is None and models is None:
            info=bridge.lib.live_targets.get(revision)
            if not info:
                item=bridge.lib.items.get(revision)
                info=item[0] if item else None
            if not info:return dict(Status="expired")
            client=bridge.connect(info[2])
            owned=True
        if models is None:models=catalog(client)
        direct=False
        if client is not None and not matches[0].get("Job"):
            info=bridge.lib.items.get(revision)
            if info:
                tid=info[0][0]
                loaded=client.call("thread/loaded/list")["data"]
                if tid in loaded:
                    remote=client.call("thread/read",threadId=tid,includeTurns=False)["thread"]
                    direct=(remote["id"]==tid and remote["status"]["type"]=="idle" and remote.get("canAcceptDirectInput") is True)
        body=capabilities(models,"directOnly" if direct else "inherit")
        return dict(Status="ok",Body=json.dumps(body,ensure_ascii=False,separators=(",",":")))
    except ERRORS:return dict(Status="unavailable")
    finally:
        if owned and client is not None:client.close()
