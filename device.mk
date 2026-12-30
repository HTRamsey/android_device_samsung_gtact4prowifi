#
# SPDX-FileCopyrightText: The LineageOS Project
# SPDX-License-Identifier: Apache-2.0
#

TARGET_IS_TABLET := true

# Recovery discards metadata-encrypted userdata on a factory reset. Both Android
# fstabs must let fs_mgr create the encrypted filesystem on the next boot.
PRODUCT_COPY_FILES += \
    $(LOCAL_PATH)/init/fstab.qcom:$(TARGET_COPY_OUT_VENDOR_RAMDISK)/first_stage_ramdisk/fstab.qcom \
    $(LOCAL_PATH)/init/fstab.qcom:$(TARGET_COPY_OUT_VENDOR)/etc/fstab.qcom

# Apply the shared tablet patches together. Stock SM7325 libinit changes
# unknown bootloader models to a52sxq, which breaks the tablet init import.
ifeq ($(wildcard device/samsung/sm7325-common/init/filter-tablet-wlan.awk),)
$(error Apply the SM7325 common patches from device/samsung/gtact4prowifi first)
endif
$(call inherit-product, device/samsung/sm7325-common/common.mk)

# vendor_modprobe.sh already loads qca_cld3_wlan in early-init.
$(call soong_config_set_bool,sm7325_init,skip_late_wlan_modprobe,true)

# Non-A/B: ship applypatch and the vendor_flash_recovery service, so the
# recovery image an update writes to /vendor/etc/recovery.img actually gets
# flashed to the recovery partition.
$(call inherit-product, $(SRC_TARGET_DIR)/product/non_ab_device.mk)

# A stale generated makefile can silently omit new hardware dependencies.
ifneq ($(shell sha256sum -c vendor/samsung/gtact4prowifi/inputs.sha256 >/dev/null && echo ok),ok)
$(error Missing or stale SM-T630 vendor files. Rerun device/samsung/gtact4prowifi/extract-files.py with the DZK4 dump)
endif
$(call inherit-product, vendor/samsung/gtact4prowifi/gtact4prowifi-vendor.mk)

# Google apps from MindTheGapps, synced to vendor/gapps (see README). Build
# with WITH_GMS=false for an image without them. WITH_GMS also drops the space
# LineageOS otherwise reserves in /product for adding GApps after install.
WITH_GMS ?= true
ifeq ($(WITH_GMS),true)
ifeq ($(wildcard vendor/gapps/arm64/arm64-vendor.mk),)
$(error WITH_GMS is true but vendor/gapps is missing: sync MindTheGapps (see README) or build with WITH_GMS=false)
endif
$(call inherit-product, vendor/gapps/arm64/arm64-vendor.mk)
endif

# Keep the Samsung radio interface used by the camera, but omit the
# common phone's cellular scan, subscription and dual-SIM network defaults.
PRODUCT_VENDOR_PROPERTY_BLACKLIST += \
    persist.vendor.radio.atfwd.start \
    persist.vendor.radio.enableadvancedscan \
    ro.radio.noril \
    ro.telephony.default_cdma_sub \
    ro.telephony.default_network
PRODUCT_ODM_PROPERTIES += \
    persist.vendor.radio.atfwd.start=false \
    ro.radio.noril=yes

# The common tree advertises SIM-based NFC card emulation.
PRODUCT_COPY_FILES += \
    $(LOCAL_PATH)/configs/permissions/gtact4prowifi.xml:$(TARGET_COPY_OUT_VENDOR)/etc/permissions/gtact4prowifi.xml

# Overlay
PRODUCT_PACKAGES += \
    FrameworksResDevice \
    Launcher3ResDevice \
    SettingsProviderResDevice \
    SystemUIResDevice \
    WifiResDevice

# AAPT
PRODUCT_AAPT_CONFIG := normal
PRODUCT_AAPT_PREF_CONFIG := hdpi

# Init files
PRODUCT_PACKAGES += \
    init.gtact4prowifi.recovery.rc \
    init.gtact4prowifi.rc

PRODUCT_PACKAGES_DEBUG += gtact4prowifi-sideload-diagnostics

PRODUCT_PACKAGES += gtact4prowifi_wlan_mac

# Input configs
PRODUCT_COPY_FILES += \
    $(LOCAL_PATH)/configs/idc/sec_e-pen.idc:$(TARGET_COPY_OUT_VENDOR)/usr/idc/sec_e-pen.idc \
    $(LOCAL_PATH)/configs/idc/Vendor_04e8_Product_a035.idc:$(TARGET_COPY_OUT_VENDOR)/usr/idc/Vendor_04e8_Product_a035.idc \
    $(LOCAL_PATH)/configs/keylayout/gpio_keys.kl:$(TARGET_COPY_OUT_VENDOR)/usr/keylayout/gpio_keys.kl \
    $(LOCAL_PATH)/configs/keylayout/Vendor_04e8_Product_a035.kl:$(TARGET_COPY_OUT_VENDOR)/usr/keylayout/Vendor_04e8_Product_a035.kl

# Sensors
PRODUCT_COPY_FILES += \
    $(LOCAL_PATH)/sensors/hals.conf:$(TARGET_COPY_OUT_VENDOR)/etc/sensors/hals.conf

# Soong namespaces
PRODUCT_SOONG_NAMESPACES += \
    $(LOCAL_PATH)
