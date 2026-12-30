# SPDX-License-Identifier: Apache-2.0
import contextlib
import hashlib
import io
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

from tools import stage_ota as ota


MIB = 1024 ** 2


class OtaTest(unittest.TestCase):
    def test_cache_threshold(self):
        self.assertEqual(ota.destination(90*MIB, 96*MIB, 163*MIB, 500*MIB), ota.DATA)
        self.assertEqual(ota.destination(59*MIB, 96*MIB, 163*MIB, 0), ota.CACHE)
        with self.assertRaises(ValueError):
            ota.destination(1, 96*MIB, 103*MIB, 500*MIB)
        with self.assertRaises(ValueError):
            ota.destination(90*MIB, 96*MIB, 163*MIB, 97*MIB)

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.package = Path(tmp.name) / 'update.zip'
        self.write_ota()
        self.patcher = patch.object(ota, 'adb', side_effect=self.fake_adb)
        self.adb = self.patcher.start()
        self.addCleanup(self.patcher.stop)
        self.failure = None
        self.cache = 150*MIB
        self.after = 150*MIB
        self.pushed = False

    def write_ota(self, cache=str(96*MIB), source='123'):
        with ZipFile(self.package, 'w') as z:
            z.writestr('META-INF/com/android/metadata', 'pre-device=gtact4prowifi\nota-type=BLOCK\n'
                       f'pre-build-incremental={source}\nota-required-cache={cache}\n')
            z.writestr('payload', bytes(1024))

    def fake_adb(self, action, command, *args):
        if self.failure and self.failure in (action + ' ' + command):
            raise subprocess.CalledProcessError(1, command)
        if action == 'push':
            self.pushed = True
        if command.startswith('stat '):
            free = (self.after if self.pushed else self.cache) if command.endswith('/cache') else 500*MIB
            return f'{free // 4096} 4096'
        if command.startswith('sha256sum'):
            return hashlib.sha256(self.package.read_bytes()).hexdigest() + '  file'
        return {'id -u': '0', 'getprop ro.product.device': ota.DEVICE,
                'getprop ro.build.version.incremental': '123'}.get(command, '')

    def run_stage(self, stage=True):
        with contextlib.redirect_stdout(io.StringIO()):
            ota.stage_ota(self.package, stage)

    def test_plan_is_read_only(self):
        self.run_stage(False)
        self.assertTrue(all(action == 'shell' and command.startswith(('stat ', 'getprop '))
                            for (action, command), _ in self.adb.call_args_list))

    def test_metadata_and_source_checks(self):
        for invalid in ('', '-1', '9.5'):
            self.write_ota(invalid)
            with self.assertRaises(ValueError):
                self.run_stage()
        self.write_ota(source='456')
        with self.assertRaises(ValueError):
            self.run_stage()
        self.assertFalse(self.pushed)

    def test_command_last_for_both_paths(self):
        self.run_stage()
        self.assertIn('--update_package=' + ota.CACHE, self.adb.call_args.args[1])
        self.pushed = False
        self.cache = 104*MIB
        self.run_stage()
        self.assertIn('--update_package=@' + ota.MAP, self.adb.call_args.args[1])

    def test_staging_failure_never_writes_command(self):
        self.cache = 104*MIB
        for step in ('test ! -e', 'push', 'chown', 'sha256sum', 'uncrypt', None):
            with self.subTest(step=step):
                self.failure = step
                self.pushed = False
                self.after = 103*MIB
                self.adb.reset_mock()
                with self.assertRaises((subprocess.CalledProcessError, ValueError)):
                    self.run_stage()
                self.assertNotIn('--update_package=', str(self.adb.call_args_list))
