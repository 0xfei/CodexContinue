"""Exercise the actual generated Mac bridge without an account, model, or paired phone."""
import datetime
import json
import queue
import sys
import tempfile
import unittest
import uuid
from pathlib import Path
from unittest.mock import Mock, patch

import shutil
class TestQuestions(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp=tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.tmp.cleanup)
        path=Path(cls.tmp.name).resolve()
        shutil.copytree(APP/"Contents/Resources",path,dirs_exist_ok=True)
        modules=("service","service_base","library","bridge","live_client","next_turn","questions")
        old={k:sys.modules.pop(k,None) for k in modules}
        def restore():
            sys.path.remove(str(path))
            for name,module in old.items():
                sys.modules.pop(name,None)
                if module:sys.modules[name]=module
        cls.addClassCleanup(restore)
        sys.path.insert(0,str(path))
        import service,library,questions
        cls.service,cls.lib,cls.q=service,library,questions
        assert Path(questions.__file__).parent==path

    def setUp(self):
        tmp=tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root=Path(tmp.name).resolve()
        self.tid,self.turn=str(uuid.uuid4()),str(uuid.uuid4())
        self.path=root/"sessions"/(self.tid+".jsonl")
        self.path.parent.mkdir()
        self.lib.CODEX=root
        self.lib.read_index=lambda db:[(self.tid,str(self.path),str(root),"test")]
        self.client=Mock(pending=[],events=queue.Queue())
        self.client.call.return_value=dict(turnId=self.turn)
        b=self.b=self.service.DesktopBridge(root)
        self.addCleanup(b.close)
        self.addCleanup(setattr,b,"client",None)
        b.client,b.turn,b.tid,b.cwd,b.parent=self.client,self.turn,self.tid,str(root),"lab"
        self.append("task_started")
        self.append("item_completed",dict(type="AgentMessage",id="call_one",delivery="async",
            questions=[dict(title="语气？",options=["A","B"]),dict(title="代号？")]))
        self.first,self.second=self.read()

    def append(self,kind,item=None):
        payload=dict(type=kind,thread_id=self.tid,turn_id=self.turn,item=item)
        with self.path.open("a") as f:
            stamp=datetime.datetime.now(datetime.timezone.utc).isoformat()
            f.write(json.dumps(dict(type="event_msg",timestamp=stamp,payload=payload))+"\n")

    def read(self,access=15):
        v=self.b.event(dict(Op="read",QuestionScan=True,Value="input-1",QueueAccess=access))["View"]
        return v.get("Current",{}).get("Questions",[])

    def command(self,q,text="A"):
        return dict(Op="submit",Kind="answer",ID=str(uuid.uuid4()),QueueAccess=15,Text=text,
            Revision=q["revision"],ActionRef=q["actionRef"],Expires=self.lib.millis()+10000)

    def test_same_title_and_original_index(self):
        self.append("item_completed",dict(type="AgentMessage",id="call_two",delivery="async",
            questions=[dict(title="代号？")]))
        second=next(q for q in self.read() if q["revision"]==self.second["revision"])
        cmd=self.command(second,'North 42 "hello"\n中文')
        self.assertEqual(self.b.event(cmd)["Status"],"accepted")
        self.assertEqual(self.b.event(self.command(second))["Status"],"expired")
        self.client.call.assert_called_once()
        method=self.client.call.call_args
        self.assertEqual(method.args,("turn/steer",))
        self.assertEqual(method.kwargs["expectedTurnId"],self.turn)
        self.assertEqual(method.kwargs["threadId"],self.tid)
        text=method.kwargs["input"][0]["text"]
        record,=json.loads(text[len(self.q.OPEN):-len(self.q.CLOSE)])
        self.assertEqual(json.loads(record["questionItemId"]),[self.q.TOOL,"call_one",1])
        self.assertEqual((record["question"],record["answer"]),("代号？",cmd["Text"]))

    def test_desktop_already_answered(self):
        cmd=self.command(self.first)
        data=[dict(questionItemId=json.dumps([self.q.TOOL,"call_one",0]),question="语气？",answer="B")]
        text=self.q.OPEN+"\n"+json.dumps(data)+"\n"+self.q.CLOSE
        self.append("item_completed",dict(type="UserMessage",content=[dict(type="text",text=text)]))
        self.assertEqual(self.b.event(cmd)["Status"],"expired")
        self.assertEqual([q["Title"] for q in self.read()],["代号？"])
        self.client.call.assert_not_called()

    def test_old_turn(self):
        cmd=self.command(self.first)
        self.append("task_complete")
        self.turn=str(uuid.uuid4())
        self.append("task_started")
        self.assertEqual(self.b.event(cmd)["Status"],"expired")
        self.client.call.assert_not_called()

    def test_expired(self):
        cmd=self.command(self.first)
        with patch.object(self.lib,"millis",return_value=self.first["Until"]+5):
            self.assertEqual(self.read(),[])
            self.assertEqual(self.b.event(cmd)["Status"],"expired")
        self.client.call.assert_not_called()

    def test_restricted(self):
        for changes in [dict(QueueAccess=3),dict(ActionRef=self.second["actionRef"]),dict(Expires=1),
                        dict(Text=self.q.OPEN),dict(Text="a\u202eb"),dict(Photo="a"),dict(Text="测"*1500)]:
            cmd=self.command(self.first)
            cmd.update(changes)
            self.assertIn(self.b.event(cmd)["Status"],("expired","denied"))
        self.assertTrue(all(not q["CanAnswer"] and not q["actionRef"] for q in self.read(3)))
        self.client.call.assert_not_called()

    def test_unknown_receipt(self):
        self.client.call.side_effect=TimeoutError()
        cmd=self.command(self.first)
        self.assertEqual(self.b.event(cmd)["Status"],"unverified")
        self.assertEqual(self.b.event(dict(Op="receipt",ID=cmd["ID"]))["Status"],"unverified")
        self.assertEqual(self.b.event(self.command(self.first))["Status"],"expired")
        self.client.call.assert_called_once()


if __name__=="__main__":
    APP=Path(sys.argv.pop(1)).resolve(strict=True)
    unittest.main()
