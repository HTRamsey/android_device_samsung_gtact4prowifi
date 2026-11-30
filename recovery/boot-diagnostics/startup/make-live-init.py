#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Generate fixed cache paths for the previous Android boot's live observations."""
slots = ["reader", "probe"]
for group, count in (("watch", 16), ("stack", 32), ("camera", 28), ("phase", 24)):
    slots.extend(f"{group}{index}" for index in range(count))

print("""service t630-live /system/bin/sh -c "exec /system/bin/t630-live"
    user shell
    group shell log readproc
    seclabel u:r:shell:s0
    disabled
    oneshot

on post-fs-data
    mkdir /cache/t630-live 0700 root root
    write /cache/t630-live/version r4-watch-1""")
for name in slots:
    print(f"    write /cache/t630-live/{name} pending")
print("    start t630-live")
for name in slots:
    prop = "debug.t630.live." + name
    print(f"\non property:{prop}.b=*\n    write /cache/t630-live/{name} ${{{prop}.a}}${{{prop}.b}}")
