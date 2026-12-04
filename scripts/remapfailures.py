#!/usr/bin/env python3
"""remapfailures.py: the failed map chunks and reduce domains of outputs.

Usage: uv run scripts/remapfailures.py OUT_DIR ...

Reads each output's questions.json (its coverage_gap questions) and, for a
failed map chunk, the map cache file holding the failure; prints one line
per failure and how to retry it. A failed reduce is retried by the next run
of its output on its own; a failed map chunk stays cached until its file is
removed. An OUT_DIR without questions.json is skipped. Never writes.
"""

import glob
import json
import os
import sys


def failed_chunks(out):
    """(path, "start-end") -> cache file, for the map failures cached in out."""
    files = {}
    for f in sorted(glob.glob(os.path.join(out, ".codetospec", "map", "*.json"))):
        with open(f) as fh:
            o = json.load(fh)
        if o.get("failed"):
            files[(o["path"], f"{o['start_line']}-{o['end_line']}")] = f
    return files


def main(outs):
    total = 0
    for out in outs:
        path = os.path.join(out, "questions.json")
        if not os.path.isfile(path):
            continue
        with open(path) as fh:
            gaps = [
                q
                for q in json.load(fh).get("questions") or []
                if q["kind"] == "coverage_gap"
            ]
        chunks = None
        for q in gaps:
            reason, _, where = q["detail"].partition(" ")
            if reason == "reduce-failed":
                print(
                    f"{out}: reduce of domain {q['subject']} failed (retried by the next run)"
                )
            elif reason == "map-failed":
                chunks = failed_chunks(out) if chunks is None else chunks
                file, _, lines = where.rpartition(":")
                cached = chunks.get((file, lines))
                retry = f"rm {cached}" if cached else "its cache file is gone: rerun"
                print(f"{out}: map of {where} failed; to retry: {retry}")
            else:
                continue
            total += 1
    print(f"{total} failure(s)" if total else "no failure")


if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    main(sys.argv[1:])
