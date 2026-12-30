# SPDX-License-Identifier: Apache-2.0
import io
from unittest.mock import patch
import unittest
from zipfile import ZipFile

from tools import check_target


class TargetTest(unittest.TestCase):
    @patch.object(check_target.subprocess, 'check_output',
                  side_effect=['com.android.hotwordenrollment.okgoogle',
                               'com.android.hotwordenrollment.xgoogle'])
    def test_expected_layout(self, aapt):
        with ZipFile(io.BytesIO(), 'w') as archive:
            for variant in ('OKGoogle', 'XGoogle'):
                name = f'HotwordEnrollment{variant}Ex4TL3210'
                archive.writestr(f'PRODUCT/priv-app/{name}/{name}.apk', b'fixture')
            for partition in ('system', 'product', 'vendor', 'odm'):
                archive.writestr(f'IMAGES/{partition}.map', 'map')
            for name in ('IMAGES/recovery.img', 'VENDOR/etc/recovery.img'):
                archive.writestr(name, b'recovery')
            archive.writestr('SYSTEM/build.prop', 'ro.build.version.incremental=123\n'
                             'ro.build.fingerprint=samsung/lineage_gtact4prowifi/gtact4prowifi:17/CP2A/123:userdebug/test-keys\n')
            for root, filename in [('VENDOR', 'modules.load'), ('RECOVERY/RAMDISK', 'modules.load.recovery')]:
                modules = (check_target.DEVICE / filename).read_text().splitlines()
                archive.writestr(f'{root}/lib/modules/modules.load',
                                 '\n'.join(name[:-3] for name in modules))
                for name in modules:
                    archive.writestr(f'{root}/lib/modules/{name}', b'module')
            self.assertEqual(list(check_target.check(archive, 'aapt2', '123')), [])
            archive.writestr('VENDOR/lib/modules/stale.ko', b'old')
            self.assertIn('stale.ko', next(check_target.check_modules(
                archive, 'VENDOR/lib/modules/', 'modules.load')))
