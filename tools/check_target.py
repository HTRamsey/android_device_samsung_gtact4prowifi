#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check SM-T630 target-files before producing a non-A/B OTA."""
import argparse
from collections import defaultdict
import hashlib
from pathlib import Path
import subprocess
import tempfile
from zipfile import ZipFile

DEVICE = Path(__file__).resolve().parents[1]


def check_hotword(archive, aapt):
    packages = defaultdict(list)
    with tempfile.TemporaryDirectory() as tmp:
        apk = Path(tmp) / 'app.apk'
        for path in archive.namelist():
            if not path.endswith('.apk'):
                continue
            apk.write_bytes(archive.read(path))
            package = subprocess.check_output([aapt, 'dump', 'packagename', apk], text=True).strip()
            packages[package].append(path)
    for variant in ('OKGoogle', 'XGoogle'):
        package = 'com.android.hotwordenrollment.' + variant.lower()
        module = 'HotwordEnrollment' + variant + 'Ex4TL3210'
        if packages[package] != [f'PRODUCT/priv-app/{module}/{module}.apk']:
            yield f'Expected only {module} for {package}, found {packages[package]}'


def check_modules(archive, root, load_file):
    expected = (DEVICE / load_file).read_text().split()
    actual = archive.read(root + 'modules.load').decode().split()
    if actual != [name.removesuffix('.ko') for name in expected]:
        yield f'{root}modules.load differs from {load_file}'
    packaged = {name[len(root):] for name in archive.namelist()
                if name.startswith(root) and name.endswith('.ko')}
    if packaged != set(expected):
        yield f'{root} missing {sorted(set(expected) - packaged)}, extra {sorted(packaged - set(expected))}'


def check(archive, aapt, build_number):
    for partition in ('system', 'product', 'vendor', 'odm'):
        name = f'IMAGES/{partition}.map'
        if name not in archive.namelist() or not archive.getinfo(name).file_size:
            yield f'Missing or empty {name}'
    with archive.open('VENDOR/etc/recovery.img') as vendor, archive.open('IMAGES/recovery.img') as image:
        if hashlib.file_digest(vendor, 'sha256').digest() != hashlib.file_digest(image, 'sha256').digest():
            yield 'Vendor recovery differs from IMAGES/recovery.img'
    properties = archive.read('SYSTEM/build.prop').decode().splitlines()
    if f'ro.build.version.incremental={build_number}' not in properties or not any(
            line.startswith('ro.build.fingerprint=') and f'/{build_number}:' in line for line in properties):
        yield f'System fingerprint or incremental differs from BUILD_NUMBER {build_number}'
    yield from check_modules(archive, 'VENDOR/lib/modules/', 'modules.load')
    yield from check_modules(archive, 'RECOVERY/RAMDISK/lib/modules/', 'modules.load.recovery')
    yield from check_hotword(archive, aapt)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('target_files', type=Path)
    parser.add_argument('build_number')
    parser.add_argument('--aapt', type=Path, default=Path('out/host/linux-x86/bin/aapt2'))
    args = parser.parse_args()
    with ZipFile(args.target_files) as archive:
        errors = list(check(archive, args.aapt, args.build_number))
    if errors:
        raise SystemExit('\n'.join(errors))
    print('SM-T630 target-files checks passed.')
