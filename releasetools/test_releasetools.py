# SPDX-License-Identifier: Apache-2.0

import io
import re
import subprocess
import unittest
import zipfile
from types import SimpleNamespace

import edify_generator
import releasetools


class OtaTest(unittest.TestCase):
    def setUp(self):
        self.target = zipfile.ZipFile(io.BytesIO(), "w")
        self.addCleanup(self.target.close)
        self.info = SimpleNamespace(script=edify_generator.EdifyGenerator(3, {}))

    def test_minimum_revision(self):
        self.target.writestr("OTA/android-info-extra.txt", "require version-bootloader-min=B\n")
        for hook, attr in [(releasetools.FullOTA_Assertions, "input_zip"),
                           (releasetools.IncrementalOTA_Assertions, "target_zip")]:
            with self.subTest(hook=hook.__name__):
                setattr(self.info, attr, self.target)
                hook(self.info)
                delattr(self.info, attr)
                command = self.info.script.script[-1]
                pattern = re.search(r'":", "([^"]+)"\) == "0"', command)[1]
                for version, expected in [
                    ("T630XXSBDZH5", True), ("T630XXUCDZH5", True),
                    ("T630XXSADZH5", False), ("T630XXS8DYG1", False),
                    ("T630XXS9DYH3", False), ("T636BXXSBDZH5", False),
                    ("T630XXSBDZH", False), ("T630XXSBDZH5x", False), ("", False),
                ]:
                    with self.subTest(version=version):
                        result = subprocess.run(["expr", version, ":", pattern], capture_output=True)
                        self.assertEqual(result.returncode, 0 if expected else 1)

    def test_invalid_minimum(self):
        self.target.writestr("OTA/android-info-extra.txt", "require version-bootloader-min=BB\n")
        self.info.target_zip = self.target
        with self.assertRaises(ValueError):
            releasetools.IncrementalOTA_Assertions(self.info)

    def test_boot_write_is_checked(self):
        device = "/dev/block/bootdevice/by-name/boot"
        self.info.script.fstab = {"/boot": SimpleNamespace(
            fs_type="emmc", device=device, slotselect=False)}
        for mapfile, extra in [(None, ""), ("boot.map", ', "boot.map"')]:
            with self.subTest(mapfile=mapfile):
                self.info.script.WriteRawImage("/boot", "boot.img", mapfile)
                self.assertEqual(self.info.script.script[-1],
                                 f'assert(package_extract_file("boot.img", "{device}"{extra}));')

    def test_images_are_taken_from_target(self):
        for part in ("dtbo", "vendor_boot"):
            self.target.writestr(f"IMAGES/{part}.img", part.encode())
        for hook, attr in [(releasetools.FullOTA_InstallEnd, "input_zip"),
                           (releasetools.IncrementalOTA_InstallEnd, "target_zip")]:
            with self.subTest(hook=hook.__name__), zipfile.ZipFile(io.BytesIO(), "w") as output:
                setattr(self.info, attr, self.target)
                self.info.output_zip = output
                hook(self.info)
                delattr(self.info, attr)
                for part in ("dtbo", "vendor_boot"):
                    self.assertEqual(output.read(f"{part}.img"), part.encode())
                    self.assertIn(f'assert(package_extract_file("{part}.img", '
                                  f'"/dev/block/by-name/{part}"));', self.info.script.script)


if __name__ == "__main__":
    unittest.main()
