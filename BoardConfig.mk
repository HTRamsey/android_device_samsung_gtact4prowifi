#
# SPDX-FileCopyrightText: The LineageOS Project
# SPDX-License-Identifier: Apache-2.0
#

DEVICE_PATH := device/samsung/gtact4prowifi

include device/samsung/sm7325-common/BoardConfigCommon.mk

# Stock T630XXSBDZH5 PIT and super metadata
BOARD_RECOVERYIMAGE_PARTITION_SIZE := 100663296
BOARD_CACHEIMAGE_PARTITION_SIZE := 209715200
BOARD_SUPER_PARTITION_SIZE := 9437184000
BOARD_SUPER_PARTITION_GROUPS := qti_dynamic_partitions
BOARD_QTI_DYNAMIC_PARTITIONS_PARTITION_LIST := system product vendor odm
BOARD_QTI_DYNAMIC_PARTITIONS_SIZE := 9432989696

# Both stock vendor_boot (v3) and recovery (v2) carry these header fields.
GTACT4PROWIFI_BOOT_ARGS := --board SRPVE10A011 --ramdisk_offset 0x02000000 --tags_offset 0x01e00000
BOARD_MKBOOTIMG_ARGS += $(GTACT4PROWIFI_BOOT_ARGS)
BOARD_RECOVERY_MKBOOTIMG_ARGS += $(GTACT4PROWIFI_BOOT_ARGS)
BOARD_CUSTOM_DTBOIMG_MK := $(DEVICE_PATH)/dtbo.mk

# Embedded kernel configuration from the stock T630XXSBDZH5 boot image.
TARGET_KERNEL_CONFIG_EXT := $(DEVICE_PATH)/kernel/gtact4prowifi.config

# Kernel modules
BOARD_VENDOR_KERNEL_MODULES_LOAD := $(strip $(shell cat $(DEVICE_PATH)/modules.load))
BOARD_RECOVERY_RAMDISK_KERNEL_MODULES_LOAD := $(strip $(shell cat $(DEVICE_PATH)/modules.load.recovery))
RECOVERY_KERNEL_MODULES := $(BOARD_RECOVERY_RAMDISK_KERNEL_MODULES_LOAD)

# Recovery
TARGET_BOARD_INFO_FILE := $(DEVICE_PATH)/board-info.txt
TARGET_RECOVERY_FSTAB := $(DEVICE_PATH)/recovery/fstab.qcom
TARGET_RECOVERY_DEFAULT_ROTATION := ROTATION_LEFT

# Display
TARGET_SCREEN_DENSITY := 240

# OTA assert
TARGET_OTA_ASSERT_DEVICE := gtact4prowifi

# Security patch
VENDOR_SECURITY_PATCH := 2026-08-05

# SePolicy
SYSTEM_EXT_PRIVATE_SEPOLICY_DIRS += $(DEVICE_PATH)/sepolicy/system_ext/private

# Properties
TARGET_VENDOR_PROP += $(DEVICE_PATH)/vendor.prop
