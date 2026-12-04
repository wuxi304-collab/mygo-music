from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location(
    "design_d5_performance", Path(__file__).with_name("design-d5-performance.py")
)
assert spec is not None and spec.loader is not None
performance = importlib.util.module_from_spec(spec)
spec.loader.exec_module(performance)


class IdleFrameCountingTests(unittest.TestCase):
    def parse(self, count: int, repaints: int) -> dict:
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            records = []
            for number in range(1, count + 1):
                elapsed = 16.0 + (number - 1) * 9.0 / max(1, count - 1)
                for _ in range(repaints):
                    records.append({
                        "observed_monotonic_s": 100.0 + elapsed,
                        "observed_epoch_ns": 0,
                        "stream": "stderr",
                        "line": f"mygo: frame {number} took 0.5 ms: build 0.0, layout 0.0, paint 0.0, present 0.0",
                    })
            (directory / "stderr.observed.jsonl").write_text(
                "".join(json.dumps(record) + "\n" for record in records),
                encoding="utf-8",
            )
            return performance.parse_frames(directory, 100.0, 1.0, 26.0, 25.0)

    # MyGo can log many GPU repaint passes for one requested idle frame.
    def test_repaint_records_do_not_become_additional_idle_frames(self):
        stats = self.parse(4, 28)
        self.assertEqual(stats["final_window_frames"], 4)
        self.assertEqual(stats["final_window_frame_records"], 112)
        self.assertEqual(stats["final_window_fps"], 0.4)
        self.assertEqual(performance.idle_verdict(stats), "PASS")

    # The corrected gate must still fail sustained unique frame requests.
    def test_sustained_unique_frames_still_fail_the_unchanged_bound(self):
        self.assertEqual(performance.idle_verdict(self.parse(30, 1)), "PASS")
        stats = self.parse(31, 1)
        self.assertEqual(stats["final_window_frames"], 31)
        self.assertGreater(stats["final_window_fps"], performance.IDLE_BOUND_FPS)
        self.assertEqual(performance.idle_verdict(stats), "FAIL")


class IdleSettlementTests(unittest.TestCase):
    # Repaint records must not postpone the quiet period, but a new frame must.
    def test_settlement_resets_only_for_a_new_unique_frame(self):
        seen, last_change, changed = performance.update_idle_settlement(set(), 0.0, {1, 2}, 1.0)
        self.assertTrue(changed)
        seen, last_change, changed = performance.update_idle_settlement(seen, last_change, {1, 2}, 2.0)
        self.assertFalse(changed)
        self.assertEqual(last_change, 1.0)
        seen, last_change, changed = performance.update_idle_settlement(seen, last_change, {1, 2, 3}, 3.0)
        self.assertTrue(changed)
        self.assertEqual(last_change, 3.0)
        self.assertEqual(seen, {1, 2, 3})

    # A loading burst before the declared quiet period must not enter the idle window.
    def test_loading_burst_then_quiescence_has_an_idle_window(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            records = []
            for number, elapsed in enumerate((21.0, 21.1, 21.2, 21.3, 23.0, 23.1), 1):
                records.append({
                    "observed_monotonic_s": elapsed,
                    "observed_epoch_ns": 0,
                    "stream": "stderr",
                    "line": f"mygo: frame {number} took 0.5 ms: build 0.0, layout 0.0, paint 0.0, present 0.0",
                })
            path = directory / "stderr.observed.jsonl"
            path.write_text("".join(json.dumps(record) + "\n" for record in records), encoding="utf-8")
            observed = performance.observed_frame_numbers(directory)
            seen, last_change, changed = performance.update_idle_settlement({1}, 20.0, observed, 23.5)
            self.assertTrue(changed)
            seen, last_change, changed = performance.update_idle_settlement(seen, last_change, observed, 25.5)
            self.assertFalse(changed)
            self.assertGreaterEqual(25.5 - last_change, performance.IDLE_SETTLE_QUIET_SECONDS)
            stats = performance.parse_frames(directory, 100.0, 1.0, 35.5, 25.0)
            self.assertEqual(stats["final_window_frames"], 0)
            self.assertEqual(performance.idle_verdict(stats), "PASS")
            self.assertEqual(seen, {1, 2, 3, 4, 5, 6})


if __name__ == "__main__":
    unittest.main()
