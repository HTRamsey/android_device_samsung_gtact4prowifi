# Galaxy Tab Active4 Pro Wi-Fi (SM-T630)

This LineageOS 24.0 device tree targets Samsung build `T630XXSBDZK4`. Its vendor files come from that firmware, and the tablet should run its bootloader and modem. It builds the SM-T630 port of LineageOS's SM7325 Linux 5.4 kernel.

## Prepare the kernel inputs

Place this tree at `device/samsung/gtact4prowifi` in a LineageOS checkout. From the checkout root, run the following command with the original Samsung `T630XXSBDZK4` AP archive. The `T630XXSBDZH5` archive also works. Its device tree differs only in a build stamp.

```sh
device/samsung/gtact4prowifi/prepare-kernel.sh "$PWD" /path/to/AP_T630XXSBDZK4.tar.md5
```

The script uses Bash, GNU tar and coreutils, lz4, Python 3, and the checkout's AOSP boot image unpacker. It extracts the two concatenated device trees from stock `vendor_boot`, verifies their checksum, and installs them as `kernel/samsung/gtact4prowifi/firmware/base.dtb`.

Then clone the [tablet kernel](https://github.com/HTRamsey/android_kernel_samsung_gtact4prowifi), a fork of LineageOS's SM7325 kernel. Its `sm-t630-lineage` branch adds the SM-T630 drivers, device tree overlays and `lineage-gtact4prowifi_defconfig` to LineageOS's `lineage-24.0`. It keeps the stock DZH5 RPMh TX-done handling and starts with KFENCE sampling off, the two changes made to address the random restarts. The older Samsung-source kernel remains on the `sm-t630-r4-rpmh-irq` branch. Use fresh kernel intermediates when switching kernels.

```sh
git clone -b sm-t630-lineage https://github.com/HTRamsey/android_kernel_samsung_gtact4prowifi kernel/samsung/gtact4prowifi/lineage
```

The kernel build selects Android Clang 11.0.2 (`r383902b1`). If the checkout does not already contain that toolchain, extract the AOSP archive into `prebuilts/clang/host/linux-x86/clang-r383902b1/` with `bin/clang` directly under that directory. [AOSP compiler archive](https://android.googlesource.com/platform/prebuilts/clang/host/linux-x86/+archive/refs/heads/android11-qpr3-release/clang-r383902b1.tar.gz)

## Prepare the vendor files

Use the `lineage-24.0` branches of the [common device tree](https://github.com/LineageOS/android_device_samsung_sm7325-common/tree/lineage-24.0) at `device/samsung/sm7325-common` and the [common vendor tree](https://github.com/TheMuppets/proprietary_vendor_samsung_sm7325-common/tree/lineage-24.0) at `vendor/samsung/sm7325-common`. The common tree maintains its own firmware baseline.

Prepare a `T630XXSBDZK4` firmware dump with `product/`, `vendor/` and `system/etc/libnfc-nci.conf` from the AP archive. Extract the NFC file from the stock `system` partition in `super.img`. After unpacking the F2FS image, copy `system/etc/libnfc-nci.conf` into the same relative path under the dump. The extractor verifies SHA-1 `15a6ba15fb6ed94bea4de15a2cb5c0155d89853c` and installs it under `odm/etc/`. The common vendor NFC file has different settings.

Recovery also needs the Qualcomm IPA firmware from the matching BL archive. Extract `NON-HLOS.bin.lz4` from BL, decompress it to `NON-HLOS.bin`, and copy its six IPA files into the dump. Run the device extractor from the checkout root.

```sh
dump=/path/to/firmware-dump
mkdir -p "$dump/vendor/firmware_mnt/image"
mcopy -i /path/to/NON-HLOS.bin '::/image/yupik_ipa_fws.*' "$dump/vendor/firmware_mnt/image/"
PYTHONPATH=tools/extract-utils python3 device/samsung/gtact4prowifi/extract-files.py --only-target "$dump"
```

This generates `vendor/samsung/gtact4prowifi/gtact4prowifi-vendor.mk` and its Soong modules. The kernel builds the QCA6490 Wi-Fi driver and four RMNET modules from source. Recovery uses seven modules from the same kernel build and the STM touchscreen firmware from the stock vendor partition.

A normal run extracts into an empty directory and verifies every listed destination, pinned final digest and generated makefile before replacing the generated vendor tree. Keep that directory exclusively for generated files. An extraction failure returns nonzero and leaves the previous tree intact. The product checks `inputs.sha256` against the blob list, extractor, generated files and blobs. Rerun a full extraction after changes to either input or if verification fails. Use `--section`, `--no-cleanup` or `--regenerate_makefiles` only for development on an existing extraction.

## Google apps

Builds include Google apps from [MindTheGapps](https://github.com/MindTheGapps/vendor_gapps), pinned to the Android 17 commit the port was tested with. Add it to the local manifest before syncing.

```xml
<project name="MindTheGapps/vendor_gapps" path="vendor/gapps" remote="github" revision="68db0aa20f6f5304f1c0689f447a9f76842f9f5d" upstream="cinnamonbun" dest-branch="cinnamonbun" />
```

Build with `WITH_GMS=false` for an image without Google apps. Google's apps may not be redistributed, so do not publish builds that include them.

## Android source patches

Three projects carry active patches. `build/make` checks raw image writes and generates block maps. `hardware/samsung` handles camera startup failure and a closed radio socket. `packages/modules/Connectivity` reads per-app traffic counters without the 5.10 batch map API. Apply the series once from the checkout root on clean LineageOS 24.0 bases. Resolve any `git am` failure before proceeding.

```sh
(
    set -e
    for p in build/make hardware/samsung packages/modules/Connectivity; do
        git -C "$p" am "$PWD"/device/samsung/gtact4prowifi/patches/"$p"/*.patch
    done
)
```

The current kernel registers both `exfat` and `sdfat`. Leave `bootable/recovery` and `system/vold` at their upstream revisions for the next test. The fallback patches for the older kernel remain under `patches/legacy/`. Confirm Android card access, remount and recovery browsing on real hardware before retiring those patches.

## Record and build a release

Sync the repositories in `device/samsung/sm7325-common/lineage.dependencies` at their listed paths. Run the following from the Android checkout root with Python 3.11+, Bash, Git and repo. Choose a new release directory outside the source tree and a disk-backed temporary directory with space for unpacked images. Set `WITH_GMS=false` before recording for a build without Google apps.

```bash
set -e
device=device/samsung/gtact4prowifi
release="$PWD/../gtact4prowifi-builds/$(date -u +%Y%m%d-%H%M%S)"
mkdir -p "$(dirname "$release")"
"$device/tools/record-sources.sh" "$release"
source "$release/build.env"
export TMPDIR="$release/tmp"
mkdir "$TMPDIR"
build/soong/soong_ui.bash --make-mode target-files-package
product=out/target/product/gtact4prowifi
target="$release/lineage_gtact4prowifi-target_files.zip"
cp "$product/obj/PACKAGING/target_files_intermediates/lineage_gtact4prowifi-target_files.zip" "$target"
host=out/host/linux-x86/bin
"$host/validate_target_files" "$target"
python3 "$device/tools/check_target.py" "$target" "$BUILD_NUMBER"
```

The recorder checks for local edits and verifies the patch series against `m/lineage-24.0`. It saves the pinned manifest, standalone device, kernel and common revisions, upstream patch bases, vendor inventory, stock DTB and kernel compiler checksums. When restoring a checkout, use `patch-bases.txt` for the locally patched projects before applying the series. Preserve the standalone Git commits as well. Each capture sets a fresh numeric `BUILD_NUMBER` for the fingerprint. Make a fresh record for each release.

The device check verifies the build number, four block maps, matching recovery images, module lists and one stock Ex4TL3210 APK per hotword ID. If the previous build left tuner modules in the vendor staging directory, use clean kernel and module staging directories for the next build. Keep the existing output tree until needed. Leave `COPY_IMAGES_FOR_TARGET_FILES_ZIP` unset so vendor receives the recovery update.

## Package updates

Keep the exact target-files ZIP from every installation. Generate both OTAs from the same retained ZIP. A separate `otapackage` invocation can change the partition images. For the current test-key installation, use the following commands after the checks above. Set `installed` to an empty string when there is no matching source ZIP.

```bash
installed=/path/to/installed-target_files.zip
"$host/ota_from_target_files" "$target" "$release/full.zip"
if [[ -n "$installed" ]]; then
    "$host/ota_from_target_files" -i "$installed" "$target" "$release/incremental.zip"
fi
for zip in "$release/full.zip" "$release/incremental.zip"; do
    [[ -f "$zip" ]] || continue
    "$host/check_ota_package_signature" build/make/target/product/security/testkey.x509.pem "$zip"
done
(cd "$release" && sha256sum ./*.zip > SHA256SUMS)
```

Public AOSP test keys cannot establish who produced an update. Use only trusted local artifacts. Plan a separate [release signing migration](https://source.android.com/docs/core/ota/sign_builds) on disposable data. Back up the tablet, keep private signing material offline, inventory APK and APEX container and payload keys, and replace OTA trust in both Android and recovery. Preserve the current bootloader and vbmeta arrangement. Test the transition with a full signed OTA, allow for a wipe, verify both `otacerts.zip` files and app data, test recovery and a subsequent signed update, and confirm that the public test certificate is no longer trusted. Retain the signed target-files for future incrementals.

## Stage an update

Use a connected USB userdebug tablet and a verified local ZIP. The first invocation only checks the tablet and prints a plan. It reads `ota-required-cache` from the ZIP and reserves that amount plus 8 MiB in cache. A package that cannot fit alongside the reserve goes to `/data/ota_package` via `uncrypt`. Recovery still needs its cache reserve.

```bash
package="$release/full.zip"
python3 "$device/tools/stage_ota.py" "$package"
```

To proceed, run the following commands. Staging rejects a pending recovery command, checks the upload digest and permissions, verifies mapping success when needed and rechecks cache before publishing the recovery command. The helper never reboots the tablet.

```bash
adb -d root &&
adb -d wait-for-device &&
python3 "$device/tools/stage_ota.py" --stage "$package" &&
adb -d reboot recovery
```

Recovery verifies the signature and checks the source partitions for an incremental. Inspect `/cache/recovery/last_log` after boot. Use the recovery menu for microSD installs. **Avoid `adb reboot sideload` and `sideload-auto-reboot`.** USB sideload is unverified and can strand the tablet.

## Verification

For host tests without a build, run from the Android root.

```bash
(cd device/samsung/gtact4prowifi && python3 -B -m unittest discover -s tests -v)
(cd device/samsung/gtact4prowifi/releasetools && PYTHONPATH=../../../../build/make/tools/releasetools python3 -B -m unittest -v)
```

After the next installation, test cold-boot audio, recording, Bluetooth, cameras, NFC, Wi-Fi, fingerprint and both hotword enrollment paths. Confirm `pm path` selects Ex4TL3210 for `com.android.hotwordenrollment.okgoogle` and `com.android.hotwordenrollment.xgoogle`. Check SD access in Android and recovery.

Capture an unplugged sleep baseline by saving this snapshot before disconnecting and immediately after reconnecting, using different output names.

```bash
adb -d shell 'cat /proc/sys/kernel/random/boot_id /proc/uptime
    cat /sys/kernel/wakeup_reasons/last_suspend_time
    dumpsys suspend_control_internal --all
    dumpsys battery
    getprop persist.sys.boot.reason.history
    dmesg | grep -E "still waiting for|suspend overhead"' > sleep-before.txt
```

Compare only snapshots from the same boot. Check cumulative suspend time against elapsed time and compare battery, suspend failures, wake locks and `[timerfd]` wakeups. Exercise immediate wake, aborted and ordinary suspend. Both fields in `last_suspend_time` should remain nonnegative, including zero sleep on a failed entry. The kernel debug message reports both raw deltas when debug logging is enabled. Check for RPMh warnings and pstore evidence of restarts. Keep `s2idle` during this baseline.

## Recovery boot diagnostics

From `recovery/boot-diagnostics`, run `GO111MODULE=off go test ./...` on Linux. To build a diagnostic ZIP, supply a full SM-T630 block OTA containing `boot.img` and the `otacerts.zip` from the target recovery. Pass the OTA key prefix explicitly. The packager checks that its certificate is trusted by the supplied recovery and verifies the whole-file signature. The display diagnostic uses the following invocation.

```sh
python3 build.py --display --signing-key /path/to/ota-key /path/to/lineage /path/to/full-installer.zip \
    /path/to/recovery/otacerts.zip /path/to/output
```

Recovery saves each run to a new `SM-T630-boot-NNN/report.txt` on the microSD card. Pass report paths to `python3 compare-reports.py` in chronological order to identify repeated log excerpts. Startup and live-watchdog fields require the corresponding Android recorder to have run during the previous boot.
