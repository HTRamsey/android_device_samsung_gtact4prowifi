#
# SPDX-License-Identifier: Apache-2.0
#

# Keep both concatenated FDTs from Samsung's vendor_boot, including its RTIC data.
$(INSTALLED_DTBIMAGE_TARGET): kernel/samsung/gtact4prowifi/firmware/base.dtb
	$(copy-file-to-target)

# The Lineage kernel image rule also stages modules and generates modules.dep.
$(TARGET_PREBUILT_INT_KERNEL): $(DEVICE_PATH)/modules.load $(DEVICE_PATH)/modules.load.recovery

# AVB footer commands read the fingerprint at execution time. Ninja cannot
# infer the input from that shell read. Refresh the raw images and the
# metadata used to generate the four dynamic partitions on a new build.
$(INSTALLED_BOOTIMAGE_TARGET) $(INSTALLED_DTBOIMAGE_TARGET) \
$(INSTALLED_RECOVERYIMAGE_TARGET) $(INSTALLED_VENDOR_BOOTIMAGE_TARGET) \
$(INSTALLED_MISC_INFO_TARGET): $(BUILD_FINGERPRINT_FILE)
