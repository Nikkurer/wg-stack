import importlib.util
import ipaddress
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch


path = Path(__file__).resolve().parents[1] / "scripts/check-client-egress.py"
spec = importlib.util.spec_from_file_location("client_egress", path)
egress = importlib.util.module_from_spec(spec)
spec.loader.exec_module(egress)


class ClientEgressTest(unittest.TestCase):
    def test_myip_address_not_hostname(self):
        body = """<table class="network-info">
        <tr><th>Ваш IP-адрес</th></tr>
        <tr><td>192.0.2.2</td></tr>
        <tr><th>Имя вашего хоста</th></tr>
        <tr><td>192.0.2.4</td></tr></table>"""
        self.assertEqual(str(egress.parse_address(body)), "192.0.2.2")
        with self.assertRaises(ValueError):
            egress.parse_address("<html>Error from 192.0.2.4</html>")

    def test_retry_only_for_ru_mismatch(self):
        args = SimpleNamespace(container="test", interface="wg0", ru_poll_interval=2)
        ru = ipaddress.ip_interface("192.0.2.4/24")
        eu = ipaddress.ip_address("192.0.2.2")
        with patch.object(egress, "fetch", side_effect=[eu, ru.ip, eu, eu, eu]), \
                patch.object(egress.time, "sleep") as sleep:
            egress.check(args, "RU", "https://myip.ru/index_small.php", ru)
            with self.assertRaisesRegex(RuntimeError, "observed 192.0.2.2"):
                egress.check(args, "RU", "test", ru)
            with self.assertRaises(RuntimeError):
                egress.check(args, "EU", "test", ru)
            self.assertEqual(sleep.call_count, 2)
            sleep.assert_called_with(3)
