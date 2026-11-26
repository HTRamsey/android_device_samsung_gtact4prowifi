#
# SPDX-License-Identifier: Apache-2.0
#

# Keep both concatenated FDTs from Samsung's vendor_boot, including its RTIC data.
$(INSTALLED_DTBIMAGE_TARGET): kernel/samsung/gtact4prowifi/firmware/base.dtb
	$(copy-file-to-target)

# The Lineage kernel image rule also stages modules and generates modules.dep.
$(TARGET_PREBUILT_INT_KERNEL): $(DEVICE_PATH)/kernel/stock-modules/Makefile \
    $(GTACT4PROWIFI_STOCK_MODULE_DIR) $(wildcard $(GTACT4PROWIFI_STOCK_MODULE_DIR)/*.ko) \
    $(DEVICE_PATH)/modules.load $(DEVICE_PATH)/modules.load.recovery
