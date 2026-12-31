"""Measure local source->feed->timeline projection, not network or native Remote."""
import contextlib,datetime,json,os,shutil,sqlite3,subprocess,sys,tempfile,time
from pathlib import Path

def main():
 import library,packaged,multiplex
 home=Path.home().resolve();assert home.name=='isolated-home' and (home/'.realtime-lab').exists()
 library.CODEX=home
 tid='aaaaaaaa-aaaa-4aaa-8aaa-000000000001';turn='bbbbbbbb-bbbb-4bbb-8bbb-000000000001'
 path=home/'sessions'/(tid+'.jsonl');path.parent.mkdir();cwd=home/'project';cwd.mkdir()
 def add(kind,source='event_msg',**fields):
  now=datetime.datetime.now(datetime.timezone.utc)
  line=json.dumps(dict(type=source,timestamp=now.isoformat(),payload=dict(type=kind,turn_id=turn,**fields)))+'\n'
  with path.open('a') as f:f.write(line);f.flush();os.fsync(f.fileno())
  return int(now.timestamp()*1000)
 with sqlite3.connect(home/'state_5.sqlite') as db:
  db.execute('CREATE TABLE threads(id,rollout_path,cwd,name,first_user_message,archived,source,updated_at)')
  db.execute("INSERT INTO threads VALUES(?,?,?,?,?,0,'vscode',?)",(tid,str(path),str(cwd),'test','unused',time.time()))
 add('task_started');add('user_message',message='confirmed prompt',images=['data:image/jpeg;base64,'+'A'*(8<<20)])
 add('agent_message',message='first public output')
 # An unrelated large tool record must neither become a prompt nor a log export.
 add('item_completed',thread_id=tid,item=dict(type='CommandExecution',id='large',command='PRIVATE_SENTINEL',status='completed',aggregated_output='X'*(32<<20)))
 with contextlib.closing(multiplex.MultiplexBridge(home,packaged.DesktopBridge,connect=None)) as broker:
  def read():
   reply=broker.event(dict(Op='read'));assert reply['Status']=='ok';return reply
  def head(row):
   reply=broker.event(dict(Op='history',ID='t1:'+row['revision'],Value='f'*64))
   assert reply['Status']=='ok',reply['Status']
   return json.loads(reply['Body'])
  started=time.monotonic();initial=read();cold_ms=(time.monotonic()-started)*1000
  old=initial['View']['revision'];row=initial['View']['Rows'][0]
  point=time.monotonic();first=head(row);cold_timeline_ms=(time.monotonic()-point)*1000
  index=next(iter(broker.timeline.active.values()))
  scanned=index.scanned
  timings=[]
  for i in range(5):
   at=add('agent_message',message='public update '+str(i))
   start=time.monotonic();reply=read();feed_ms=(time.monotonic()-start)*1000
   row=reply['View']['Rows'][0];assert row['Updated']==at and row['Summary']=='public update '+str(i)
   assert reply['View']['revision']!=old;old=reply['View']['revision']
   point=time.monotonic();segment=head(row);timeline_ms=(time.monotonic()-point)*1000
   assert segment['Prompt']['Text']=='confirmed prompt' and segment['Updates'][-1]['Text']=='public update '+str(i)
   timings.append(dict(feedMs=round(feed_ms,2),timelineMs=round(timeline_ms,2)))
  assert index.scanned-scanned<10000,'warm timeline rescanned the image/tool record'
  # Activity is metadata only; raw arguments and outputs cannot enter the feed.
  at=add('item_started',thread_id=tid,item=dict(type='CommandExecution',id='command',command='PRIVATE_SENTINEL',aggregated_output='PRIVATE_SENTINEL'))
  reply=read();row=reply['View']['Rows'][0]
  assert row['Activity']==dict(At=at,State='running',Kind='command') and row['Updated']==at
  assert row['Summary']=='public update 4' and 'PRIVATE_SENTINEL' not in json.dumps(reply['View'])
  at=add('item_completed',thread_id=tid,item=dict(type='CommandExecution',id='command',exit_code=3,status='completed',command='PRIVATE_SENTINEL'))
  row=read()['View']['Rows'][0]
  assert row['Activity']==dict(At=at,State='failed',Kind='command')
  # Completion retains the previously public progress instead of erasing it.
  add('task_complete',last_agent_message='final public result')
  row=read()['View']['Rows'][0];completed=head(row)
  assert completed['State']=='completed' and completed['Result']['Text']=='final public result'
  assert completed['Updates'][-1]['Text']=='public update 4'
  assert 'PRIVATE_SENTINEL' not in json.dumps(completed)
  print(json.dumps(dict(coldFeedMs=round(cold_ms,2),coldTimelineMs=round(cold_timeline_ms,2),appends=timings,warmTimelineNewBytes=index.scanned-scanned),sort_keys=True))
  print('PASS append invalidation without SQLite update, bounded incremental timeline, safe activity metadata and completed progress retention')

if __name__=='__main__':
 source=Path(sys.argv[1]).resolve(strict=True)/'Contents'
 with tempfile.TemporaryDirectory(prefix='ct-realtime-') as folder:
  root=Path(folder);home=root/'isolated-home';home.mkdir();(home/'.realtime-lab').touch()
  helpers=root/'Helpers';helpers.mkdir();shutil.copy2(source/'Helpers/Service',helpers/'Service')
  resources=root/'Resources';shutil.copytree(source/'Resources',resources)
  (resources/'service.py').rename(resources/'packaged.py');shutil.copyfile(__file__,resources/'service.py')
  subprocess.run([helpers/'Service'],cwd=home,check=True,timeout=45,env=dict(HOME=str(home),PATH='/nonexistent',TMPDIR=str(root)))
