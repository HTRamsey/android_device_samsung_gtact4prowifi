#
# SPDX-FileCopyrightText: The LineageOS Project
# SPDX-License-Identifier: Apache-2.0
#

# Inherit device configuration
$(call inherit-product, device/samsung/gtact4prowifi/device.mk)

# Inherit from the 64 bit configuration
$(call inherit-product, $(SRC_TARGET_DIR)/product/core_64_bit.mk)

# Inherit from the common Open Source product configuration
TARGET_SUPPORTS_OMX_SERVICE := false
$(call inherit-product, $(SRC_TARGET_DIR)/product/aosp_base.mk)

# Inherit some common Lineage stuff
$(call inherit-product, vendor/lineage/config/common_full_tablet_wifionly.mk)

# Boot animation
TARGET_SCREEN_HEIGHT := 1920
TARGET_SCREEN_WIDTH := 1200

## Device identifier. This must come after all inclusions
PRODUCT_NAME := lineage_gtact4prowifi
PRODUCT_DEVICE := gtact4prowifi
PRODUCT_BRAND := samsung
PRODUCT_MODEL := SM-T630
PRODUCT_MANUFACTURER := samsung
PRODUCT_GMS_CLIENTID_BASE := android-samsung

PRODUCT_CHARACTERISTICS := tablet

PRODUCT_SHIPPING_API_LEVEL := 32

# Stock build identity
PRODUCT_BUILD_PROP_OVERRIDES += \
    BuildFingerprint="samsung/gtact4prowifixx/gtact4prowifi:15/AP3A.240905.015.A2/T630XXSBDZH5:user/release-keys" \
    BuildDesc="gtact4prowifixx-user 15 AP3A.240905.015.A2 T630XXSBDZH5 release-keys"
