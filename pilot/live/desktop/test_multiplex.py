"""Packaged independent native/direct owners; no model or real Codex data."""
import contextlib,datetime,json,queue,shutil,sqlite3,subprocess,sys,tempfile,time
from pathlib import Path

def main():
 import library,packaged,multiplex
 home=Path.home().resolve();assert home.name=='isolated-home' and (home/'.multiplex-lab').exists()
 library.CODEX=home
 sessions=home/'sessions';sessions.mkdir();cwd=home/'project';cwd.mkdir()
 uid=lambda i:'aaaaaaaa-aaaa-4aaa-8aaa-%012d'%i
 path=lambda i:sessions/(uid(i)+'.jsonl')
 def add(i,turn,kind,source='event_msg',**kw):
  with path(i).open('a') as f:
   print(json.dumps(dict(type=source,timestamp=datetime.datetime.now(datetime.timezone.utc).isoformat(),payload=dict(type=kind,turn_id=uid(turn),**kw))),file=f)
 def context(i,turn):
  add(i,turn,'turn_context','turn_context',cwd=str(cwd),approval_policy='on-request',approvals_reviewer='user',
   sandbox_policy=dict(type='read-only'),permission_profile=dict(type='managed',network='restricted',file_system=dict(type='restricted',entries=[dict(path=dict(type='special',value=dict(kind='root')),access='read')])))
 with sqlite3.connect(home/'state_5.sqlite') as db:
  db.execute('CREATE TABLE threads(id,rollout_path,cwd,name,first_user_message,archived,source,updated_at)')
  for i in range(6):
   db.execute("INSERT INTO threads VALUES(?,?,?,?,?,0,'vscode',?)",(uid(i),str(path(i)),str(cwd),'same name','unused',time.time()+i))
   add(i,i,'task_started');context(i,i);add(i,i,'user_message',message='seed '+str(i));add(i,i,'task_complete',last_agent_message='seed result')
 state={i:dict(turn=i,client=None,active=False,writes=0,native=i%2==1,entries=[]) for i in range(6)}
 class Client:
  def __init__(self):self.pending=[];self.events=queue.Queue();self.proc=self.stdin=self.stdout=self
  def close(self):pass
  def start(self,tid,text):return self.call('turn/start',threadId=tid,input=[dict(type='text',text=text)])['turn']['id']
  def call(self,method,**kw):
   tid=kw['threadId'];i=next(i for i in state if uid(i)==tid);s=state[i]
   if method=='thread/queue/list':return dict(data=s['entries'])
   if method=='thread/resume' and s['native']:raise RuntimeError(method,'active writer')
   if method in ('thread/resume','thread/read'):
    return dict(thread=dict(id=tid,path=str(path(i)),cwd=str(cwd),status=dict(type='active' if s['active'] else 'idle')),cwd=str(cwd),sandbox=dict(type='readOnly',networkAccess=False),approvalPolicy='on-request')
   if method=='thread/turns/list':return dict(data=[dict(id=uid(s['turn']),status='completed')])
   if method in ('turn/start','thread/queue/add'):
    assert not s['active']
    s['writes']+=1;s['turn']+=100;s['active']=True;s['client']=self
    add(i,s['turn'],'task_started');context(i,s['turn'])
    if method=='thread/queue/add':
     add(i,s['turn'],'message','response_item',role='user',content=[dict(type='input_text',text=kw['input'][0]['text'])])
     return dict(queuedSubmission=dict(id='own-'+str(i),clientUserMessageId=kw['clientUserMessageId']))
    add(i,s['turn'],'user_message',message=kw['input'][0]['text'])
    return dict(turn=dict(id=uid(s['turn'])))
   raise AssertionError(method)
 def finish(i):
  s=state[i];add(i,s['turn'],'task_complete',last_agent_message='completed '+str(i));s['active']=False
  if not s['native']:s['client'].events.put(dict(method='turn/completed',params=dict(threadId=uid(i),turn=dict(id=uid(s['turn']),status='completed'))))
 with contextlib.closing(multiplex.MultiplexBridge(home,packaged.DesktopBridge,connect=lambda _:Client())) as broker:
  def read(revision=''):
   r=broker.event(dict(Op='read',Value='input-1',QueueScan=True,Revision=revision));assert r['Status']=='ok' and r['Concurrent'];return r
  initial=read();rows={r['Summary'].split()[-1]:r for r in initial['View']['Rows']}
  # Use local index identities, never a phone-provided physical thread ID.
  targets={i:next(c for c in initial['Candidates'] if broker.lib.items[c['Revision']][0][0]==uid(i)) for i in range(6)}
  caps=broker.event(dict(Op='compose',ID=targets[0]['Revision']))
  assert caps['Status']=='ok'
  concurrency=json.loads(caps['Body'])['Concurrency']
  assert concurrency==dict(Enabled=True,MaxActive=4)
  commands={}
  for i in range(4):
   target=targets[i];ident=uid(200+i);commands[i]=ident
   ev=dict(Op='submit',ID=ident,QueueKey=target['Identity'],Revision=target['Revision'],QueueAccess=15,Value='completed-1',Kind='text',Text='task '+str(i),Expires=library.millis()+25000)
   result=broker.event(ev)
   assert result['Status']==('queued' if state[i]['native'] else 'started'),(i,result)
   assert state[i]['active'] and state[i]['writes']==1
  assert all(state[i]['active'] for i in range(4))
  fifth=targets[4]
  refused=broker.event(dict(Op='submit',ID=uid(204),QueueKey=fifth['Identity'],Revision=fifth['Revision'],QueueAccess=15,Value='completed-1',Kind='text',Text='fifth',Expires=library.millis()+25000))
  assert refused==dict(Status='notSent',Body='queueBusy') and state[4]['writes']==0
  print('PASS optional concurrency capability and four overlapping direct/native conversations; fifth refused without submission')
  for i in range(4):
   response=broker.event(dict(Op='receipt',ID=commands[i]));assert response['Status'] in ('started','queued'),(i,response)
  aggregate=read();allrows=aggregate['View']['Rows']+([aggregate['View']['Current']] if aggregate['View'].get('Current') else [])
  assert len([r for r in allrows if r.get('Job')])==4
  for i in (0,2):
   row=next(r for r in allrows if r['Conversation']==targets[i]['Conversation'])
   focused=read(row['revision'])['View']
   assert focused['Current']['revision']==row['revision'] and focused['Current']['CanEdit']
  before=read()['View']['revision']
  state[0]['client'].events.put(dict(method='item/started',params=dict(threadId=uid(0),turnId=uid(state[0]['turn']),item=dict(type='commandExecution',command='PRIVATE_SENTINEL'))))
  notified=read()
  current=notified['View']['Current']
  assert current['Activity']['State']=='running' and current['Activity']['Kind']=='command'
  assert notified['View']['revision']!=before and 'PRIVATE_SENTINEL' not in json.dumps(notified['View'])
  print('PASS verified owner notification updates activity without source-file append or raw command export')
  # Completing one owner must not finish/cancel another owner's operation.
  finish(0);read()
  assert broker.event(dict(Op='receipt',ID=commands[0]))['Status']=='completed'
  assert broker.event(dict(Op='receipt',ID=commands[2]))['Status']=='started' and state[2]['active']
  finish(1)
  assert broker.event(dict(Op='receipt',ID=commands[1]))['Status']=='completed'
  assert state[3]['active']
  print('PASS per-UUID receipts and focused Current; one completion leaves other owners running')
  stale=targets[0]
  replay=broker.event(dict(Op='submit',ID=commands[0],QueueKey=stale['Identity'],Revision=stale['Revision'],QueueAccess=15,Value='completed-1',Kind='text',Text='must not replay',Expires=library.millis()+25000))
  assert replay['Status']=='expired' or state[0]['writes']==1
  assert state[0]['writes']==1
  for i in (2,3):finish(i)
  read()
  for i in (2,3):assert broker.event(dict(Op='receipt',ID=commands[i]))['Status']=='completed'
  print('PASS no replay, shared ledger and cache lifetime independent of each owner')
  class UnavailableOwner:
   def event(self,ev):raise RuntimeError('synthetic owner failure')
   @property
   def db(self):return self
   def execute(self,*args):raise sqlite3.OperationalError('synthetic full storage')
  assert broker._call(UnavailableOwner(),dict(Op='submit',ID='failed-fixture'))==dict(Status='unverified')
  assert broker.event(dict(Op='receipt',ID=commands[0]))['Status']=='completed'
  print('PASS owner plus ledger failure remains unverified and does not take down other receipts')

if __name__=='__main__':
 source=Path(sys.argv[1]).resolve(strict=True)/'Contents'
 with tempfile.TemporaryDirectory(prefix='ct-multiplex-') as folder:
  root=Path(folder);home=root/'isolated-home';home.mkdir();(home/'.multiplex-lab').touch()
  helpers=root/'Helpers';helpers.mkdir();shutil.copy2(source/'Helpers/Service',helpers/'Service')
  resources=root/'Resources';shutil.copytree(source/'Resources',resources)
  (resources/'service.py').rename(resources/'packaged.py');shutil.copyfile(__file__,resources/'service.py')
  subprocess.run([helpers/'Service'],cwd=home,check=True,timeout=45,env=dict(HOME=str(home),PATH='/nonexistent',TMPDIR=str(root)))
