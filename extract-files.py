#!/usr/bin/env -S PYTHONPATH=../../../tools/extract-utils python3
#
# SPDX-FileCopyrightText: The LineageOS Project
# SPDX-License-Identifier: Apache-2.0
#

import hashlib
from pathlib import Path
import shutil
import tempfile

from extract_utils.args import parse_args
from extract_utils.fixups_blob import blob_fixup
from extract_utils.fixups_lib import (
    lib_fixups,
)
from extract_utils.main import (
    ExtractUtils,
    ExtractUtilsModule,
)

namespace_imports = [
    'vendor/samsung/sm7325-common',
    'vendor/qcom/opensource/display',
    'hardware/qcom-caf/sm8350',
]

module = ExtractUtilsModule(
    'gtact4prowifi',
    'samsung',
    blob_fixups={
        # Lineage starts the service through INfc. ISehNfc is registered by the
        # same process, but has no framework client or HIDL source in this build.
        'vendor/etc/init/nxp.android.hardware.nfc@1.2-service.rc': blob_fixup().regex_replace(
            r'(?m)^    interface vendor\.samsung\.hardware\.nfc@2\.0::ISehNfc default\n', ''
        ),
        # The stock NFC HAL imports the pre-template android::base::Trim ABI.
        'vendor/lib64/nfc_nci_nxpsn.so': blob_fixup().add_needed('libbase_shim.so'),
    },
    lib_fixups=lib_fixups,
    namespace_imports=namespace_imports,
)

GENERATED = ('Android.bp', 'Android.mk', 'BoardConfigVendor.mk', 'gtact4prowifi-vendor.mk')


def verify_extraction(stage):
    # ExtractUtils.run() can return normally after a failed copy. Only a
    # successful run writes the makefiles in this fresh staging directory.
    checksums = []

    def record(path, relative, pin=None):
        if not path.is_file() or not path.stat().st_size:
            raise SystemExit(f'Missing or empty extraction input or output: {relative}')
        data = path.read_bytes()
        if pin and hashlib.sha1(data).hexdigest() != pin:
            raise SystemExit(f'Wrong final SHA-1 for {relative}, expected {pin}')
        checksums.append(f'{hashlib.sha256(data).hexdigest()}  {relative}\n')

    for name in ('proprietary-files.txt', 'extract-files.py'):
        record(Path(module.device_path) / name, Path(module.device_rel_path) / name)
    for name in GENERATED:
        record(stage / name, Path(module.vendor_rel_path) / name)
    blobs = module.proprietary_files[0].file_list.all_files
    if not blobs:
        raise SystemExit('Empty proprietary file list')
    for blob in blobs:
        name = Path('proprietary') / blob.dst
        record(stage / name, Path(module.vendor_rel_path) / name, blob.fixup_hash or blob.hash)
    (stage / 'inputs.sha256').write_text(''.join(checksums))


def main():
    args = parse_args()
    vendor = Path(module.vendor_path)
    vendor.parent.mkdir(parents=True, exist_ok=True)
    previous = vendor.with_name(f'.{vendor.name}.previous')
    if previous.exists():
        raise SystemExit(f'Review interrupted extraction at {previous} first')
    if vendor.is_symlink() or (vendor.exists() and any(
        p.name not in (*GENERATED, 'proprietary', 'inputs.sha256') for p in vendor.iterdir()
    )):
        raise SystemExit(f'Refusing to replace a non-generated vendor directory: {vendor}')

    with tempfile.TemporaryDirectory(dir=vendor.parent, prefix=f'.{vendor.name}-') as tmp:
        stage = Path(tmp) / 'new'
        # Clean runs must never satisfy a pin from a previous extraction.
        if args.regenerate_makefiles or args.no_cleanup or args.section is not None:
            shutil.copytree(vendor / 'proprietary', stage / 'proprietary')
        # Keep vendor_rel_path unchanged for generated Android build rules.
        module.vendor_path = str(stage)
        ExtractUtils.device(module).run()
        verify_extraction(stage)

        if vendor.exists():
            vendor.rename(previous)
        try:
            stage.rename(vendor)
        except BaseException:
            if previous.exists():
                previous.rename(vendor)
            raise
        if previous.exists():
            shutil.rmtree(previous)


if __name__ == '__main__':
    main()
