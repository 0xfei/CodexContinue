"""One authorized service, independent native owners per physical conversation.

Only trusted local index references select owners. The wire still carries opaque
references. Short RPC transactions are serialized; model execution is independent.
"""
from collections import OrderedDict
import hashlib,json,sqlite3
import library
import compose
from catalog import CatalogCache

MAX_ACTIVE=4
MAX_IDLE=32

class MultiplexBridge:
    def __init__(self,folder,factory,**kwargs):
        self.root=factory(folder,**kwargs)
        self.factory=factory
        self.folder=folder
        self.options=kwargs
        self.members=OrderedDict()
        self.routes={}
        self.reasons={}
        self.catalog=CatalogCache(self.root.connect)

    def __getattr__(self,name):
        return getattr(self.root,name)

    @property
    def end(self):return self.root.end
    @end.setter
    def end(self,value):
        self.root.end=value
        for member in self.members.values():member.end=value

    @staticmethod
    def active(member):
        return member.client is not None or member.native.ident is not None or member.waiting is not None

    def close(self):
        self.catalog.close()
        for member in self.members.values():
            try:member.close()
            except (OSError,RuntimeError):pass
        self.members.clear()
        self.root.close()

    def _owner(self,tid):
        if tid in self.members:return self.members[tid]
        if sum(self.active(m) for m in self.members.values())>=MAX_ACTIVE:return None
        if len(self.members)>=MAX_IDLE:
            for old,member in list(self.members.items()):
                if self.active(member):continue
                self.root.completed.update(member.completed)
                for ident,owner in list(self.routes.items()):
                    if owner is member:del self.routes[ident]
                member.close()
                del self.members[old]
                break
        options=dict(self.options,library=self.root.lib,own_library=False,claims=self.root.db)
        member=self.factory(self.folder,**options)
        member.end=self.end
        member.profiles=self.root.profiles
        self.members[tid]=member
        return member

    def _target(self,revision):
        if revision in self.root.lib.items:return self.root.lib.items[revision][0][0]
        info=self.root.lib.live_targets.get(revision)
        if info:return info[0]
        if revision in self.root.questions.routes:return self.root.questions.routes[revision][1][0]
        for tid,member in self.members.items():
            if revision==member.ref or revision in member.questions.routes:return tid
        return None

    def _call(self,member,ev):
        try:return member.event(ev)
        except (OSError,RuntimeError,ValueError,TypeError,KeyError,AttributeError,IndexError,TimeoutError,sqlite3.Error):
            # One malformed/disconnected owner cannot take down other owners.
            # Never infer notSent after an unexpected failure during submission.
            if ev['Op'] in ('submit','reserveAnswer','reserveSteer'):
                if ev.get('ID'):
                    try:member.db.execute("UPDATE claims SET state='unverified' WHERE id=?",(ev['ID'],))
                    except sqlite3.Error:pass
                return dict(Status='unverified')
            return dict(Status='readFailed' if ev['Op'] in ('read','initial') else 'unverified')

    def _remember(self,ev,reply,member):
        ident=ev.get('ID')
        if ident and ev['Op'] in ('submit','reserveAnswer','reserveSteer'):
            self.routes[ident]=member
        if ident and reply.get('Status') in ('notSent','paused') and reply.get('Body'):
            self.reasons[ident]=reply['Body']
        return reply

    def _read(self,ev):
        snapshots={}
        for tid,member in self.members.items():
            member.end=self.end
            snapshots[tid]=self._call(member,dict(ev,Op='read'))
        result=self._call(self.root,ev)
        result['Concurrent']=True
        view=result.get('View')
        if result.get('Status')!='ok' or not view:return result
        rows={r['revision']:dict(r) for r in view['Rows']}
        if view.get('Current'):rows[view['Current']['revision']]=dict(view['Current'])
        live={t['Revision']:t for t in result.get('Live',[])}
        candidates={c['Identity']:c for c in result.get('Candidates',[])}
        external=set(result.get('QuestionRows',[]))
        for reply in snapshots.values():
            current=(reply.get('View') or {}).get('Current')
            if current and current['revision'] in rows:
                rows[current['revision']]=dict(current)
            for t in reply.get('Live',[]):live[t['Revision']]=t
            for c in reply.get('Candidates',[]):candidates[c['Identity']]=c
            external.update(reply.get('QuestionRows',[]))
        focus=self._target(ev.get('Revision','')) if ev.get('Revision') else None
        selected=None
        if ev.get('Revision'):
            selected=snapshots.get(focus)
        else:
            for tid,member in self.members.items():
                if member.waiting:selected=snapshots[tid];break
            if selected is None:
                selected=next((snapshots[tid] for tid,m in self.members.items() if m.client is not None),None)
        target=(selected or {}).get('View')
        if target:
            for key in ('Mode','Phase','Detail','threadRef','turnRef','actionRef','Operation','Object','Reason','Scope','Allow'):
                if key in target:view[key]=target[key]
                elif key in ('Operation','Object','Reason','Scope','Allow'):view.pop(key,None)
            if target.get('Current'):view['Current']=dict(target['Current'])
            else:view.pop('Current',None)
        else:
            view.pop('Current',None)
        current=view.get('Current')
        view['Rows']=[r for ref,r in rows.items() if not current or ref!=current['revision']]
        # A global feed change is not an action reference. Preserve the selected
        # owner's approval revision; derive only ordinary feed versions here.
        if view.get('Phase')!='approval':
            state=[view['revision'],[(tid,(r.get('View') or {}).get('revision')) for tid,r in snapshots.items()],view['Rows'],current]
            view['revision']=hashlib.sha256(json.dumps(state,sort_keys=True).encode()).hexdigest()
        elif target:view['revision']=target['revision']
        result['Live']=list(live.values())
        result['Candidates']=list(candidates.values())
        result['QuestionRows']=list(external)
        return result

    def event(self,ev):
        op=ev['Op']
        if op in ('read','initial'):return self._read(ev)
        if op=='compose':
            # Refresh visibility before returning metadata; do not start a model
            # process while holding up feed/command IPC for a cold catalog.
            visible=self._call(self.root,dict(Op='read'))
            if visible.get('Status')!='ok':return dict(Status='unavailable')
            tid=self._target(ev.get('ID',''))
            info=self.root.lib.live_targets.get(ev.get('ID',''))
            if not info:
                item=self.root.lib.items.get(ev.get('ID',''))
                info=item[0] if item else None
            if not info:return dict(Status='expired')
            models,pending=self.catalog.snapshot(info[2])
            member=self.members.get(tid,self.root)
            result=compose.query(member,ev['ID'],models=models)
            if result.get('Status')=='ok':
                body=json.loads(result['Body'])
                body['Concurrency']=dict(Enabled=True,MaxActive=MAX_ACTIVE)
                body['CatalogPending']=pending
                result['Body']=json.dumps(body,ensure_ascii=False,separators=(',',':'))
            return result
        if op in ('receipt','queueAbort','steerReceipt','answerReceipt'):
            member=self.routes.get(ev.get('ID'),self.root)
            result=self._call(member,ev)
            if result.get('Status') in ('notSent','paused'):
                if result.get('Body'):self.reasons[ev['ID']]=result['Body']
                elif ev['ID'] in self.reasons:result['Body']=self.reasons[ev['ID']]
            return result
        if op in ('submit','reserveAnswer'):
            self.root.lib.refresh(True)
            tid=self._target(ev.get('Revision',''))
            if not tid:return dict(Status='expired')
            member=self.root if ev.get('Revision') in self.root.questions.routes else self.members.get(tid)
            if op=='submit' and ev.get('Kind') in ('text','continue'):
                # A spent UUID is never turned into a new attempt, including
                # after an inactive worker has been retired.
                old=self.root.db.execute('SELECT state FROM claims WHERE id=?',(ev['ID'],)).fetchone()
                if old:return dict(Status=old[0])
                if member and self.active(member):return dict(Status='notSent',Body='queueBusy')
                member=self._owner(tid)
                if member is None:return dict(Status='notSent',Body='queueBusy')
            if member is None:member=self.root
            result=self._call(member,ev)
            return self._remember(ev,result,member)
        # Native external steering reservations continue through the original
        # authenticated root. Resource reads use the one shared display library.
        result=self._call(self.root,ev)
        return self._remember(ev,result,self.root)
