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

## D8 and R8

The Android 17 r1 bytecode compiler warns about API 37. Use the [AOSP Android 17 r2 prebuilt](https://android.googlesource.com/platform/prebuilts/r8/+/7966fc3f199dd167c1a7acc9ea5fa62241e58b7a/) for D8 and R8 9.5.11-dev. The local manifest override pins just this project and leaves the platform API level at 37.

```sh
mkdir -p .repo/local_manifests
cp device/samsung/gtact4prowifi/manifests/gtact4prowifi-r8.xml .repo/local_manifests/
repo sync --no-manifest-update -c prebuilts/r8
```

When LineageOS adopts an API 37 capable compiler, retire the override and sync that project again. Verify the compiler with `out/host/linux-x86/bin/d8 --version` after building, and check the build log for unsupported API levels.

## Google apps

Builds include Google apps from [MindTheGapps](https://github.com/MindTheGapps/vendor_gapps), pinned to the Android 17 commit the port was tested with. Add it to the local manifest before syncing.

```xml
<project name="MindTheGapps/vendor_gapps" path="vendor/gapps" remote="github" revision="68db0aa20f6f5304f1c0689f447a9f76842f9f5d" upstream="cinnamonbun" dest-branch="cinnamonbun" />
```

Build with `WITH_GMS=false` for an image without Google apps. Google's apps may not be redistributed, so do not publish builds that include them.

## Android source patches

Three projects carry two patches each. `build/make` checks raw image writes and generates block maps. `hardware/samsung` handles camera startup failure and a closed radio socket. `device/samsung/sm7325-common` uses Sujant-h's [device identity fix](https://github.com/Sujant-h/android_device_samsung_sm7325-common/commit/b8b5533a31dac4442211f4dfeaa2225b0fefa9a4) and [optional WLAN filter](https://github.com/Sujant-h/android_device_samsung_sm7325-common/commit/88e831528419bb2ec7bf0faf5681fb53a94effa7). The SM-T630 keeps its generated device name so init imports the tablet script. The early module loader already loads Wi-Fi, so the tablet opts out of two redundant late probes.

Apply each series once from the checkout root on clean LineageOS 24.0 bases. Keep both common patches together. Resolve any `git am` failure before proceeding.

```sh
(
    set -e
    for p in build/make hardware/samsung device/samsung/sm7325-common; do
        git -C "$p" am "$PWD"/device/samsung/gtact4prowifi/patches/"$p"/*.patch
    done
)
```

Leave these three projects at their upstream revisions for the next hardware test. Keep their fallback patches under `patches/legacy/` until the tests pass.

- `packages/modules/Connectivity` uses BPF batch reads when it sees `ro.bpf.kver_override=5.10.239`. Keep the override. The LineageOS 5.4 kernel backports both batch lookup commands in `kernel/bpf/syscall.c` and implements them for hash maps in `kernel/bpf/hashtab.c`. The older Samsung kernel lacks those commands. If per-app accounting fails, compare with the legacy patch before restoring it to the active series.
- `bootable/recovery` and `system/vold` can use the current kernel's `exfat` registration for `sdfat`. Confirm Android card access, remount and recovery browsing.

### Wi-Fi model differences

The Lineage Wi-Fi tablet overlays already disable cellular data, voice and SMS. This tree drops the shared scan, CDMA subscription and dual-SIM network defaults from vendor, disables SIM hot swap and SIM Toolkit SMS, and excludes SIM-based NFC. Keep fingerprint, NFC and host card emulation. Vendor init and persisted settings can still supply radio properties at runtime.

Samsung's camera HAL contacts `rild`. Keep its socket, radio services, configuration and HAL declarations until both cameras and the vendor dependencies have been tested without them. Keep Android Telecom for internet calling. The tablet applies the [Cirrus label change](https://github.com/Sujant-h/android_device_samsung_sm7325-common/commit/e543f6adb371431d5dd379d6a7ea67409f44193e) locally. The stock calibration library uses only `cirrus_cal`, so power and telemetry nodes retain their default labels.

### Compare upstream sources

From the Android checkout root, run the comparison before syncing. The default checks nine public `lineage-24.0` branches, reports changed and overlapping paths and shows any change to the cp2a security patch level. It replays the active patches in temporary Git indexes. The checkout, branches and local index stay unchanged.

```sh
python3 device/samsung/gtact4prowifi/tools/check_upstream.py
```

Use `--offline` to test patch application against the local bases. A nonzero exit flags a failed comparison, a conflict or a patch that appears to be present already. Review overlapping paths even when patches apply. For a conflict the check stops that project's series and continues with the next project.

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

The recorder checks for local edits and verifies the patch series against `m/lineage-24.0` for repo projects and `origin/lineage-24.0` for the standalone common device tree. It saves the pinned manifest, standalone device, kernel and common revisions, upstream patch bases, vendor inventory, stock DTB and kernel compiler checksums. When restoring a checkout, use `patch-bases.txt` for the locally patched projects before applying the series. Preserve the standalone Git commits as well. Each capture sets a fresh numeric `BUILD_NUMBER` for the fingerprint. Make a fresh record for each release.

The device check verifies the build number, four block maps, matching recovery images, module lists, tablet identity, init scripts, radio defaults, NFC and fingerprint declarations and one stock Ex4TL3210 APK per hotword ID. If the previous build left tuner modules in the vendor staging directory, use clean kernel and module staging directories for the next build. Keep the existing output tree until needed. Leave `COPY_IMAGES_FOR_TARGET_FILES_ZIP` unset so vendor receives the recovery update.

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
python3 device/samsung/gtact4prowifi/tools/check_upstream.py --offline
```

After the next installation, cold boot and confirm `getprop ro.product.vendor.device` returns `gtact4prowifi`. Check Wi-Fi at startup and after a toggle, audio playback and recording, Cirrus SELinux denials, Bluetooth, both cameras, NFC, fingerprint and SD access in Android and recovery. Verify `pm list features` includes NFC host card emulation and excludes `android.hardware.nfc.uicc` and telephony hardware. Confirm `pm path` selects Ex4TL3210 for both hotword IDs, `com.android.hotwordenrollment.okgoogle` and `com.android.hotwordenrollment.xgoogle`.

Run `atest libnetworkstats_test` with the test build. On the tablet, record the following output before and after a known Wi-Fi transfer in one app. Repeat the poll at idle and after a reboot. The app UID's traffic should increase by roughly the transfer size, persist across reboot and avoid double counting on repeated polls. Check logcat for batch lookup failures.

```sh
adb -d shell dumpsys netstats --poll
adb -d shell dumpsys netstats --uid --full
```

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
