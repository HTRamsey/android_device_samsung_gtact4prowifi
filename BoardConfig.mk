#
# SPDX-FileCopyrightText: The LineageOS Project
# SPDX-License-Identifier: Apache-2.0
#

DEVICE_PATH := device/samsung/gtact4prowifi

include device/samsung/sm7325-common/BoardConfigCommon.mk

# This single-model product gets its identity from the generated product props.
SOONG_CONFIG_libinit := $(filter-out vendor_init_lib,$(SOONG_CONFIG_libinit))

# The SM7325 phone configuration also probes macro camera ID 54. Use the
# tablet camera module's own list of cameras.
SOONG_CONFIG_samsungCameraVars := $(filter-out extra_ids,$(SOONG_CONFIG_samsungCameraVars))

# Stock T630XXSBDZH5 PIT and super metadata
BOARD_RECOVERYIMAGE_PARTITION_SIZE := 100663296
BOARD_CACHEIMAGE_PARTITION_SIZE := 209715200
BOARD_SUPER_PARTITION_SIZE := 9437184000
BOARD_SUPER_PARTITION_GROUPS := qti_dynamic_partitions
BOARD_QTI_DYNAMIC_PARTITIONS_PARTITION_LIST := system product vendor odm
BOARD_QTI_DYNAMIC_PARTITIONS_SIZE := 9432989696

# Samsung's top-level vbmeta assigns recovery to rollback-index location 6.
BOARD_AVB_RECOVERY_ROLLBACK_INDEX_LOCATION := 6

# Both stock vendor_boot (v3) and recovery (v2) carry these header fields.
GTACT4PROWIFI_BOOT_ARGS := --board SRPVE10A011 --ramdisk_offset 0x02000000 --tags_offset 0x01e00000
BOARD_MKBOOTIMG_ARGS += $(GTACT4PROWIFI_BOOT_ARGS)
BOARD_RECOVERY_MKBOOTIMG_ARGS += $(GTACT4PROWIFI_BOOT_ARGS)
BOARD_CUSTOM_DTBIMG_MK := $(DEVICE_PATH)/dtb.mk
BOARD_CUSTOM_DTBOIMG_MK := $(DEVICE_PATH)/dtbo.mk

# Both kernels start from the configuration embedded in T630XXSBDZH5.
TARGET_KERNEL_CLANG_VERSION := r383902b1
# Samsung's 5.4 Makefile adds Clang's --target only for a cross build.
KERNEL_CROSS_COMPILE := CROSS_COMPILE=aarch64-linux-gnu-
TARGET_KERNEL_ADDITIONAL_FLAGS += DISABLE_WRAPPER=1 CONFIG_SECTION_MISMATCH_WARN_ONLY=y PROJECT_NAME=gtact4pro
TARGET_KERNEL_CONFIG_EXT := $(DEVICE_PATH)/kernel/gtact4prowifi.config

GTACT4PROWIFI_KERNEL_PORT := kernel/samsung/gtact4prowifi/lineage
ifneq ($(wildcard $(GTACT4PROWIFI_KERNEL_PORT)),)
TARGET_KERNEL_SOURCE := $(GTACT4PROWIFI_KERNEL_PORT)
TARGET_KERNEL_CONFIG_EXT += $(TARGET_KERNEL_SOURCE)/arch/arm64/configs/vendor/gtact4prowifi_lineage.config
else
TARGET_KERNEL_SOURCE := kernel/samsung/gtact4prowifi/source
# The Samsung 5.4.274 build uses the five modules from its stock vendor image.
TARGET_MODULE_ALIASES := $(filter-out wlan.ko:qca_cld3_wlan.ko,$(TARGET_MODULE_ALIASES))
TARGET_KERNEL_EXT_MODULE_ROOT := $(DEVICE_PATH)/kernel
TARGET_KERNEL_EXT_MODULES := stock-modules
GTACT4PROWIFI_STOCK_MODULE_DIR := vendor/samsung/gtact4prowifi/proprietary/vendor/lib/modules
TARGET_KERNEL_ADDITIONAL_FLAGS += STOCK_MODULE_DIR=$(abspath $(GTACT4PROWIFI_STOCK_MODULE_DIR))
endif
BOARD_VENDOR_KERNEL_MODULES_LOAD := $(strip $(shell cat $(DEVICE_PATH)/modules.load))
BOARD_RECOVERY_RAMDISK_KERNEL_MODULES_LOAD := $(strip $(shell cat $(DEVICE_PATH)/modules.load.recovery))
RECOVERY_KERNEL_MODULES := $(BOARD_RECOVERY_RAMDISK_KERNEL_MODULES_LOAD)

# Recovery
TARGET_BOARD_INFO_FILE := $(DEVICE_PATH)/board-info.txt
TARGET_RECOVERY_FSTAB := $(DEVICE_PATH)/recovery/fstab.qcom
TARGET_RECOVERY_DEFAULT_ROTATION := ROTATION_LEFT

# Display
TARGET_SCREEN_DENSITY := 240
DEVICE_MANIFEST_FILE += $(DEVICE_PATH)/configs/display/manifest.xml

# OTA assert
TARGET_OTA_ASSERT_DEVICE := gtact4prowifi
TARGET_RELEASETOOLS_EXTENSIONS := $(DEVICE_PATH)/releasetools
BOARD_VENDOR_SEPOLICY_DIRS += $(DEVICE_PATH)/sepolicy/vendor
SYSTEM_EXT_PRIVATE_SEPOLICY_DIRS += $(DEVICE_PATH)/sepolicy/system_ext/private
TARGET_RECOVERY_UPDATER_LIBS :=

# Security patch
VENDOR_SECURITY_PATCH := 2026-08-05

# Properties
TARGET_VENDOR_PROP += $(DEVICE_PATH)/vendor.prop
