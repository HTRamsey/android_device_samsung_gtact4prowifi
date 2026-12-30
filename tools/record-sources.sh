#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Record a clean SM-T630 release checkout without invoking the build system.
set -euo pipefail

if [[ $# != 1 || ! -d .repo || ! -f device/samsung/gtact4prowifi/device.mk ]]; then
    echo "Run from the Android root: $0 NEW_RELEASE_DIRECTORY" >&2
    exit 2
fi

WITH_GMS_VALUE=${WITH_GMS:-true}
device=device/samsung/gtact4prowifi
kernel=kernel/samsung/gtact4prowifi
clang=prebuilts/clang/host/linux-x86/clang-r383902b1
vendor=vendor/samsung/gtact4prowifi
out=$(realpath -m "$1")
mkdir "$out"
trap 'echo "Incomplete source record in $out" >&2' ERR

# Reject unrecorded edits. The separately installed kernel compiler is
# inventoried below, along with the inputs outside repo's manifest.
# REPO_PATH is provided by repo in the child shell.
# shellcheck disable=SC2016
repo forall -j8 -e -c '
    if [ "$REPO_PATH" = prebuilts/clang/host/linux-x86 ]; then
        git status --porcelain -- . ":!clang-r383902b1"
    else
        git status --porcelain
    fi
' > "$out/changes.txt"
for p in .repo/manifests "$device" "$kernel/lineage" device/samsung/sm7325-common vendor/samsung/sm7325-common; do
    git -C "$p" status --porcelain >> "$out/changes.txt"
    revision=$(git -C "$p" rev-parse HEAD)
    printf '%s  %s\n' "$revision" "$p" >> "$out/standalone-revisions.txt"
done
if [[ -s "$out/changes.txt" ]]; then
    echo "Commit or set aside local edits first. See $out/changes.txt" >&2
    exit 1
fi
repo manifest -r -o "$out/source-manifest.xml"

# A pinned manifest may name local commits that upstream cannot supply.
# Record each base and verify the series from the device tree in order.
for p in build/make hardware/samsung device/samsung/sm7325-common packages/modules/Connectivity bootable/recovery system/vold; do
    upstream=m/lineage-24.0
    # The shared device tree is a standalone shallow Git checkout.
    if [[ $p == device/samsung/sm7325-common ]]; then
        upstream=origin/lineage-24.0
    fi
    base=$(git -C "$p" rev-parse "$upstream")
    printf '%s  %s\n' "$base" "$p" >> "$out/patch-bases.txt"
    git -C "$p" merge-base --is-ancestor "$base" HEAD
    expected=$(
        if [[ -d "$device/patches/$p" ]]; then
            for patch in "$device/patches/$p"/*.patch; do
                git patch-id --stable < "$patch" | cut -d' ' -f1
            done
        fi
    )
    actual=$(git -C "$p" log --format=%H --reverse -p "$base..HEAD" | git patch-id --stable | cut -d' ' -f1)
    if [[ $actual != "$expected" ]]; then
        echo "Patch series differs from the device tree in $p" >&2
        exit 1
    fi
done
sha256sum -c "$vendor/inputs.sha256" >/dev/null
cp "$vendor/inputs.sha256" "$out/vendor.sha256"
sha256sum "$kernel/firmware/base.dtb" > "$out/kernel-inputs.sha256"
find "$clang" -type f -print0 | sort -z | xargs -0 -r sha256sum >> "$out/kernel-inputs.sha256"

# Write this last. A failed capture must never leave a usable build.env.
case "$WITH_GMS_VALUE" in
    true|false) ;;
    *) echo 'WITH_GMS must be true or false' >&2; exit 2 ;;
esac
cat > "$out/build.env" <<EOF
export BUILD_NUMBER=$(date -u +%s)
export LINEAGE_BUILD=gtact4prowifi TARGET_PRODUCT=lineage_gtact4prowifi
export TARGET_RELEASE=cp2a TARGET_BUILD_VARIANT=userdebug WITH_GMS=$WITH_GMS_VALUE
unset COPY_IMAGES_FOR_TARGET_FILES_ZIP
EOF
echo "Saved checkout and build settings in $out"
