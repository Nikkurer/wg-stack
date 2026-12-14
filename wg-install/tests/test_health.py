import importlib.util
import sys
import unittest
from pathlib import Path
from unittest.mock import patch


def load(name, file):
    path = Path(__file__).resolve().parents[1] / file
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


with patch.dict(sys.modules, client_egress=load("client_egress", "scripts/check-client-egress.py")):
    probe = load("probe", "roles/wg_mon/files/probe.py")


class ProbeTests(unittest.TestCase):
    def test_slow_checks_only_count_actual_measurements(self):
        state = {}
        jobs = [("dns", 60, lambda: True), ("bgp", 300, lambda: False)]
        with patch.object(probe, "checks", return_value=jobs):
            for minute in range(11):
                state = probe.tick({}, state, 1000 + minute * 60)
                self.assertEqual(state["bgp"]["failures"], minute // 5 + 1)
                self.assertEqual(state["dns"]["checked"], 1000 + minute * 60)
        self.assertEqual(state["bgp"]["since"], 1000)
        recovered = probe.record(state["bgp"], True, 1900)
        self.assertEqual(recovered["recovered"], 1900)
        self.assertEqual(recovered["failures"], 0)

    def test_transient_error(self):
        failed = probe.record({}, False, 100)
        self.assertEqual(probe.record(failed, True, 160)["recovered"], 0)
