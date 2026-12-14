# Galaxy Tab Active4 Pro Wi-Fi (SM-T630)

This LineageOS 24.0 device tree uses vendor files from Samsung build `T630XXSBDZK4` and the stock device tree from `T630XXSBDZH5`. The two builds' main device trees are identical; they differ only in a build stamp. It builds the SM-T630 port of LineageOS's SM7325 Linux 5.4 kernel.

## Prepare the kernel inputs

Place this tree at `device/samsung/gtact4prowifi` in a LineageOS checkout. From the checkout root, run the following command with the original Samsung `T630XXSBDZH5` AP archive.

```sh
device/samsung/gtact4prowifi/prepare-kernel.sh "$PWD" /path/to/AP_T630XXSBDZH5.tar.md5
```

The script uses Bash, GNU tar and coreutils, lz4, Python 3, and the checkout's AOSP boot image unpacker. It extracts the two concatenated device trees from stock `vendor_boot`, verifies their checksum, and installs them as `kernel/samsung/gtact4prowifi/firmware/base.dtb`.

Then clone the [tablet kernel](https://github.com/HTRamsey/android_kernel_samsung_gtact4prowifi), a fork of LineageOS's SM7325 kernel. Its `sm-t630-lineage` branch adds the SM-T630 drivers, device tree overlays and `lineage-gtact4prowifi_defconfig` to LineageOS's `lineage-24.0`. It keeps the stock DZH5 RPMh TX-done handling and starts with KFENCE sampling off, the two changes made to address the random restarts. The older Samsung-source kernel remains on the `sm-t630-r4-rpmh-irq` branch. Use fresh kernel intermediates when switching kernels.

```sh
git clone -b sm-t630-lineage https://github.com/HTRamsey/android_kernel_samsung_gtact4prowifi kernel/samsung/gtact4prowifi/lineage
```

The kernel build selects Android Clang 11.0.2 (`r383902b1`). If the checkout does not already contain that toolchain, extract the AOSP archive into `prebuilts/clang/host/linux-x86/clang-r383902b1/` with `bin/clang` directly under that directory. [AOSP compiler archive](https://android.googlesource.com/platform/prebuilts/clang/host/linux-x86/+archive/refs/heads/android11-qpr3-release/clang-r383902b1.tar.gz)

## Prepare the vendor files

Use the `lineage-24.0` branches of the [common device tree](https://github.com/LineageOS/android_device_samsung_sm7325-common/tree/lineage-24.0) at `device/samsung/sm7325-common` and the [common vendor tree](https://github.com/TheMuppets/proprietary_vendor_samsung_sm7325-common/tree/lineage-24.0) at `vendor/samsung/sm7325-common`. The common tree maintains its own firmware baseline.

Prepare a `T630XXSBDZK4` firmware dump with `product/` and `vendor/` from the AP archive. Recovery also needs the Qualcomm IPA firmware from the matching BL archive. Extract `NON-HLOS.bin.lz4` from BL, decompress it to `NON-HLOS.bin`, and copy its six IPA files into the dump. Run the device extractor from the checkout root.

```sh
dump=/path/to/firmware-dump
mkdir -p "$dump/vendor/firmware_mnt/image"
mcopy -i /path/to/NON-HLOS.bin '::/image/yupik_ipa_fws.*' "$dump/vendor/firmware_mnt/image/"
PYTHONPATH=tools/extract-utils python3 device/samsung/gtact4prowifi/extract-files.py "$dump"
```

This generates `vendor/samsung/gtact4prowifi/gtact4prowifi-vendor.mk` and its Soong modules. The kernel builds the QCA6490 Wi-Fi driver and four RMNET modules from source. Recovery uses seven modules from the same kernel build and the STM touchscreen firmware from the stock vendor partition.

Rerun `extract-files.py` whenever `proprietary-files.txt` changes. The build copies blobs only from the generated tree, so a file added to the list but not extracted is left out of the image without an error.

## Google apps

Builds include Google apps from [MindTheGapps](https://github.com/MindTheGapps/vendor_gapps), pinned to the Android 17 commit the port was tested with. Add it to the local manifest before syncing:

```xml
<project name="MindTheGapps/vendor_gapps" path="vendor/gapps" remote="github" revision="68db0aa20f6f5304f1c0689f447a9f76842f9f5d" upstream="cinnamonbun" dest-branch="cinnamonbun" />
```

Build with `WITH_GMS=false` for an image without Google apps. Google's apps may not be redistributed, so do not publish builds that include them.

## Android source patches

The port also changes five Android projects. Recovery and vold mount exFAT media through Samsung's sdfat driver, releasetools checks the result of raw image writes, and the camera provider exits cleanly when the camera HAL fails to start and survives rild closing the HAL's radio band query. Connectivity reads per-app traffic counters one entry at a time: the tablet's kernel version override lets Android load BPF programs that the 5.4 kernel supports through backports, but the kernel lacks the 5.10 batch map API. Apply each patch once from the Android checkout root.

```sh
for p in bootable/recovery system/vold build/make hardware/samsung packages/modules/Connectivity; do
    git -C "$p" am "$PWD"/device/samsung/gtact4prowifi/patches/"$p"/*.patch
done
```

## Build

Sync the repositories in `device/samsung/sm7325-common/lineage.dependencies` at their listed paths and apply the Android source patches above. Build from the Android checkout root:

```sh
source build/envsetup.sh
breakfast gtact4prowifi userdebug
m otapackage
```

The full install package is written to `out/target/product/gtact4prowifi/lineage_gtact4prowifi-ota.zip` and the recovery image to `out/target/product/gtact4prowifi/recovery.img`. To build only recovery, run `m recoveryimage`.

## Install a full update

The tablet's `/cache` partition holds 171 MB, which is too small for a full install package. On a userdebug build with root ADB, stage the package in `/data/ota_package` and let `uncrypt` record its blocks for recovery:

```sh
adb root
adb push lineage_gtact4prowifi-ota.zip /data/ota_package/update.zip
adb shell 'chown system:cache /data/ota_package/update.zip && chmod 0660 /data/ota_package/update.zip'
adb shell uncrypt /data/ota_package/update.zip /cache/recovery/block.map
adb shell 'echo --update_package=@/cache/recovery/block.map > /cache/recovery/command'
adb reboot recovery
```

Recovery verifies the package signature, installs it and starts Android without input. Recovery reads a package path given this way only from partitions in its fstab, so it cannot install from the microSD card unattended; use the recovery menu for that. Do not use `adb reboot sideload`: the tablet's USB connection does not start in recovery.

## Recovery boot diagnostics

From `recovery/boot-diagnostics`, run `GO111MODULE=off go test ./...` on Linux. To build a diagnostic ZIP, supply a full SM-T630 block OTA containing `boot.img` and the `otacerts.zip` from the target recovery. The packager uses the built LineageOS host tools and checks the whole-file signature against the recovery certificate. For example, this builds the display diagnostic used during r4 bring-up.

```sh
python3 build.py --display /path/to/lineage /path/to/full-installer.zip \
    /path/to/recovery/otacerts.zip /path/to/output
```

Recovery saves each run to a new `SM-T630-boot-NNN/report.txt` on the microSD card. Pass report paths to `python3 compare-reports.py` in chronological order to identify repeated log excerpts. Startup and live-watchdog fields require the corresponding Android recorder to have run during the previous boot.
