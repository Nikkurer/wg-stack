import importlib.util
import json
import subprocess
import unittest
from pathlib import Path
from unittest.mock import patch

path = Path(__file__).resolve().parents[1] / "roles/dns_domain_ru/files/wg_force_eu.py"
spec = importlib.util.spec_from_file_location("wg_force_eu", path)
eu = importlib.util.module_from_spec(spec)
spec.loader.exec_module(eu)


class ForceEU(unittest.TestCase):
    def setUp(self):
        self.run = patch.object(eu, "run").start()
        self.addCleanup(patch.stopall)
        self.row = dict(dst="8.8.8.8", gateway="10.0.0.2", metric=15, dev="wg-ru-eu")

    def sync(self, *names):
        eu.sync("wg-vpn", "10.0.0.2", "10.0.1.1", names)

    def test_change_and_shared_ip(self):
        self.run.side_effect = ["cdn.example.\n1.1.1.1\n", "1.1.1.1\n", json.dumps([self.row]), "", ""]
        self.sync("a.example", "b.example")
        calls = self.run.call_args_list
        self.assertIn("196", calls[2].args)
        self.assertEqual(calls[3].args[3:5], ("replace", "1.1.1.1/32"))
        self.assertEqual(calls[4].args[3:5], ("del", "8.8.8.8/32"))

    def test_no_churn(self):
        self.run.side_effect = ["8.8.8.8\n", json.dumps([self.row])]
        self.sync("a.example")
        self.assertEqual(self.run.call_count, 2)

    def test_empty_list_only_deletes_owned_hosts(self):
        rows = [self.row, dict(self.row, dev="net0"), dict(self.row, metric=45, dst="1.1.1.1"),
                dict(self.row, dst="8.8.0.0/16")]
        self.run.side_effect = [json.dumps(rows), ""]
        self.sync()
        self.assertEqual(self.run.call_args.args[3:5], ("del", "8.8.8.8/32"))
        self.assertIn("196", self.run.call_args.args)

    def test_bad_dns_preserves_routes(self):
        for result in ("", "127.0.0.1\n", "192.168.1.1\n", "224.0.0.1\n"):
            self.run.side_effect = [result, json.dumps([self.row])]
            with self.assertRaises(SystemExit):
                self.sync("a.example")


class HTTPSProbe(unittest.TestCase):
    def test_bounded_get_keeps_real_http_status(self):
        for status in ("200", "302", "403", "503"):
            with self.subTest(status=status), patch.object(eu, "run") as run:
                run.side_effect = subprocess.CalledProcessError(63, "curl", output=status)
                self.assertEqual(eu.probe("a.example", "8.8.8.8"), int(status))
                args = run.call_args.args
                self.assertEqual(args[args.index("--max-filesize") + 1], "1")
                for flag in ("--head", "--insecure", "-k", "-L", "--range"):
                    self.assertNotIn(flag, args)

    def test_empty_body_and_invalid_responses(self):
        with patch.object(eu, "run", side_effect=["204", "000", "100", "200junk"]):
            self.assertEqual([eu.probe("a.example", "8.8.8.8") for _ in range(4)],
                             [204, 0, 0, 0])

    def test_real_failures_are_not_success(self):
        for error in (subprocess.CalledProcessError(63, "curl", output="000"),
                      subprocess.CalledProcessError(60, "curl", output="000"),
                      subprocess.CalledProcessError(28, "curl", output="000"),
                      subprocess.TimeoutExpired("docker", 7)):
            with patch.object(eu, "run", side_effect=error):
                self.assertEqual(eu.probe("a.example", "8.8.8.8"), 0)


class ManagedRoutes(unittest.TestCase):
    def setUp(self):
        import tempfile
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name) / "domains.json"
        self.path.write_text("{}")
        self.cfg = dict(table="vpn", gateway="10.0.0.2", dns="10.0.1.1", state=str(self.path))
        self.current = {}
        self.addCleanup(patch.stopall)
        patch.object(eu, "routes", return_value=self.current).start()
        patch.object(eu, "apply", side_effect=self.apply).start()
        self.lookup = patch.object(eu, "lookup", return_value=["8.8.8.8"]).start()

    def apply(self, table, gateway, desired):
        self.current.clear()
        self.current.update(dict.fromkeys(desired, gateway))

    def test_shared_and_stale(self):
        for name in ("one.example", "two.example", "one.example"):
            eu.manage(self.cfg, "add", name)
        self.assertEqual(len(eu.manage(self.cfg, "list", "")["domains"]), 2)
        self.lookup.return_value = []
        self.assertTrue(eu.manage(self.cfg, "refresh", "")["domains"][0]["stale"])
        self.assertEqual(eu.manage(self.cfg, "add", "bad.example")["error"], "dns")
        eu.manage(self.cfg, "remove", "one.example")
        self.assertIn("8.8.8.8", self.current)
        eu.manage(self.cfg, "remove", "two.example")
        self.assertEqual(self.current, {})
        self.assertEqual(json.loads(self.path.read_text()), {})

    def test_probe_is_pinned_and_requires_membership(self):
        self.assertEqual(eu.manage(self.cfg, "check", "a.example")["error"], "missing")
        eu.manage(self.cfg, "add", "a.example")
        with patch.object(eu, "run", side_effect=['[{"dev":"wg-ru-eu","gateway":"10.0.0.2"}]', "200"]) as run:
            self.cfg["source"] = "10.0.0.1"
            self.assertEqual(eu.manage(self.cfg, "check", "a.example")["http"], 200)
            self.assertIn("a.example:443:8.8.8.8", run.call_args.args)
            self.assertNotIn("-L", run.call_args.args)
