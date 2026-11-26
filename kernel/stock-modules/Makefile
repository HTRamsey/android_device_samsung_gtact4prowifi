# SPDX-License-Identifier: Apache-2.0
# These five external drivers are distributed in the matching stock vendor image.
modules := qca_cld3_wlan.ko rmnet_core.ko rmnet_ctl.ko rmnet_offload.ko rmnet_shs.ko
module_files := $(addprefix $(STOCK_MODULE_DIR)/,$(modules))

.PHONY: all modules_install
all: $(module_files)

modules_install: $(module_files)
	release=$$(cat "$(OUT_DIR)/include/config/kernel.release") && \
	    dest="$(INSTALL_MOD_PATH)/lib/modules/$$release/extra" && \
	    mkdir -p "$$dest" && cp $^ "$$dest/"
