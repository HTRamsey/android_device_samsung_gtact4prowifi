#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Plan or stage a trusted SM-T630 block OTA over rooted USB ADB. Never reboot."""
import argparse
import hashlib
from pathlib import Path
import subprocess
from zipfile import BadZipFile, ZipFile


DEVICE = 'gtact4prowifi'
MARGIN = 8 * 1024 * 1024
CACHE = '/cache/recovery/update.zip'
DATA = '/data/ota_package/update.zip'
MAP = '/cache/recovery/block.map'
COMMAND = '/cache/recovery/command'


def read_metadata(package):
    name = 'META-INF/com/android/metadata'
    with ZipFile(package) as ota:
        if ota.namelist().count(name) != 1:
            raise ValueError('Expected one Android OTA metadata file')
        lines = ota.read(name).decode().splitlines()
    fields = dict(line.split('=', 1) for line in lines)
    if len(fields) != len(lines) or fields.get('ota-type') != 'BLOCK' or fields.get('pre-device') != DEVICE:
        raise ValueError('Expected an SM-T630 block OTA')
    if not fields.get('ota-required-cache', '').isdecimal():
        raise ValueError('Missing or invalid ota-required-cache in bytes')
    return fields


def destination(size, scratch, cache_free, data_free):
    if cache_free < scratch + MARGIN:
        raise ValueError('Insufficient cache for recovery scratch space')
    if cache_free >= size + scratch + MARGIN:
        return CACHE
    if data_free < size + MARGIN:
        raise ValueError('Insufficient space in /data for the package')
    return DATA


def adb(*args):
    return subprocess.run(['adb', '-d', *args], check=True, text=True,
                          stdout=subprocess.PIPE).stdout.strip()


def free_bytes(mount):
    blocks, size = map(int, adb('shell', f"stat -f -c '%a %S' {mount}").split())
    if blocks < 0 or size <= 0:
        raise ValueError(f'Invalid free space reported for {mount}')
    return blocks * size


def stage_ota(package, stage=False):
    fields = read_metadata(package)
    if adb('shell', 'getprop ro.product.device') != DEVICE:
        raise ValueError('Wrong connected device')
    for key, prop in [('pre-build', 'ro.build.fingerprint'),
                      ('pre-build-incremental', 'ro.build.version.incremental')]:
        if key in fields and fields[key] != adb('shell', f'getprop {prop}'):
            raise ValueError(f'Installed {prop} differs from the OTA source')
    size = package.stat().st_size
    scratch = int(fields['ota-required-cache'])
    cache, data = free_bytes('/cache'), free_bytes('/data')
    target = destination(size, scratch, cache, data)
    print(f'{size} bytes, scratch {scratch}, margin {MARGIN}, free cache {cache}, free data {data}')
    print(f'Destination: {target}')
    if not stage:
        print('Plan only. Use --stage to upload and prepare recovery.')
        return

    if adb('shell', 'id -u') != '0':
        raise ValueError('Staging requires rooted ADB')
    no_pending = f'test ! -e {COMMAND} && test ! -L {COMMAND}'
    adb('shell', no_pending)
    with package.open('rb') as source:
        digest = hashlib.file_digest(source, 'sha256').hexdigest()
    adb('push', str(package.resolve()), target)
    adb('shell', f'chown system:cache {target} && chmod 0660 {target}')
    if adb('shell', f'sha256sum {target}').partition(' ')[0] != digest:
        raise ValueError('Uploaded package checksum differs')
    if target == DATA:
        # uncrypt may change how the file reads, so verify the upload first.
        adb('shell', f'uncrypt {DATA} {MAP} && test -s {MAP}')
        target = '@' + MAP
    if free_bytes('/cache') < scratch + MARGIN:
        raise ValueError('Insufficient cache after staging')
    # Only fixed local paths enter the shell command. Publish it last.
    adb('shell', f'{no_pending} && echo --update_package={target} > {COMMAND}.tmp'
                 f' && mv {COMMAND}.tmp {COMMAND}')
    print('Recovery command ready. The tablet has not rebooted.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('package', type=Path)
    parser.add_argument('--stage', action='store_true', help='upload and write the recovery command')
    args = parser.parse_args()
    try:
        stage_ota(args.package, args.stage)
    except (OSError, BadZipFile, ValueError, subprocess.CalledProcessError) as exc:
        parser.exit(1, f'Stopped: {exc}\n')
