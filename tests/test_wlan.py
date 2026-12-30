# SPDX-License-Identifier: Apache-2.0
"""Exercise the common tree's tablet init filter on the real shared rc file."""
import os
from pathlib import Path
import subprocess
import unittest


TOP = Path(os.environ.get('ANDROID_BUILD_TOP', Path(__file__).resolve().parents[4]))
INIT = TOP / 'device/samsung/sm7325-common/init'
AWK = TOP / 'prebuilts/build-tools/linux-x86/bin/one-true-awk'


class WlanTest(unittest.TestCase):
    def test_tablet_filter(self):
        source = (INIT / 'init.target.rc').read_text()
        lines = source.splitlines(keepends=True)
        probes = [line for line in lines if 'qca_cld3_wlan' in line and 'modprobe' in line]
        self.assertEqual(len(probes), 2)
        expected = ''.join(line for line in lines if line not in probes
                           and line.strip() != '#Load WLAN driver')
        cmd = [AWK, '-f', INIT / 'filter-tablet-wlan.awk']
        result = subprocess.run(cmd, input=source, text=True, capture_output=True, check=True)
        self.assertEqual(result.stdout, expected)
        for changed in (source.replace(probes[0], ''), source + probes[1]):
            result = subprocess.run(cmd, input=changed, text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('Expected exactly two late WLAN modprobe commands', result.stderr)
