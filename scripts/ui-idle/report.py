"""Summarise complete SayIdle series without publishing addresses or peer logs."""
import argparse
from collections import defaultdict
from math import isfinite
from pathlib import Path
import re
from statistics import median

FIELDS = ("cpu", "grid", "draw", "idleWakeups", "interrupts", "gpuTicks")
STATES = ("system", "classic-host", "classic-child", "closed")


def describe(series, digits):
    return (f"{median(series):.{digits}f} ({min(series):.{digits}f}–{max(series):.{digits}f})"
            if min(series) != max(series) else f"{series[0]:.{digits}f}")


def idle_rows(paths, closed=False):
    samples = defaultdict(dict)
    for path in paths:
        lines = path.read_text().splitlines()
        modes = [line.split("live=")[1] for line in lines if re.search(r" live=(true|false)$", line)]
        if len(modes) != 1:
            raise ValueError(f"Missing or mixed modes in {path}")
        mode = "Сеть" if modes[0] == "true" else "Демо"
        count = 0
        for line in lines:
            match = re.search(r" (system|closed|classic-host|classic-child) (pid=\d+ sample=.*)", line)
            if not match:
                continue
            state, data = match.groups()
            if closed and state != "closed":
                raise ValueError("Expected a closed-window log only")
            values = dict(pair.split("=") for pair in data.split())
            for key in ("home", "frame", "previewStarts", "previewStops", "activePreviews"):
                if values.get(key) != "0":
                    raise ValueError(f"Unexpected or missing activity in {state}: {key}")
            group = samples[mode, state]
            index = int(values["sample"])
            if index in group:
                raise ValueError(f"Duplicate sample {mode} {state} {index}")
            if not values.get("cpu", "").endswith("%") or not set(FIELDS) <= values.keys():
                raise ValueError(f"Incomplete sample {mode} {state} {index}")
            metrics = [float(values["cpu"][:-1]), *(int(values[k]) for k in FIELDS[1:])]
            if any(not isfinite(n) or n < 0 for n in metrics):
                raise ValueError(f"Invalid sample {mode} {state} {index}")
            group[index] = values["pid"], metrics
            count += 1
        if not count:
            raise ValueError(f"No samples in {path}")

    result = []
    for mode in ("Демо", "Сеть"):
        if closed and (mode, "closed") not in samples:
            continue
        rows = {}
        for state in (("closed",) if closed else STATES):
            group = samples[mode, state]
            if set(group) != {1, 2, 3} or len({v[0] for v in group.values()}) != 1:
                raise ValueError(f"Incomplete or mixed series: {mode} {state}")
            rows[state] = [group[i][1] for i in (1, 2, 3)]
        if not closed:
            rows["classic-total"] = [[a+b for a, b in zip(host, child)]
                                     for host, child in zip(rows["classic-host"], rows["classic-child"])]
        for state in ("system", "classic-host", "classic-child", "classic-total", "closed"):
            if state in rows:
                cells = [describe(col, 4 if i == 0 else 0) for i, col in enumerate(zip(*rows[state]))]
                result.append([mode, state, *cells])
    return result


def surface_rows(paths):
    """Each Go benchmark result is a per-operation duration, independent of idle CPU."""
    samples = defaultdict(list)
    for path in paths:
        counts = defaultdict(int)
        for line in path.read_text().splitlines():
            if not line.startswith("BenchmarkSoftSurface/"):
                continue
            match = re.match(r"BenchmarkSoftSurface/([12]x)/(idle|video)(?:-\d+)?\s+[1-9]\d*\s+([\d.]+) ns/op\b", line)
            if not match:
                raise ValueError(f"Invalid benchmark in {path}")
            scale, scene, ns = match.groups()
            counts[scale, scene] += 1
            samples[scale, scene].append(float(ns) / 1e6)
        if len(counts) != 4 or len(set(counts.values())) != 1:
            raise ValueError(f"Incomplete benchmark in {path}")
    return [[scale, scene, str(len(times)), describe(times, 6)]
            for (scale, scene), times in sorted(samples.items())]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--closed", action="store_true", help="only closed-window samples")
    mode.add_argument("--surface", action="store_true", help="BenchmarkSoftSurface output")
    parser.add_argument("paths", nargs="+", type=Path)
    args = parser.parse_args()
    if args.surface:
        rows = surface_rows(args.paths)
        print("| Масштаб | Сцена | Повторы | Present, мс/операцию |")
        print("|---|---|---:|---:|")
    else:
        rows = idle_rows(args.paths, args.closed)
        if args.closed:
            print("| Профиль | Состояние | CPU, % одного ядра | Сетки | Отрисовки | Пробуждения | Прерывания | GPU, отсчёты |")
            print("|---|---|---:|---:|---:|---:|---:|---:|")
    for row in rows:
        print("|", " | ".join(row), "|")
