#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

if (( $# != 2 )); then
    echo "Usage: $0 ANDROID_TOP STOCK_AP.tar.md5" >&2
    exit 2
fi

top=$(realpath "$1")
ap=$(realpath "$2")
unpack="$top/system/tools/mkbootimg/unpack_bootimg.py"
target="$top/kernel/samsung/gtact4prowifi/firmware"

if [[ ! -f "$unpack" ]]; then
    echo "Cannot find the Android boot image unpacker in $top" >&2
    exit 1
fi
if [[ -e "$target" || -L "$target" ]]; then
    echo "Kernel inputs already exist at $target" >&2
    exit 1
fi

mkdir -p "$(dirname "$target")"
stage=$(mktemp -d "$(dirname "$target")/.firmware.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
mkdir "$stage/unpacked"

# Stock vendor_boot carries two concatenated device trees, including RTIC data.
tar -xOf "$ap" vendor_boot.img.lz4 | lz4 -dc > "$stage/vendor_boot.img"
python3 "$unpack" --boot_img "$stage/vendor_boot.img" --out "$stage/unpacked" > /dev/null
# Accept T630XXSBDZH5 or T630XXSBDZK4. Their main trees are identical; the
# second tree differs only in its RTIC build stamp.
case $(sha256sum "$stage/unpacked/dtb" | cut -d' ' -f1) in
    aa612a88f34e4f42fbc1f5bbf4623db6f2d56fc75355b445d9b6b5a3181dab3f) build=T630XXSBDZH5 ;;
    d26cc1bf89cf2e3863ed64dd16e3d5bab5bca18e7a18977963bdad497a492ac5) build=T630XXSBDZK4 ;;
    *) echo "Unknown stock device tree: use the T630XXSBDZH5 or T630XXSBDZK4 AP archive" >&2; exit 1 ;;
esac
mv "$stage/unpacked/dtb" "$stage/base.dtb"
rm -r -- "$stage/unpacked" "$stage/vendor_boot.img"
mv -T -- "$stage" "$target"
trap - EXIT
echo "Prepared the $build device tree in $target"
