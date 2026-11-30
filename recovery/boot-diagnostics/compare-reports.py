#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Compare the filtered pstore excerpts in SM-T630 reports, oldest first."""
import argparse
from collections import defaultdict
from pathlib import Path
import re


def pstore_sections(lines):
    sections = {}
    current = None
    for line in lines:
        if line.startswith(("Source: ", "Unavailable: ", "System metadata: ",
                            "Android startup snapshots", "End of report.")):
            current = None
            if line.startswith("Source: /sys/fs/pstore/"):
                current = sections.setdefault(line.removeprefix("Source: "), [])
        elif current is not None:
            current.append(line)
    return {path: "\n".join(body).strip() for path, body in sections.items()}


def describe_console(excerpt):
    starts = re.findall(r"^start \| (?:[0-9.]+ )?(\S+)$", excerpt, re.M)
    observed = []
    if {"recovery", "recovery-usb-trace"}.intersection(starts):
        observed.append("recovery")
    if {"zygote", "zygote_secondary", "bootanim", "surfaceflinger"}.intersection(starts):
        observed.append("Android")
    if not observed:
        return "no identifying service start"
    return "observed service starts for " + ", ".join(observed)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("reports", type=Path, nargs="+", help="saved report.txt files")
    args = parser.parse_args()
    seen = defaultdict(list)
    for path in args.reports:
        try:
            lines = path.read_text().splitlines()
        except (OSError, UnicodeError) as err:
            parser.exit(1, f"{path}: {err}\n")
        if not lines or not lines[0].startswith("SM-T630 first-boot evidence, ") or "End of report." not in lines:
            parser.exit(1, f"{path}: incomplete or unrecognized report\n")
        label = path.parent.name if path.name == "report.txt" else path.name
        print(label)
        for name, body in pstore_sections(lines).items():
            if not any(" | " in line for line in body.splitlines()):
                print(f"  {Path(name).name}: no extracted events")
                continue
            previous = seen[name, body]
            details = ["same excerpt as " + ", ".join(previous)] if previous else []
            if Path(name).name.startswith("console-ramoops"):
                details.append(describe_console(body))
            print(f"  {Path(name).name}: " + (". ".join(details) or "first occurrence in supplied reports"))
            previous.append(label)
        for line in lines:
            if line.startswith(("System metadata: ", "Recorder marker unavailable.",
                                "read-only cache mount:", "unexpected /cache filesystem",
                                "r4-ui-1 recorder started.")):
                print("  " + line)


if __name__ == "__main__":
    main()
