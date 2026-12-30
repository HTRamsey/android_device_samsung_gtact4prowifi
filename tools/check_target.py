#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check SM-T630 target-files before producing a non-A/B OTA."""
import argparse
from collections import defaultdict
import hashlib
from pathlib import Path
import subprocess
import tempfile
from xml.etree import ElementTree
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


def check_tablet(archive):
    vendor = archive.read('VENDOR/build.prop').decode().splitlines()
    odm = archive.read('ODM/etc/build.prop').decode().splitlines()
    for prop in ('ro.product.vendor.device=gtact4prowifi', 'ro.product.vendor.model=SM-T630',
                 'ro.carrier=wifi-only'):
        if prop not in vendor:
            yield f'Missing vendor property {prop}'
    for prop in ('ro.radio.noril=yes', 'persist.vendor.radio.atfwd.start=false'):
        if prop not in odm:
            yield f'Missing ODM property {prop}'
    for line in vendor:
        if line.startswith(('ro.radio.noril=', 'persist.vendor.radio.atfwd.start=',
                            'persist.vendor.radio.enableadvancedscan=', 'ro.telephony.default_cdma_sub=',
                            'ro.telephony.default_network=')):
            yield f'Unexpected phone default in vendor: {line}'

    init = archive.read('VENDOR/etc/init/hw/init.target.rc').decode().splitlines()
    if 'import /vendor/etc/init/hw/init.${ro.product.vendor.device}.rc' not in init:
        yield 'Missing device init import'
    early = loader = False
    for line in init:
        words = line.partition('#')[0].split()
        if not words:
            continue
        if words[0] in ('on', 'service', 'import'):
            early = words == ['on', 'early-init']
        if early and words[0] == 'exec' and words[-1] == '/vendor/bin/vendor_modprobe.sh':
            loader = True
    if not loader:
        yield 'Missing early module loader'
    if any('modprobe' in line and 'qca_cld3_wlan' in line.partition('#')[0] for line in init):
        yield 'Late WLAN probe still present'
    for path in ('VENDOR/etc/init/hw/init.gtact4prowifi.rc', 'VENDOR/bin/vendor_modprobe.sh',
                 'VENDOR/etc/permissions/android.hardware.fingerprint.xml',
                 'VENDOR/etc/permissions/android.hardware.nfc.xml',
                 'VENDOR/etc/permissions/android.hardware.nfc.hce.xml', 'ODM/etc/libnfc-nci.conf'):
        if path not in archive.namelist():
            yield f'Missing {path}'

    blocked = set()
    for name in ('gtact4prowifi.xml', 'vendor.samsung.hardware.telephony.remove_gsm_cdma.xml'):
        path = 'VENDOR/etc/permissions/' + name
        if path in archive.namelist():
            xml = ElementTree.fromstring(archive.read(path))
            blocked.update(node.get('name') for node in xml.findall('unavailable-feature'))
    for feature in ('android.hardware.telephony', 'android.hardware.nfc.uicc'):
        if feature not in blocked:
            yield f'Missing Wi-Fi-only exclusion for {feature}'
    for feature in ('android.hardware.fingerprint', 'android.hardware.nfc', 'android.hardware.nfc.hce'):
        if feature in blocked:
            yield f'Unexpected exclusion for {feature}'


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
    yield from check_tablet(archive)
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
