from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
import unittest
from urllib.parse import parse_qs, urlsplit
from zoneinfo import ZoneInfo

SCRIPT = Path(__file__).resolve().parents[1] / "social"
KEY = "test-key-never-printed"
BUFFER_KEY = "buffer-key-never-printed"


class FakePostiz(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def reply(self, body, status=200):
        data = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        state = self.server.state
        url = urlsplit(self.path)
        if url.path.startswith("/uploads/"):
            if "Authorization" in self.headers:
                state["leaks"] += 1
            return self.reply(state["files"][url.path] + (b"x" if state["alter_files"] else b""))
        if not self.authorized():
            return None
        if url.path.endswith("/integrations"):
            return self.reply([{"id": f"id-{name}", "identifier": name, "name": "MesSeances", "disabled": name in state["disabled"]}
                               for name in ("facebook", "instagram", "threads")])
        query = parse_qs(url.query)
        return self.reply({"posts": [post for post in state["posts"].values()
                                     if query["startDate"][0] <= post["publishDate"] <= query["endDate"][0]]})

    def authorized(self):
        if self.headers.get("Authorization") == KEY:
            return True
        self.reply({"msg": "Invalid API key"}, 401)
        return False

    def body(self):
        return self.rfile.read(int(self.headers.get("Content-Length", 0)))

    def do_POST(self):
        state, data = self.server.state, self.body()
        if not self.authorized():
            return None
        if self.path.endswith("/upload"):
            number = len(state["files"]) + 1
            path = f"/uploads/{number}"
            state["files"][path] = data.split(b"\r\n\r\n", 1)[1].rsplit(b"\r\n--", 1)[0]
            return self.reply({"id": f"media-{number}", "path": f"http://127.0.0.1:{self.server.server_port}{path}"})
        body = json.loads(data)
        state["bodies"].append(body)
        created = []
        for post in body["posts"]:
            post_id = f"post-{len(state['posts']) + 1}"
            state["posts"][post_id] = {
                "id": post_id, "content": post["value"][0]["content"], "publishDate": body["date"],
                "state": "QUEUE" if body["type"] == "schedule" else "DRAFT", "error": None, "releaseURL": None,
                "settings": json.dumps({} if state["drop_settings"] else post["settings"]),
                "integration": {"providerIdentifier": post["integration"]["id"].removeprefix("id-")},
                "attachments": post["value"][0]["image"]}
            created.append({"postId": post_id, "integration": post["integration"]["id"]})
        return self.reply(created)

    def do_PUT(self):
        body = json.loads(self.body())
        *_, post_id, field = self.path.split("/")
        post = self.server.state["posts"][post_id]
        if field == "status":
            post["state"] = "QUEUE" if body["status"] == "schedule" else "DRAFT"
        else:
            post["publishDate"] = body["date"]
        return self.reply({})

    def do_DELETE(self):
        del self.server.state["posts"][self.path.rsplit("/", 1)[1]]
        return self.reply({})


class FakeBuffer(FakePostiz):
    """GraphQL and upload endpoints, reduced to what the script uses."""

    def do_POST(self):
        state, data = self.server.state, self.body()
        if self.headers.get("Authorization") != f"Bearer {BUFFER_KEY}":
            return self.reply({"message": "Unauthorized"}, 401)
        if self.path.endswith("/uploads"):
            asset_id = f"asset-{len(state['files']) + 1}"
            state["files"][f"/uploads/{asset_id}"] = data
            kind = "video" if b"video" in data else "image"
            return self.reply({"id": asset_id, "type": kind, "status": "ready",
                               "source": f"http://127.0.0.1:{self.server.server_port}/uploads/{asset_id}"}, 201)
        body = json.loads(data)
        query, value = body["query"], body["variables"].get("input", {})
        posts = state["buffer_posts"]
        if "createPost" in query:
            if state["buffer_error"]:
                return self.reply({"data": {"createPost": {"__typename": "LimitReachedError", "message": state["buffer_error"]}}})
            post_id = f"{len(posts) + 1:024x}"
            twitter = value.get("metadata", {}).get("twitter", {})
            ids = [{"id": next(iter(asset.values()))["id"]} for asset in value["assets"]]
            thread = [{"text": part["text"], "assets": [{"id": next(iter(asset.values()))["id"]} for asset in part["assets"]]}
                      for part in twitter.get("thread", [])]
            posts[post_id] = {"id": post_id, "status": "draft" if value["saveToDraft"] else "scheduled", "dueAt": value["dueAt"],
                              "text": value["text"], "externalLink": None, "error": None, "assets": ids,
                              "metadata": {"isAiGenerated": twitter.get("isAiGenerated", False), "thread": thread}}
            state["bodies"].append(value)
            data = {"createPost": {"__typename": "PostActionSuccess", "post": {"id": post_id}}}
        elif "editPost" in query:
            posts[value["id"]].update(status="draft" if value["saveToDraft"] else "scheduled", dueAt=value["dueAt"])
            data = {"editPost": {"__typename": "PostActionSuccess", "post": {"id": value["id"]}}}
        elif "deletePost" in query:
            del posts[value["id"]]
            data = {"deletePost": {"__typename": "DeletePostSuccess", "id": value["id"]}}
        elif "organizations" in query:
            data = {"account": {"organizations": [{"id": "org"}]}}
        elif "channels(" in query:
            data = {"channels": [{"id": "id-x", "name": "MesSeances", "service": "twitter",
                                  "isDisconnected": "x" in state["disabled"], "isLocked": False}]}
        else:
            due = value["filter"]["dueAt"]
            data = {"posts": {"edges": [{"node": post} for post in posts.values() if due["start"] <= post["dueAt"] <= due["end"]],
                              "pageInfo": {"hasNextPage": False, "endCursor": None}}}
        return self.reply({"data": data})


class SocialTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)
        self.key_file = self.folder / "key"
        self.key_file.write_text(KEY + "\n")
        self.key_file.chmod(0o600)
        (self.folder / "image.jpg").write_bytes(b"\xff\xd8 image \r\n\r\n bytes \r\n")
        (self.folder / "reel.mp4").write_bytes(b"video bytes")
        self.buffer_key_file = self.folder / "buffer-key"
        self.buffer_key_file.write_text(BUFFER_KEY)
        self.buffer_key_file.chmod(0o600)
        self.state = {"files": {}, "posts": {}, "buffer_posts": {}, "bodies": [], "disabled": [], "leaks": 0,
                      "alter_files": False, "drop_settings": False, "buffer_error": None}
        self.postiz, self.buffer = self.serve(FakePostiz), self.serve(FakeBuffer)
        self.date = (datetime.now() + timedelta(days=30)).strftime("%Y-%m-%dT18:00")
        # The script looks for posts up to 365 days ahead.
        self.new_date = (datetime.now() + timedelta(days=60)).strftime("%Y-%m-%dT10:00")
        new_date = datetime.fromisoformat(self.new_date).replace(tzinfo=ZoneInfo("Europe/Paris"))
        self.new_date_utc = new_date.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M")

    def serve(self, handler):
        server = ThreadingHTTPServer(("127.0.0.1", 0), handler)
        server.state = self.state
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        return f"http://127.0.0.1:{server.server_port}"

    def run_script(self, *args, code=0):
        env = {**os.environ, "POSTIZ_URL": self.postiz, "POSTIZ_KEY_FILE": str(self.key_file),
               "BUFFER_URL": self.buffer, "BUFFER_UPLOAD_URL": self.buffer, "BUFFER_KEY_FILE": str(self.buffer_key_file)}
        result = subprocess.run([sys.executable, str(SCRIPT), *args], env=env, capture_output=True, text=True, timeout=30)
        output = result.stdout + result.stderr
        self.assertEqual(result.returncode, code, output)
        self.assertNotIn(KEY, output)
        self.assertNotIn(BUFFER_KEY, output)
        self.assertNotIn("Traceback", output)
        return output

    def plan(self, *posts, date=None):
        path = self.folder / "plan.json"
        path.write_text(json.dumps({"date": date or self.date, "posts": list(posts)}))
        return str(path)

    def reel(self, **changes):
        return {"channel": "instagram", "text": "Un <Reel> & du son\n\nFin", "media": ["reel.mp4"], "ai": True, "cover": 2.5, **changes}

    def test_creates_drafts_by_default(self):
        plan = self.plan(self.reel(), {"channel": "facebook", "text": "Bonjour", "media": ["image.jpg"]})
        self.assertIn("Drafts only", self.run_script("create", plan))
        body = self.state["bodies"][0]
        self.assertEqual(body["type"], "draft")
        reel, facebook = body["posts"]
        self.assertEqual(reel["value"][0]["content"], "<p>Un &lt;Reel&gt; &amp; du son</p><p></p><p>Fin</p>")
        self.assertEqual(reel["value"][0]["image"][0]["thumbnailTimestamp"], 2500)
        self.assertEqual(reel["settings"], {"post_type": "post", "made_with_ai": True})
        self.assertEqual(facebook["settings"], {"post_type": "post"})
        self.assertEqual(self.state["files"]["/uploads/2"], (self.folder / "image.jpg").read_bytes())
        self.assertEqual(self.state["leaks"], 0)

    def test_paris_time_in_summer_and_winter(self):
        year = datetime.now().year + 1
        self.run_script("create", self.plan(self.reel(), date=f"{year}-01-15T18:00"))
        self.run_script("create", self.plan(self.reel(), date=f"{year}-07-15T18:00"))
        self.assertEqual([body["date"] for body in self.state["bodies"]],
                         [f"{year}-01-15T17:00:00.000Z", f"{year}-07-15T16:00:00.000Z"])

    def test_schedule_option_and_command(self):
        self.assertIn("Scheduled.", self.run_script("create", "--schedule", self.plan(self.reel())))
        self.assertEqual(self.state["posts"]["post-1"]["state"], "QUEUE")
        self.run_script("create", self.plan({"channel": "threads", "text": "Bonjour"}))
        self.run_script("schedule", "post-2")
        self.assertEqual(self.state["posts"]["post-2"]["state"], "QUEUE")
        self.assertIn("must be DRAFT", self.run_script("schedule", "post-2", code=1))

    def test_check_sends_nothing(self):
        self.run_script("create", "--check", self.plan(self.reel()))
        self.assertEqual((self.state["files"], self.state["bodies"]), ({}, []))

    def test_refuses_bad_plans_before_any_upload(self):
        cases = {
            "in the past": (self.reel(), "2020-01-01T10:00"),
            "without a time zone": (self.reel(), self.date + ":00Z"),
            "unknown channel": (self.reel(channel="tiktok"), None),
            "missing or unsupported": (self.reel(media=["absent.mp4"]), None),
            "needs an image": (self.reel(media=[], cover=None), None),
            "single video": (self.reel(media=["image.jpg"]), None),
            "empty text": (self.reel(text=" "), None),
            "accepts only": (self.reel(covr=2), None),
            "only works on x": (self.reel(thread=[{"text": "Suite"}]), None),
            "four media at most": ({"channel": "x", "text": "Bonjour", "media": ["image.jpg"] * 5}, None),
        }
        for message, (post, date) in cases.items():
            with self.subTest(message):
                self.assertIn(message, self.run_script("create", self.plan(post, date=date), code=1))
        self.assertEqual(self.state["files"], {})

    def test_refuses_an_altered_upload(self):
        self.state["alter_files"] = True
        self.assertIn("differs from the original", self.run_script("create", self.plan(self.reel()), code=1))
        self.assertEqual(self.state["bodies"], [])

    def test_reports_a_setting_that_was_not_saved(self):
        self.state["drop_settings"] = True
        self.assertIn("wrong AI label", self.run_script("create", self.plan(self.reel()), code=1))

    def test_refuses_a_disabled_channel_and_a_double_post(self):
        plan = self.plan(self.reel())
        self.run_script("create", plan)
        self.assertIn("within 30 minutes", self.run_script("create", plan, code=1))
        self.run_script("create", "--allow-overlap", plan)
        self.state["disabled"] = ["instagram"]
        self.assertIn("disabled", self.run_script("create", plan, code=1))

    def test_move_and_delete(self):
        self.run_script("create", self.plan(self.reel()))
        self.run_script("move", "post-1", self.new_date)
        self.assertEqual(self.state["posts"]["post-1"]["publishDate"], f"{self.new_date_utc}:00.000Z")
        self.state["posts"]["post-1"]["state"] = "PUBLISHED"
        self.assertIn("must be DRAFT or QUEUE", self.run_script("delete", "post-1", code=1))
        self.state["posts"]["post-1"]["state"] = "QUEUE"
        self.run_script("delete", "post-1")
        self.assertEqual(self.state["posts"], {})

    def test_x_thread_goes_through_buffer(self):
        plan = self.plan({"channel": "x", "text": "Un\n\ndeux", "media": ["image.jpg"], "ai": True,
                          "thread": [{"text": "Trois"}, {"text": "Quatre", "media": ["reel.mp4"]}]},
                         {"channel": "threads", "text": "Bonjour"})
        self.assertIn("thread of 3", self.run_script("create", plan))
        postiz, buffer = self.state["bodies"]
        self.assertEqual([post["integration"]["id"] for post in postiz["posts"]], ["id-threads"])
        self.assertEqual((buffer["saveToDraft"], buffer["mode"], buffer["text"]), (True, "customScheduled", "Un\n\ndeux"))
        self.assertEqual(buffer["metadata"]["twitter"]["thread"], [
            {"text": "Un\n\ndeux", "assets": [{"image": {"id": "asset-1"}}]},
            {"text": "Trois", "assets": []},
            {"text": "Quatre", "assets": [{"video": {"id": "asset-2"}}]}])
        self.assertEqual((self.state["files"]["/uploads/asset-1"], self.state["leaks"]), ((self.folder / "image.jpg").read_bytes(), 0))

    def test_x_draft_is_moved_scheduled_and_deleted(self):
        self.run_script("create", self.plan({"channel": "x", "text": "Bonjour"}))
        post_id, post = next(iter(self.state["buffer_posts"].items()))
        self.assertNotIn("metadata", self.state["bodies"][0])
        self.run_script("move", post_id, self.new_date)
        self.assertEqual((post["status"], post["dueAt"][:16]), ("draft", self.new_date_utc))
        self.run_script("schedule", post_id)
        self.assertEqual(post["status"], "scheduled")
        post["status"] = "sent"
        self.run_script("delete", post_id, code=1)
        post["status"] = "scheduled"
        self.run_script("delete", post_id)
        self.assertEqual(self.state["buffer_posts"], {})

    def test_buffer_errors_are_reported(self):
        self.state["buffer_error"] = "Too many scheduled posts"
        output = self.run_script("create", "--schedule", self.plan({"channel": "x", "text": "Bonjour"}), code=1)
        self.assertIn("Too many scheduled posts", output)
        self.assertIn("Some posts may exist", output)
        self.state["disabled"] = ["x"]
        self.assertIn("x is not connected", self.run_script("create", self.plan({"channel": "x", "text": "Bonjour"}), code=1))

    def test_a_broken_service_does_not_hide_the_other(self):
        self.run_script("create", self.plan({"channel": "threads", "text": "Bonjour"}))
        self.buffer_key_file.write_text("wrong")
        output = self.run_script("list", "--days", "40", code=1)
        self.assertIn("post-1", output)
        self.assertIn("HTTP 401", output)

    def test_key_file_must_be_private_and_valid(self):
        self.key_file.chmod(0o644)
        self.assertIn("chmod 600", self.run_script("channels", code=1))
        self.key_file.chmod(0o600)
        self.key_file.write_text("wrong")
        self.assertIn("HTTP 401", self.run_script("channels", code=1))


if __name__ == "__main__":
    unittest.main()
