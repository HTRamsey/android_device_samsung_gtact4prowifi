# SPDX-License-Identifier: Apache-2.0
import io
from unittest.mock import patch
import unittest
from zipfile import ZipFile

from tools import check_target


def tablet_files(archive, phone=False, trigger='early-init'):
    vendor = 'ro.product.vendor.device=gtact4prowifi\nro.product.vendor.model=SM-T630\nro.carrier=wifi-only\n'
    if phone:
        vendor += 'ro.telephony.default_network=26,26\n'
    archive.writestr('VENDOR/build.prop', vendor)
    archive.writestr('ODM/etc/build.prop', 'ro.radio.noril=yes\npersist.vendor.radio.atfwd.start=false\n')
    init = 'import /vendor/etc/init/hw/init.${ro.product.vendor.device}.rc\n'
    init += f'on {trigger}\n    exec u:r:vendor_modprobe:s0 -- /vendor/bin/vendor_modprobe.sh\n'
    if phone:
        init += 'on boot\n    exec_background -- /vendor/bin/modprobe qca_cld3_wlan\n'
    archive.writestr('VENDOR/etc/init/hw/init.target.rc', init)
    for path in ('VENDOR/etc/init/hw/init.gtact4prowifi.rc', 'VENDOR/bin/vendor_modprobe.sh',
                 'VENDOR/etc/permissions/android.hardware.fingerprint.xml',
                 'VENDOR/etc/permissions/android.hardware.nfc.xml',
                 'VENDOR/etc/permissions/android.hardware.nfc.hce.xml', 'ODM/etc/libnfc-nci.conf'):
        archive.writestr(path, 'fixture')
    archive.writestr('VENDOR/etc/permissions/vendor.samsung.hardware.telephony.remove_gsm_cdma.xml',
                     '<permissions><unavailable-feature name="android.hardware.telephony"/></permissions>')
    if not phone:
        archive.write(check_target.DEVICE / 'configs/permissions/gtact4prowifi.xml',
                      'VENDOR/etc/permissions/gtact4prowifi.xml')


class TargetTest(unittest.TestCase):
    def test_loader_must_run_in_early_init(self):
        with ZipFile(io.BytesIO(), 'w') as archive:
            tablet_files(archive, trigger='boot')
            self.assertEqual(list(check_target.check_tablet(archive)), ['Missing early module loader'])

    def test_leftover_phone_defaults(self):
        with ZipFile(io.BytesIO(), 'w') as archive:
            tablet_files(archive, phone=True)
            errors = list(check_target.check_tablet(archive))
            self.assertEqual(len(errors), 3)
            self.assertIn('default_network', errors[0])
            self.assertIn('WLAN', errors[1])
            self.assertIn('nfc.uicc', errors[2])

    @patch.object(check_target.subprocess, 'check_output',
                  side_effect=['com.android.hotwordenrollment.okgoogle',
                               'com.android.hotwordenrollment.xgoogle'])
    def test_expected_layout(self, aapt):
        with ZipFile(io.BytesIO(), 'w') as archive:
            tablet_files(archive)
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
