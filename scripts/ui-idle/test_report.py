from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from report import STATES, idle_rows, surface_rows


class TestMeasurementSummary(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name)

    def file(self, name, lines):
        path = self.path / name
        path.write_text("\n".join(lines))
        return path

    def samples(self, state, cpu):
        return [f"time {state} pid=11 sample={i} cpu={value}% home=0 grid=0 draw=0 "
                "frame=0 previewStarts=0 previewStops=0 activePreviews=0 idleWakeups=0 interrupts=3 gpuTicks=0"
                for i, value in enumerate(cpu, 1)]

    def test_pair_before_median(self):
        paths = []
        for mode in ("true", "false"):
            lines = ["time live=" + mode]
            for state in STATES:
                cpu = (20, 1, 2) if state == "classic-host" else (1, 10, 2)
                lines.extend(self.samples(state, cpu))
            paths.append(self.file(mode, lines))
        rows = idle_rows(paths)
        self.assertEqual(len(rows), 10)
        self.assertEqual(rows[3][:3], ["Демо", "classic-total", "11.0000 (4.0000–21.0000)"])
        self.assertEqual(rows[8][-2], "6")

    def test_standalone_closed_series(self):
        lines = ["time live=false"] + self.samples("closed", (.0232, .0191, .0122))
        rows = idle_rows([self.file("demo", lines)], closed=True)
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0][2], "0.0191 (0.0122–0.0232)")
        for bad in [lines[:-1], lines + lines[1:], lines[:1],
                    *[lines[:-1] + [lines[-1].replace(a, b)] for a, b in (
                        ("pid=11", "pid=12"), ("cpu=0.0122%", "cpu=nan%"),
                        ("grid=0", ""), ("frame=0", "frame=1"), ("activePreviews=0", ""))]]:
            with self.assertRaises(ValueError):
                idle_rows([self.file("bad", bad)], closed=True)

    def test_render_duration(self):
        lines = [f"BenchmarkSoftSurface/{scale}/{scene}-8 100 {ns} ns/op 0 B/op"
                 for scale in ("1x", "2x") for scene in ("idle", "video")
                 for ns in (3000000, 1000000, 9000000)]
        rows = surface_rows([self.file("go", lines)])
        self.assertEqual(len(rows), 4)
        self.assertEqual(rows[-1], ["2x", "video", "3", "3.000000 (1.000000–9.000000)"])
        with self.assertRaises(ValueError):
            surface_rows([self.file("invalid", lines[:-1])])
