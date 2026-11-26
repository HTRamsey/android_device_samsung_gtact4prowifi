# Galaxy Tab Active4 Pro Wi-Fi (SM-T630)

This LineageOS 24.0 device tree targets Samsung build `T630XXSBDZH5`. The `userdebug` recovery image builds from source. Its header geometry and device trees match stock recovery. On-device boot and hardware tests are pending.

## Prepare the kernel inputs

Place this tree at `device/samsung/gtact4prowifi` in a LineageOS checkout. From the checkout root, run the following command with the Android 15 base source ZIP, the source update ZIP whose name includes `T630XXSBDZH5`, and the original Samsung AP archive. Samsung publishes the source ZIPs together under SM-T630 in its [Open Source Release Center](https://opensource.samsung.com/uploadSearch?searchValue=SM-T630).

```sh
device/samsung/gtact4prowifi/prepare-kernel.sh "$PWD" \
    /path/to/SM-T630_15_Opensource.zip \
    /path/to/DZH5-source-update.zip \
    /path/to/AP_T630XXSBDZH5.tar.md5
```

The script uses Bash, GNU tar and coreutils, patch, unzip, lz4, Python 3, and the checkout's AOSP boot image unpacker. It applies the Samsung update and the SM7325 host-tool fix for BoringSSL, then extracts the two concatenated device trees from stock `vendor_boot`. It verifies the source archive and DTB checksums before installing the inputs under `kernel/samsung/gtact4prowifi`. An existing destination is left intact.

The kernel build selects Android Clang 11.0.2 (`r383902b1`). If the checkout does not already contain that toolchain, extract the AOSP archive into `prebuilts/clang/host/linux-x86/clang-r383902b1/` with `bin/clang` directly under that directory. [AOSP compiler archive](https://android.googlesource.com/platform/prebuilts/clang/host/linux-x86/+archive/refs/heads/android11-qpr3-release/clang-r383902b1.tar.gz)

## Prepare the vendor files

Use the `lineage-24.0` branches of the [common device tree](https://github.com/LineageOS/android_device_samsung_sm7325-common/tree/lineage-24.0) at `device/samsung/sm7325-common` and the [common vendor tree](https://github.com/TheMuppets/proprietary_vendor_samsung_sm7325-common/tree/lineage-24.0) at `vendor/samsung/sm7325-common`. The common tree maintains its own firmware baseline.

From the checkout root, run the device extractor against an unpacked `T630XXSBDZH5` firmware directory containing `product/` and `vendor/`:

```sh
PYTHONPATH=tools/extract-utils python3 device/samsung/gtact4prowifi/extract-files.py /path/to/firmware-dump
```

This generates `vendor/samsung/gtact4prowifi/gtact4prowifi-vendor.mk` and its Soong modules. The kernel build stages five stock networking modules for the vendor partition. Recovery uses seven modules built from the T630 kernel source and the STM touchscreen firmware from the stock vendor partition.

## Build recovery

Sync the repositories in `device/samsung/sm7325-common/lineage.dependencies` at their listed paths. From the checkout root, run:

```sh
source build/envsetup.sh
breakfast gtact4prowifi userdebug
m recoveryimage
```

The image is written to `out/target/product/gtact4prowifi/recovery.img`.
