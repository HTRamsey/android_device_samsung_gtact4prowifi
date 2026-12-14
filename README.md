# Galaxy Tab Active4 Pro Wi-Fi (SM-T630)

This LineageOS 24.0 device tree targets Samsung build `T630XXSBDZH5`. Recovery booted with kernels 5.4.274 and 5.4.302. Touch, buttons and the FAT microSD browser worked on the SM-T630. USB sideload timed out during the 5.4.274 test.

## Prepare the kernel inputs

Place this tree at `device/samsung/gtact4prowifi` in a LineageOS checkout. From the checkout root, run the following command with the Android 15 base source ZIP, the source update ZIP whose name includes `T630XXSBDZH5`, and the original Samsung AP archive. Samsung publishes the source ZIPs together under SM-T630 in its [Open Source Release Center](https://opensource.samsung.com/uploadSearch?searchValue=SM-T630).

```sh
device/samsung/gtact4prowifi/prepare-kernel.sh "$PWD" \
    /path/to/SM-T630_15_Opensource.zip \
    /path/to/DZH5-source-update.zip \
    /path/to/AP_T630XXSBDZH5.tar.md5
```

The script uses Bash, GNU tar and coreutils, patch, unzip, lz4, Python 3, and the checkout's AOSP boot image unpacker. It applies the Samsung update and the SM7325 host-tool fix for BoringSSL, then extracts the two concatenated device trees from stock `vendor_boot`. It verifies the source archive and DTB checksums before installing the inputs under `kernel/samsung/gtact4prowifi`.

For the LineageOS 24 system build, clone the [tablet kernel](https://github.com/HTRamsey/android_kernel_samsung_gtact4prowifi) alongside the prepared Samsung source. The r4 Wi-Fi build uses `sm-t630-r4-rpmh-irq` at `fa6bb38e857879107ec021cd944bec6f629cb904`. It includes the BPF backport Android needs and the tested USB fix. It also restores the stock DZH5 RPMh TX-done handling and turns KFENCE sampling off, which together address the random restarts. The build selects this checkout when the `lineage` directory exists. A checkout containing only the prepared Samsung source builds the original recovery. Use fresh kernel intermediates when switching between the two.

```sh
git clone -b sm-t630-r4-rpmh-irq https://github.com/HTRamsey/android_kernel_samsung_gtact4prowifi kernel/samsung/gtact4prowifi/lineage
```

The kernel build selects Android Clang 11.0.2 (`r383902b1`). If the checkout does not already contain that toolchain, extract the AOSP archive into `prebuilts/clang/host/linux-x86/clang-r383902b1/` with `bin/clang` directly under that directory. [AOSP compiler archive](https://android.googlesource.com/platform/prebuilts/clang/host/linux-x86/+archive/refs/heads/android11-qpr3-release/clang-r383902b1.tar.gz)

## Prepare the vendor files

Use the `lineage-24.0` branches of the [common device tree](https://github.com/LineageOS/android_device_samsung_sm7325-common/tree/lineage-24.0) at `device/samsung/sm7325-common` and the [common vendor tree](https://github.com/TheMuppets/proprietary_vendor_samsung_sm7325-common/tree/lineage-24.0) at `vendor/samsung/sm7325-common`. The common tree maintains its own firmware baseline.

Prepare a `T630XXSBDZH5` firmware dump with `product/` and `vendor/` from the AP archive. Recovery also needs the Qualcomm IPA firmware from the matching BL archive. Extract `NON-HLOS.bin.lz4` from BL, decompress it to `NON-HLOS.bin`, and copy its six IPA files into the dump. Run the device extractor from the checkout root.

```sh
dump=/path/to/firmware-dump
mkdir -p "$dump/vendor/firmware_mnt/image"
mcopy -i /path/to/NON-HLOS.bin '::/image/yupik_ipa_fws.*' "$dump/vendor/firmware_mnt/image/"
PYTHONPATH=tools/extract-utils python3 device/samsung/gtact4prowifi/extract-files.py "$dump"
```

This generates `vendor/samsung/gtact4prowifi/gtact4prowifi-vendor.mk` and its Soong modules. The 5.4.302 kernel builds the QCA6490 Wi-Fi driver and four RMNET modules from source. The 5.4.274 kernel uses the corresponding Samsung binaries. Recovery uses seven modules built from the T630 kernel source and the STM touchscreen firmware from the stock vendor partition.

## Android network statistics

For a system build with the tablet's 5.4 kernel, apply the following patch once from the Android checkout root. The tablet advertises backported BPF features to the Android loader. Its kernel still needs single-entry map reads for per-app traffic counters. The patch checks the running kernel release before selecting batch reads.

```sh
git -C packages/modules/Connectivity apply "$PWD/device/samsung/gtact4prowifi/connectivity/bpf-map-batch-kernel-version.patch"
```

## Android source patches

The port also changes four Android projects. Recovery and vold mount exFAT media through Samsung's sdfat driver, releasetools checks the result of raw image writes, and the camera provider exits cleanly when the camera HAL fails to start and survives rild closing the HAL's radio band query. Apply each patch once from the Android checkout root.

```sh
for p in bootable/recovery system/vold build/make hardware/samsung; do
    git -C "$p" am "$PWD"/device/samsung/gtact4prowifi/patches/"$p"/*.patch
done
```

## Build recovery

Sync the repositories in `device/samsung/sm7325-common/lineage.dependencies` at their listed paths. On a fresh LineageOS 24 checkout, apply these patches once from the Android checkout root. They let recovery and Android mount exFAT cards through Samsung's built-in `sdfat` driver and make the OTA abort if it cannot write a raw boot image.

```sh
git -C bootable/recovery apply "$PWD/device/samsung/gtact4prowifi/recovery/sdfat-exfat.patch"
git -C system/vold apply "$PWD/device/samsung/gtact4prowifi/recovery/vold-sdfat-exfat.patch"
git -C build/make apply "$PWD/device/samsung/gtact4prowifi/releasetools/assert-raw-image-write.patch"
```

Build from the Android checkout root:

```sh
source build/envsetup.sh
breakfast gtact4prowifi userdebug
m recoveryimage
```

The image is written to `out/target/product/gtact4prowifi/recovery.img`.

## Recovery boot diagnostics

From `recovery/boot-diagnostics`, run `GO111MODULE=off go test ./...` on Linux. To build a diagnostic ZIP, supply a full SM-T630 block OTA containing `boot.img` and the `otacerts.zip` from the target recovery. The packager uses the built LineageOS host tools and checks the whole-file signature against the recovery certificate. For example, this builds the display diagnostic used during r4 bring-up.

```sh
python3 build.py --display /path/to/lineage /path/to/full-installer.zip \
    /path/to/recovery/otacerts.zip /path/to/output
```

Recovery saves each run to a new `SM-T630-boot-NNN/report.txt` on the microSD card. Pass report paths to `python3 compare-reports.py` in chronological order to identify repeated log excerpts. Startup and live-watchdog fields require the corresponding Android recorder to have run during the previous boot.
