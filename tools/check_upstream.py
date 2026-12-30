#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Compare SM-T630 sources with upstream and replay patches in throwaway Git indexes."""
import argparse
from pathlib import Path
import subprocess
import sys
import tempfile


DEVICE = Path(__file__).resolve().parents[1]
KERNEL = 'kernel/samsung/gtact4prowifi/lineage'
BRANCH = 'lineage-24.0'
# Fixed public remotes. Never fetch from a developer's local device clone or
# compare the port against its own GitHub fork.
PROJECTS = {
    KERNEL: 'LineageOS/android_kernel_samsung_sm7325',
    'device/samsung/sm7325-common': 'LineageOS/android_device_samsung_sm7325-common',
    'vendor/samsung/sm7325-common': 'TheMuppets/proprietary_vendor_samsung_sm7325-common',
    'build/make': 'LineageOS/android_build',
    'hardware/samsung': 'LineageOS/android_hardware_samsung',
    'packages/modules/Connectivity': 'LineageOS/android_packages_modules_Connectivity',
    'bootable/recovery': 'LineageOS/android_bootable_recovery',
    'system/vold': 'LineageOS/android_system_vold',
    'vendor/lineage': 'LineageOS/android_vendor_lineage',
}
ASB = 'release/flag_values/cp2a/RELEASE_PLATFORM_SECURITY_PATCH.textproto'


def git(repo, *args):
    return subprocess.check_output(['git', '-C', repo, *args], text=True).strip()


def baseline(top, project):
    repo = top / project
    if project == KERNEL:
        # After a sync the generic kernel may be newer than any commit
        # known to the tablet fork. Prefer its upstream tracking branch.
        upstream = 'refs/remotes/lineage/' + BRANCH
        if git(repo, 'for-each-ref', '--format=%(refname)', upstream):
            return git(repo, 'merge-base', 'HEAD', upstream)
        # Fresh clones only have origin. The shared tree pulls the
        # generic kernel separately through lineage.dependencies.
        generic = git(top / 'kernel/samsung/sm7325', 'rev-parse', 'HEAD')
        if subprocess.run(['git', '-C', repo, 'cat-file', '-e', generic]).returncode:
            return git(repo, 'merge-base', 'HEAD', 'origin/' + BRANCH)
        return git(repo, 'merge-base', 'HEAD', generic)
    if project.startswith(('device/', 'vendor/samsung/')):
        return git(repo, 'merge-base', 'HEAD', 'origin/' + BRANCH)
    return git(repo, 'merge-base', 'HEAD', 'm/' + BRANCH)


def snapshot(repo, local, remote, base, offline):
    # Borrow existing objects for the base, writing all new objects, refs
    # and the patch index to an isolated repo. No sync or checkout required.
    git(repo, 'init', '-q', '--bare')
    tip = base
    if not offline:
        git(repo, 'remote', 'add', 'origin', f'https://github.com/{remote}.git')
        git(repo, 'fetch', '--quiet', '--no-tags', '--depth=1', '--filter=blob:none',
            'origin', 'refs/heads/' + BRANCH)
        tip = git(repo, 'rev-parse', 'FETCH_HEAD')
    # Add the local object store after negotiation. Its shallow boundary may
    # differ from the remote tip, so Git cannot walk its parents during fetch.
    objects = git(local, 'rev-parse', '--path-format=absolute', '--git-path', 'objects')
    (repo / 'objects/info/alternates').write_text(objects + '\n')
    return tip


def replay(repo, revision, patches):
    git(repo, 'read-tree', revision)
    for patch in patches:
        cmd = ['git', '-C', repo, 'apply', '--cached', '--whitespace=nowarn']
        if subprocess.run([*cmd, '--reverse', '--check', patch],
                          stderr=subprocess.DEVNULL).returncode == 0:
            yield patch.name, 'already present'
        elif subprocess.run([*cmd, patch], stderr=subprocess.DEVNULL).returncode == 0:
            yield patch.name, 'applies'
        else:
            yield patch.name, 'conflict'
            break  # Later patches may depend on this one.


def changed(repo, old, new):
    return set(git(repo, 'diff', '--no-renames', '--name-only', old, new).splitlines())


def inspect(top, project, remote, offline):
    local = top / project
    base = baseline(top, project)
    patches = sorted((DEVICE / 'patches' / project).glob('*.patch'))
    touched = changed(local, base, 'HEAD')
    # Watch the legacy patch paths too, but never reapply them.
    for patch in (DEVICE / 'patches/legacy' / project).glob('*.patch'):
        for line in git(local, 'apply', '--numstat', patch).splitlines():
            touched.add(line.split('\t', 2)[2])

    with tempfile.TemporaryDirectory() as tmp:
        repo = Path(tmp)
        tip = snapshot(repo, local, remote, base, offline)
        upstream = changed(repo, base, tip)
        print(f'{project}  {base[:12]} -> {tip[:12]}  changed files: {len(upstream)}')
        if tip != base:
            print(f'  https://github.com/{remote}/compare/{base}..{tip}')
            print(f"  {git(repo, 'log', '-1', '--format=%s', tip)}")
        for path in sorted(touched & upstream):
            print(f'  overlapping path  {path}')
        if ASB in upstream and project == 'vendor/lineage':
            print(git(repo, 'diff', base, tip, '--', ASB))
        clean = True
        if patches:
            for name, result in replay(repo, tip, patches):
                print(f'  {result}  {name}')
                clean &= result == 'applies'
        return clean


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--offline', action='store_true',
                        help='test against local base commits without contacting GitHub')
    args = parser.parse_args()
    top = Path.cwd()
    if not (top / '.repo').is_dir():
        parser.error('Run from the Android checkout root')
    clean = True
    for project, remote in PROJECTS.items():
        try:
            clean &= inspect(top, project, remote, args.offline)
        except (OSError, subprocess.CalledProcessError) as exc:
            print(f'{project} comparison failed: {exc}', file=sys.stderr)
            clean = False
    return 0 if clean else 1


if __name__ == '__main__':
    sys.exit(main())
