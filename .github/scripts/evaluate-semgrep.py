#!/usr/bin/env python3
import json
import os
import sys


def fail(message):
    print(f"::error title=Semgrep::{message}")
    sys.exit(1)


if os.environ["SCAN_OUTCOME"] != "success":
    fail(f"the Semgrep scan step ended with {os.environ['SCAN_OUTCOME']}")


def load(path):
    try:
        with open(path) as fd:
            return json.load(fd)
    except (OSError, ValueError) as err:
        fail(f"cannot read {path}: {err}")


sarif = load("semgrep.sarif")
report = load("semgrep.json")

runs = sarif.get("runs") or []
if not runs:
    fail("the SARIF report has no runs")

failed_runs = [
    run
    for run in runs
    if not run.get("invocations")
    or any(inv.get("executionSuccessful") is not True for inv in run["invocations"])
]
if failed_runs:
    fail(f"{len(failed_runs)} of {len(runs)} runs did not execute successfully")

paths = report.get("paths")
scanned = paths.get("scanned") if isinstance(paths, dict) else None
if not isinstance(scanned, list):
    fail("the JSON report does not list the scanned files")


def error_kind(error):
    kind = error.get("type")
    return kind[0] if isinstance(kind, list) and kind else kind


errors = report.get("errors") or []
scanned_errors = [e for e in errors if e.get("path") in scanned]
with_errors = {e.get("path") for e in scanned_errors}
unanalysed = {e.get("path") for e in scanned_errors if error_kind(e) != "PartialParsing"}

results = [r for run in runs for r in run.get("results", [])]
blocking = [r for r in results if not r.get("suppressions")]

for r in blocking:
    loc = r["locations"][0]["physicalLocation"]
    path = loc["artifactLocation"]["uri"]
    line = loc["region"]["startLine"]
    print(f"{path}:{line}  {r['ruleId']}")

suppressed = len(results) - len(blocking)
print(
    f"\nSemgrep scanned {len(scanned)} files, {len(with_errors)} with errors, "
    f"{len(unanalysed)} not analysed: {len(blocking)} blocking, {suppressed} suppressed via nosemgrep"
)

if not scanned:
    if os.environ["DIFF_SCAN"] != "true":
        fail("Semgrep scanned 0 files for the whole tree")
    print("Semgrep scanned 0 files for this diff")
elif len(unanalysed) == len(scanned):
    if os.environ["DIFF_SCAN"] != "true":
        fail("Semgrep could not analyse any file of the whole tree")
    print("::warning title=Semgrep::Semgrep could not analyse any file of this diff")

if not blocking:
    sys.exit(0)

if os.environ["ENFORCE"] != "true":
    print("Report-only for this event; not failing the build.")
    sys.exit(0)

sys.exit(1)
