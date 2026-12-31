"""Read-only catalog latency and per-project isolation, with no model process."""
from pathlib import Path
import threading,time

def main():
 from catalog import CatalogCache
 gate=threading.Event();calls=[];closed=[]
 class Client:
  def __init__(self,cwd):self.cwd=cwd
  def call(self,method,**kw):
   assert method=='model/list'
   gate.wait(2)
   return dict(data=[dict(model='fixture-'+self.cwd.name,displayName='Fixture',supportedReasoningEfforts=[],defaultReasoningEffort='low')])
  def close(self):closed.append(self.cwd)
 def connect(cwd):calls.append(cwd);return Client(cwd)
 cache=CatalogCache(connect)
 a,b=Path('/synthetic/a'),Path('/synthetic/b')
 start=time.monotonic();models,pending=cache.snapshot(a)
 assert not models and pending and time.monotonic()-start<.1
 # A second project may wait for the one read-only loader, not the feed IPC.
 start=time.monotonic();other,waiting=cache.snapshot(b)
 assert not other and waiting and time.monotonic()-start<.1
 gate.set()
 for _ in range(100):
  models,pending=cache.snapshot(a)
  if not pending:break
  time.sleep(.005)
 assert models[0]['model']=='fixture-a' and len(calls)==1
 models[0]['model']='caller-local presentation'
 assert cache.snapshot(a)[0][0]['model']=='fixture-a'
 for _ in range(100):
  other,pending=cache.snapshot(b)
  if not pending:break
  time.sleep(.005)
 assert other[0]['model']=='fixture-b' and len(calls)==2
 cache.close();assert len(closed)>=2
 print('PASS cold catalog is nonblocking, project caches isolated, one loader, cleanup')

if __name__=='__main__':main()
