// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// These are the four exact capability probes made by the Samsung Qualcomm
// LiveDisplay service. Recovery can check existence without opening a sysfs
// attribute for writing. Android init may assign different owners after boot.
var displayNodes = []struct{ iface, path string }{
	{"IAdaptiveBacklight", "lcd/panel/power_reduce"},
	{"IDisplayColorCalibration", "mdnie/mdnie/sensorRGB"},
	{"IDisplayModes", "mdnie/mdnie/mode"},
	{"ISunlightEnhancement", "mdnie/mdnie/outdoor"},
}

func writeDisplayNodes(w io.Writer, root string) {
	fmt.Fprintln(w, "\nRecovery display controls (stat only)")
	for _, n := range displayNodes {
		info, err := os.Stat(filepath.Join(root, n.path))
		switch {
		case os.IsNotExist(err):
			fmt.Fprintln(w, n.iface, n.path, "absent")
		case err != nil:
			fmt.Fprintln(w, n.iface, n.path, "unavailable")
		default:
			st := info.Sys().(*syscall.Stat_t)
			fmt.Fprintf(w, "%s %s present mode=%04o uid=%d gid=%d\n", n.iface, n.path, info.Mode().Perm(), st.Uid, st.Gid)
		}
	}
}

var displayInstance = regexp.MustCompile(`\bvendor\.lineage\.livedisplay\.(IAdaptiveBacklight|IDisplayColorCalibration|IDisplayModes|ISunlightEnhancement)/default\b`)

func (e *evidence) displayLine(s, when string) {
	m := displayInstance.FindStringSubmatch(s)
	if m == nil {
		return
	}
	low := strings.ToLower(s)
	state := "mentioned"
	switch {
	case strings.Contains(low, "waited one second"), strings.Contains(low, "waiting for service"):
		state = "waiting"
	case strings.Contains(low, "could not be found trying to start"), strings.Contains(low, "unable to start"), strings.Contains(low, "unable to find"):
		state = "service unavailable"
	case strings.Contains(low, "could not find") && strings.Contains(low, "vintf manifest"):
		state = "undeclared"
	case strings.Contains(low, "found ") && strings.Contains(low, "vintf manifest"):
		state = "declared"
	}
	e.add("LiveDisplay "+m[1], when, state)
}
