#
# SPDX-License-Identifier: Apache-2.0
#

gtact4prowifi_dts_dir := $(TARGET_KERNEL_SOURCE)/arch/arm64/boot/dts/samsung/gtactpro/gtact4prowifi
# Preserve the board revision order from Samsung's recovery and dtbo partition.
gtact4prowifi_dtbos := $(addprefix $(DTBO_OUT)/gtact4prowifi_eur_open_w00_r,04.dtbo 01.dtbo 02.dtbo)
gtact4prowifi_mkdtimg := $(HOST_OUT_EXECUTABLES)/mkdtimg$(HOST_EXECUTABLE_SUFFIX)

$(gtact4prowifi_dtbos): $(DTBO_OUT)/%.dtbo: $(gtact4prowifi_dts_dir)/%.dts $(DTC)
	@mkdir -p $(dir $@)
	$(DTC) -I dts -O dtb -o $@ $<

$(BOARD_PREBUILT_DTBOIMAGE): $(gtact4prowifi_dtbos) $(gtact4prowifi_mkdtimg)
	@mkdir -p $(dir $@)
	$(gtact4prowifi_mkdtimg) create $@ --page_size=$(BOARD_KERNEL_PAGESIZE) $(gtact4prowifi_dtbos)
