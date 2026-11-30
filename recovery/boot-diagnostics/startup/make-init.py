#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Emit Android init actions with fixed property names and fixed cache paths."""
print("""service t630-screen /system/bin/sh /system/etc/t630-screen.sh
    user shell
    group shell log readproc
    seclabel u:r:shell:s0
    disabled
    oneshot

on post-fs-data
    mkdir /cache/t630-screen 0700 root root
    write /cache/t630-screen/version r4-ui-1""")
for i in range(7):
    for kind in ("services", "focus", "app", "power"):
        print(f"    write /cache/t630-screen/{kind}{i} pending")
print("    start t630-screen")
for i in range(7):
    for kind in ("services", "focus", "app", "power"):
        prop = f"debug.t630.{kind}.{i}"
        print(f"\non property:{prop}=*\n    write /cache/t630-screen/{kind}{i} ${{{prop}}}")
