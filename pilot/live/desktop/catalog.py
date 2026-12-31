"""Small per-project read-only model cache; never blocks the command pipe."""
from collections import OrderedDict
import copy,threading,time
import compose

class CatalogCache:
    def __init__(self,connect):
        self.connect=connect
        self.lock=threading.RLock()
        self.entries=OrderedDict()
        self.loading=None
        self.client=None
        self.closed=False

    def snapshot(self,cwd):
        with self.lock:
            if self.closed:return [],False
            old=self.entries.get(cwd,([],0))
            if old[1]>time.monotonic():return copy.deepcopy(old[0]),False
            if self.loading is None:
                while len(self.entries)>=8 and cwd not in self.entries:self.entries.popitem(last=False)
                self.entries[cwd]=old
                self.loading=cwd
                threading.Thread(target=self._load,args=(cwd,),daemon=True).start()
            return copy.deepcopy(old[0]),True

    def _load(self,cwd):
        client=None
        models=None
        try:
            client=self.connect(cwd)
            with self.lock:
                if self.closed:return
                self.client=client
            models=compose.catalog(client)
        except compose.ERRORS:pass
        finally:
            if client is not None:
                try:client.close()
                except compose.ERRORS:pass
            with self.lock:
                if not self.closed:
                    previous=self.entries.get(cwd,([],0))[0]
                    self.entries[cwd]=(models if models is not None else previous,time.monotonic()+(60 if models is not None else 5))
                self.client=None
                self.loading=None

    def close(self):
        with self.lock:
            self.closed=True
            client=self.client
            self.entries.clear()
        if client is not None:
            try:client.close()
            except compose.ERRORS:pass
