# Galaxy Tab Active4 Pro Wi-Fi (SM-T630)

This LineageOS 24.0 device tree targets Samsung build `T630XXSBDZH5`. The kernel and recovery build rules are under development. A complete LineageOS recovery build and an on-device boot test are pending.

## Prepare the kernel inputs

Place this tree at `device/samsung/gtact4prowifi` in a LineageOS checkout. From the checkout root, run the following command with the Android 15 base source ZIP, the source update ZIP whose name includes `T630XXSBDZH5`, and the original Samsung AP archive. Samsung publishes the source ZIPs together under SM-T630 in its [Open Source Release Center](https://opensource.samsung.com/uploadSearch?searchValue=SM-T630).

```sh
device/samsung/gtact4prowifi/prepare-kernel.sh "$PWD" \
    /path/to/SM-T630_15_Opensource.zip \
    /path/to/DZH5-source-update.zip \
    /path/to/AP_T630XXSBDZH5.tar.md5
```

The script uses Bash, GNU tar and coreutils, unzip, lz4, Python 3, and the checkout's AOSP boot image unpacker. It applies the Samsung update to the base source and extracts the two concatenated device trees from stock `vendor_boot`. It verifies the source archive and DTB checksums before installing the inputs under `kernel/samsung/gtact4prowifi`. An existing destination is left intact.

The kernel build selects Android Clang 11.0.2 (`r383902b1`). If the checkout does not already contain that toolchain, extract the AOSP archive into `prebuilts/clang/host/linux-x86/clang-r383902b1/` with `bin/clang` directly under that directory. [AOSP compiler archive](https://android.googlesource.com/platform/prebuilts/clang/host/linux-x86/+archive/refs/heads/android11-qpr3-release/clang-r383902b1.tar.gz)

The normal recovery target is `m recoveryimage` after selecting the T630 product. Product configuration also requires the SM7325 common tree and the generated Samsung vendor makefiles. The current proprietary file list still includes S7 FE donor entries.
