#!/usr/bin/env -S PYTHONPATH=../../../tools/extract-utils python3
#
# SPDX-FileCopyrightText: The LineageOS Project
# SPDX-License-Identifier: Apache-2.0
#

from extract_utils.fixups_blob import blob_fixup
from extract_utils.fixups_lib import (
    lib_fixups,
)
from extract_utils.main import (
    ExtractUtils,
    ExtractUtilsModule,
)

namespace_imports = [
    'vendor/samsung/sm7325-common',
    'vendor/qcom/opensource/display',
    'hardware/qcom-caf/sm8350',
]

module = ExtractUtilsModule(
    'gtact4prowifi',
    'samsung',
    blob_fixups={
        # Lineage starts the service through INfc. ISehNfc is registered by the
        # same process, but has no framework client or HIDL source in this build.
        'vendor/etc/init/nxp.android.hardware.nfc@1.2-service.rc': blob_fixup().regex_replace(
            r'(?m)^    interface vendor\.samsung\.hardware\.nfc@2\.0::ISehNfc default\n', ''
        ),
        # The stock NFC HAL imports the pre-template android::base::Trim ABI.
        'vendor/lib64/nfc_nci_nxpsn.so': blob_fixup().add_needed('libbase_shim.so'),
    },
    lib_fixups=lib_fixups,
    namespace_imports=namespace_imports,
)

if __name__ == '__main__':
    # The shared vendor tree uses its own firmware baseline.
    utils = ExtractUtils.device(module)
    utils.run()
