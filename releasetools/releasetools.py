# SPDX-License-Identifier: Apache-2.0

import re

import common


def assert_bootloader(info, target_zip):
    metadata = target_zip.read("OTA/android-info-extra.txt").decode("ascii")
    requirements = [line for line in metadata.splitlines() if "version-bootloader-min" in line]
    if len(requirements) != 1:
        raise ValueError("Expected one version-bootloader-min in OTA/android-info-extra.txt")
    match = re.fullmatch(r"require\s+version-bootloader-min\s*=\s*([0-9A-Z])", requirements[0])
    if not match:
        raise ValueError(f"Invalid bootloader requirement: {requirements[0]}")
    minimum = match[1]
    revisions = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
    allowed = revisions[revisions.index(minimum):]
    # T630XXSBDZH5 = T630 + XXS + revision B + build suffix DZH5.
    pattern = f"^T630[A-Z][A-Z][A-Z][{allowed}]" + "[A-Z0-9]" * 4 + "$"
    info.script.AppendExtra(
        f'assert(run_program("/system/bin/expr", getprop("ro.bootloader"), '
        f'":", "{pattern}") == "0" || '
        f'abort("This update requires SM-T630 bootloader revision {minimum} or newer."));'
    )


def install_images(info, target_zip):
    for partition in ("dtbo", "vendor_boot"):
        filename = f"{partition}.img"
        common.ZipWriteStr(info.output_zip, filename, target_zip.read(f"IMAGES/{filename}"))
        info.script.Print(f"Writing {partition}...")
        info.script.AppendExtra(
            f'assert(package_extract_file("{filename}", "/dev/block/by-name/{partition}"));'
        )


def FullOTA_Assertions(info):
    assert_bootloader(info, info.input_zip)


def IncrementalOTA_Assertions(info):
    assert_bootloader(info, info.target_zip)


def FullOTA_InstallEnd(info):
    install_images(info, info.input_zip)


def IncrementalOTA_InstallEnd(info):
    install_images(info, info.target_zip)
