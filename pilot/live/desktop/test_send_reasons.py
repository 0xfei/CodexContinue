"""Exercise the packaged preflight and reason plumbing with synthetic data only."""
from pathlib import Path
import json,os,shutil,subprocess,sys,tempfile,time
from types import SimpleNamespace

def main():
    import library,packaged,service_base,next_turn
    home=Path.home()
    assert home.name=='isolated-home' and (home/'.send-reasons-lab').exists()
    tid,turn='a'*36,'b'*36
    path=home/'synthetic.jsonl'
    path.write_text(json.dumps(dict(type='event_msg',timestamp='2026-01-01T00:00:00Z',
        payload=dict(type='task_complete',turn_id=turn)))+'\n')
    for mode,expected in [('missing','targetChanged'),('profile','profileUnavailable'),
                          ('access','accessRequired'),('busy','queueBusy'),
                          ('index','readFailed'),('expired','expired'),('valid',None)]:
        bridge=packaged.DesktopBridge.__new__(packaged.DesktopBridge)
        event=dict(ID='synthetic-op',Revision='r',Text='synthetic text',QueueAccess=7 if mode=='access' else 15,
                   Expires=0 if mode=='expired' else library.millis()+60000)
        bridge.guard=event;bridge.sent=bridge.passed=False;bridge.reason='';bridge.end=library.millis()+60000
        item=((tid,path,home,turn,'task_complete'),turn)
        bridge.lib=SimpleNamespace(items={} if mode=='missing' else {'r':item},
            watched={path:library.file_version(path)},index_failed=mode=='index',partial=False,refresh=lambda force:None)
        bridge.policy=lambda *a,**kw:None if mode=='profile' else ('auto_review',{})
        class Client:
            writes=0
            def call(self,method,**kw):
                if method=='thread/queue/list':return dict(data=[{}] if mode=='busy' else [])
                assert method=='thread/queue/add'
                self.writes+=1
                return dict(queuedSubmission=dict(id='fixture',clientUserMessageId=event['ID']))
        client=Client()
        try:
            packaged.FencedClient(client,bridge).call('thread/queue/add',threadId=tid,
                clientUserMessageId=event['ID'],input=bridge.inputs(event))
        except RuntimeError:
            assert expected is not None and bridge.reason==expected and client.writes==0,(mode,bridge.reason)
        else:
            assert expected is None and bridge.passed and client.writes==1,mode
    print('PASS bundled final preflight reasons, no rejected writes, one valid write')
    bridge=service_base.DesktopBridge.__new__(service_base.DesktopBridge)
    bridge.native=SimpleNamespace(ident='synthetic-op',reason='expired',observe=lambda:'paused')
    bridge.completed={}
    reply=bridge._event(dict(Op='receipt',ID='synthetic-op'))
    assert reply==dict(Status='paused',Body='expired'),reply
    recorded=[]
    owner=SimpleNamespace(record=lambda i,s:recorded.append((i,s)) or s)
    native=next_turn.NativeQueue(owner)
    class PendingClient:
        def call(self,method,**kw):
            if method=='thread/queue/list':return dict(data=[dict(id='owned',clientUserMessageId='synthetic-op')])
            assert method=='thread/queue/delete' and kw['queuedSubmissionId']=='owned'
            return dict(deleted=True)
        def close(self):pass
    native.client=PendingClient();native.ident='synthetic-op';native.key='owned';native.tid=tid;native.direct=False
    assert native.abort('targetChanged')=='paused' and native.reason=='targetChanged'
    assert recorded==[('synthetic-op','paused')]
    print('PASS native pause reason and receipt forwarding, cancellation scoped to own item')

if __name__=='__main__':
    source=Path(sys.argv[1]).resolve(strict=True)/'Contents'
    with tempfile.TemporaryDirectory(prefix='ct-send-reasons-') as folder:
        root=Path(folder);home=root/'isolated-home';home.mkdir();(home/'.send-reasons-lab').touch()
        helpers=root/'Helpers';helpers.mkdir()
        shutil.copy2(source/'Helpers/Service',helpers/'Service')
        resources=root/'Resources';shutil.copytree(source/'Resources',resources)
        (resources/'service.py').rename(resources/'packaged.py')
        shutil.copyfile(__file__,resources/'service.py')
        subprocess.run([helpers/'Service'],cwd=home,check=True,timeout=30,
            env=dict(HOME=str(home),PATH='/nonexistent',TMPDIR=str(root)))
