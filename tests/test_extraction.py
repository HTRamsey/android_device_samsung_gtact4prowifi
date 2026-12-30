# SPDX-License-Identifier: Apache-2.0
"""Exercise the device extractor with real extract-utils and a tiny stock dump."""
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


DEVICE = Path(__file__).resolve().parents[1]
TOP = Path(os.environ.get('ANDROID_BUILD_TOP', DEVICE.parents[2]))


class ExtractionTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.device = self.root / 'device/samsung/gtact4prowifi'
        self.vendor = self.root / 'vendor/samsung/gtact4prowifi'
        self.dump = self.root / 'stock'
        self.device.mkdir(parents=True)
        shutil.copy(DEVICE / 'extract-files.py', self.device)
        shutil.copytree(TOP / 'tools/extract-utils/extract_utils',
                        self.root / 'tools/extract-utils/extract_utils')
        self.nfc = self.dump / 'system/etc/libnfc-nci.conf'
        self.nfc.parent.mkdir(parents=True)
        self.nfc.write_bytes(b'config\n')
        pin = hashlib.sha1(self.nfc.read_bytes()).hexdigest()
        self.list = self.device / 'proprietary-files.txt'
        self.list.write_text(f'# NFC\nsystem/etc/libnfc-nci.conf:odm/etc/libnfc-nci.conf|{pin}\n')

    def extract(self, *args, success=True):
        result = subprocess.run(
            [sys.executable, '-B', self.device / 'extract-files.py', *args, self.dump],
            cwd=self.root, env=dict(os.environ, PYTHONPATH='tools/extract-utils'),
            capture_output=True, text=True)
        self.assertEqual(result.returncode == 0, success, result.stdout + result.stderr)

    def valid(self):
        return subprocess.run(['sha256sum', '-c', self.vendor / 'inputs.sha256'],
                              cwd=self.root, capture_output=True).returncode == 0

    def test_clean_regenerate_and_stale_list(self):
        self.extract()
        self.assertTrue(self.valid())
        self.extract('--regenerate_makefiles')
        self.assertTrue(self.valid())
        self.list.write_text(self.list.read_text() + 'vendor/etc/new.conf\n')
        self.assertFalse(self.valid())
        self.extract(success=False)
        self.assertFalse(self.valid())

    def test_missing_pin_cannot_reuse_old_copy(self):
        self.extract()
        self.nfc.unlink()
        self.extract(success=False)
        self.assertTrue(self.valid())
        blob = self.vendor / 'proprietary/odm/etc/libnfc-nci.conf'
        self.assertEqual(blob.read_bytes(), b'config\n')
        blob.unlink()
        self.assertFalse(self.valid())

    def test_wrong_pin_is_fatal(self):
        self.nfc.write_bytes(b'wrong\n')
        self.extract(success=False)
        self.assertFalse(self.vendor.exists())
