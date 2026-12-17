"""Exercise CI cache pruning against a stub gh."""

import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts/ci-prune-caches.sh"


class CIPruneCachesTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="ci prune ")
        self.addCleanup(self.temp.cleanup)
        root = Path(self.temp.name)
        stub = root / "stub"
        stub.mkdir()
        self.calls = root / "gh.jsonl"
        gh = stub / "gh"
        gh.write_text('''#!/usr/bin/env python3
import json, os, sys
args = sys.argv[1:]
with open(os.environ["GH_CALLS"], "a") as stream:
    stream.write(json.dumps(args) + "\\n")
if args[:2] == ["cache", "list"]:
    if "GH_LIST_EXIT" in os.environ:
        sys.exit(int(os.environ["GH_LIST_EXIT"]))
    print(os.environ["GH_LISTING"])
elif args[:2] == ["cache", "delete"]:
    sys.exit(int(os.environ.get("GH_DELETE_EXIT", "0")))
''')
        gh.chmod(0o755)
        self.env = dict(
            os.environ,
            PATH=f"{stub}:{os.environ['PATH']}",
            GH_CALLS=str(self.calls),
            GITHUB_REPOSITORY="owner/repo",
            GITHUB_REF="refs/heads/dev",
            PREFIX="go-v1-",
            KEEP="go-v1-new",
        )

    def run_script(self, listing, **env):
        environment = dict(self.env, GH_LISTING=json.dumps(listing), **env)
        result = subprocess.run(["bash", str(SCRIPT)], env=environment, capture_output=True, text=True)
        calls = [json.loads(line) for line in self.calls.read_text().splitlines()] if self.calls.exists() else []
        return result, calls

    def test_deletes_only_superseded_entries_of_the_branch(self):
        result, calls = self.run_script([{"id": 1, "key": "go-v1-old"}, {"id": 2, "key": "go-v1-new"}, {"id": 3, "key": "go-v1-older"}])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(calls[0], ["cache", "list", "--repo", "owner/repo", "--ref", "refs/heads/dev", "--key", "go-v1-", "--limit", "100", "--json", "id,key"])
        self.assertEqual(calls[1:], [["cache", "delete", "1", "--repo", "owner/repo"], ["cache", "delete", "3", "--repo", "owner/repo"]])

    def test_keeps_everything_when_the_new_entry_is_missing(self):
        result, calls = self.run_script([{"id": 1, "key": "go-v1-old"}])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(calls), 1)
        self.assertIn("::warning::cache go-v1-new is not listed", result.stdout)

    def test_api_failures_are_warnings(self):
        result, calls = self.run_script([], GH_LIST_EXIT="1")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(calls), 1)
        self.assertIn("::warning::listing go-v1- caches failed", result.stdout)
        self.calls.unlink()
        result, calls = self.run_script([{"id": 1, "key": "go-v1-old"}, {"id": 2, "key": "go-v1-new"}], GH_DELETE_EXIT="1")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("::warning::deleting cache 1 failed", result.stdout)

    def test_requires_its_inputs(self):
        for name in ("GITHUB_REPOSITORY", "GITHUB_REF", "PREFIX", "KEEP"):
            with self.subTest(name=name):
                environment = dict(self.env, GH_LISTING="[]")
                del environment[name]
                result = subprocess.run(["bash", str(SCRIPT)], env=environment, capture_output=True, text=True)
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse(self.calls.exists())


if __name__ == "__main__":
    unittest.main()
