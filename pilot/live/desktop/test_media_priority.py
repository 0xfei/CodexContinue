"""Packaged feed must not wait for video duration conversion; synthetic only."""
from pathlib import Path
import contextlib,datetime,json,os,shutil,sqlite3,subprocess,sys,tempfile,threading,time

def main():
 import library
 home=Path.home().resolve();assert home.name=='isolated-home' and (home/'.media-priority-lab').exists()
 library.CODEX=home
 cwd=home/'project';cwd.mkdir()
 movie=cwd/'movie.mp4';movie.write_bytes(b'\x00\x00\x00\x18ftypmp42'+b'0'*40)
 tid='aaaaaaaa-aaaa-4aaa-8aaa-000000000001';turn='bbbbbbbb-bbbb-4bbb-8bbb-000000000001'
 (home/'sessions').mkdir()
 path=home/'sessions'/(tid+'.jsonl')
 def add(kind,**fields):
  with path.open('a') as out:
   print(json.dumps(dict(type='event_msg',timestamp=datetime.datetime.now(datetime.timezone.utc).isoformat(),
       payload=dict(type=kind,turn_id=turn,**fields))),file=out)
 add('task_started');add('user_message',message='make a video')
 add('task_complete',last_agent_message='[movie](movie.mp4)')
 with sqlite3.connect(home/'state_5.sqlite') as db:
  db.execute('CREATE TABLE threads(id,rollout_path,cwd,name,first_user_message,archived,source,updated_at)')
  db.execute("INSERT INTO threads VALUES(?,?,?,?,?,0,'vscode',?)",(tid,str(path),str(cwd),'synthetic video','unused',time.time()))
 entered,release=threading.Event(),threading.Event()
 calls=[]
 def thumbnail(ref,kind,index=0):
  assert kind=='probe'
  calls.append(ref);entered.set();release.wait(5)
  return b'4000'
 library.thumbnail=thumbnail
 with contextlib.closing(library.Library()) as lib:
  start=time.monotonic();lib.refresh();elapsed=time.monotonic()-start
  assert entered.wait(1) and elapsed<.5,(elapsed,calls)
  assert len(lib.rows)==1 and not lib.rows[0].get('Videos')
  for _ in range(4):
   start=time.monotonic();lib.refresh();assert time.monotonic()-start<.1
  assert len(calls)==1 and len(lib.probe_jobs)==1
  release.set()
  deadline=time.monotonic()+2
  while not all(f.done() for f in lib.probe_jobs.values()) and time.monotonic()<deadline:time.sleep(.005)
  lib.refresh() # no sleep for the periodic scan and no source/SQLite append
  assert lib.rows[0]['Videos'][0]['Millis']==4000 and not lib.probe_jobs
  assert len(calls)==1
  lib.refresh(True);assert len(calls)==1,'known identity reprobed'
  movie.unlink();lib.refresh(True)
  assert not lib.rows[0].get('Videos') and not lib.probes
  # Invalidating a source also invalidates its completed duration cache.
  movie.write_bytes(b'\x00\x00\x00\x18ftypmp42'+b'1'*45)
  release.clear();entered.clear();lib.refresh(True);assert entered.wait(1) and len(calls)==2
  movie.unlink();lib.refresh(True);assert not lib.probe_jobs and not lib.rows[0].get('Videos')
  release.set()
  print('PASS packaged feed nonblocking during withheld video probe; completion invalidates refresh; file removal/replacement isolated')
  print(json.dumps(dict(firstFeedMs=round(elapsed*1000,2),probeCalls=len(calls))))
  # Conversions return only explicit notReady, with no empty-image success.
  entered.clear();release.clear()
  def convert(ref,kind,index=0):
   entered.set();release.wait(5)
   return b'converted-image'
  library.thumbnail=convert
  image='a'*32;lib.refs[image]=b'input-image'
  start=time.monotonic();reply=lib.media('preview',image)
  assert reply==dict(Status='notReady') and time.monotonic()-start<.1
  assert entered.wait(1)
  assert lib.media('tiny',image)==dict(Status='notReady')
  assert lib.media('thumbs',lib.rows[0]['revision'])['Status']=='ok' # no result images
  start=time.monotonic();lib.refresh();assert time.monotonic()-start<.1
  release.set()
  deadline=time.monotonic()+2
  while time.monotonic()<deadline:
   reply=lib.media('preview',image)
   if reply['Status']!='notReady':break
   time.sleep(.005)
  assert reply['Status']=='ok' and reply['Images'][image]
  # Cache whole images within its byte budget; no slices or unbounded queue.
  library.thumbnail=lambda *args:b'x'*(2<<20)
  for i in range(12):
   while lib.render('cache-'+str(i),b'synthetic','preview') is None:time.sleep(.005)
  assert len(lib.media_jobs)<=16
  assert sum(len(f.result()) for _,f in lib.media_jobs.values() if f.done())<=8<<20
  print('PASS preview/tiny explicit notReady releases feed, later result exact, whole-object memory budget')

if __name__=='__main__':
 source=Path(sys.argv[1]).resolve(strict=True)/'Contents'
 with tempfile.TemporaryDirectory(prefix='ct-media-priority-') as folder:
  root=Path(folder);home=root/'isolated-home';home.mkdir();(home/'.media-priority-lab').touch()
  helpers=root/'Helpers';helpers.mkdir();shutil.copy2(source/'Helpers/Service',helpers/'Service')
  resources=root/'Resources';shutil.copytree(source/'Resources',resources)
  shutil.copyfile(__file__,resources/'service.py')
  subprocess.run([helpers/'Service'],cwd=home,check=True,timeout=20,env=dict(HOME=str(home),PATH='/nonexistent',TMPDIR=str(root)))
