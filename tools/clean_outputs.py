#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Trim output/ and test/ to the 20 most recent files.

- output/: newest 20 files are kept, older files are removed.
- test/: newest 20 files are kept; source/support files are always protected
  (currently *_test.go and screenshot_win.py).
"""
from __future__ import annotations

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
LIMIT = 20
PROTECTED_TEST_NAMES = {"screenshot_win.py"}


def protected_test_file(p: Path) -> bool:
    return p.name.endswith("_test.go") or p.name in PROTECTED_TEST_NAMES


def trim(directory: Path, protect=None) -> list[Path]:
    if not directory.exists():
        return []
    files = [p for p in directory.rglob("*") if p.is_file()]
    files.sort(key=lambda p: p.stat().st_mtime, reverse=True)
    removed: list[Path] = []
    kept = 0
    for p in files:
        if protect and protect(p):
            kept += 1
            continue
        if kept < LIMIT:
            kept += 1
            continue
        p.unlink()
        removed.append(p)
    return removed


def main() -> int:
    for label, d, protect in (("output", ROOT / "output", None), ("test", ROOT / "test", protected_test_file)):
        removed = trim(d, protect)
        print(f"{label}: removed {len(removed)} old file(s), kept at most {LIMIT}")
        for p in removed:
            print(f"  - {p.relative_to(ROOT)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
