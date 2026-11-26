#
# SPDX-License-Identifier: Apache-2.0
#

# Keep both concatenated FDTs from Samsung's vendor_boot, including its RTIC data.
$(INSTALLED_DTBIMAGE_TARGET): kernel/samsung/gtact4prowifi/firmware/base.dtb
	$(copy-file-to-target)
