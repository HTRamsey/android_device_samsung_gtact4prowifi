// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveDisplayEvidence(t *testing.T) {
	var e evidence
	for _, line := range []string{
		"Found vendor.lineage.livedisplay.IAdaptiveBacklight/default in device VINTF manifest.",
		"Waited one second for vendor.lineage.livedisplay.IDisplayColorCalibration/default (private context)",
		"Since 'vendor.lineage.livedisplay.IDisplayModes/default' could not be found trying to start it as a lazy AIDL service.",
		"Could not find vendor.lineage.livedisplay.ISunlightEnhancement/default in the VINTF manifest.",
		"Waited one second for vendor.lineage.livedisplay.PrivateName/default",
	} {
		e.displayLine(line, "")
	}
	got := strings.Join(e.lines(), "\n")
	want := "LiveDisplay IAdaptiveBacklight | declared\nLiveDisplay IDisplayColorCalibration | waiting\nLiveDisplay IDisplayModes | service unavailable\nLiveDisplay ISunlightEnhancement | undeclared"
	if got != want {
		t.Fatal(got)
	}
	root := t.TempDir()
	path := filepath.Join(root, "lcd/panel/power_reduce")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture must stay intact"), 0444); err != nil {
		t.Fatal(err)
	}
	var result strings.Builder
	writeDisplayNodes(&result, root)
	if !strings.Contains(result.String(), "power_reduce present mode=0444") || strings.Count(result.String(), " absent") != 3 {
		t.Fatal(result.String())
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "fixture must stay intact" {
		t.Fatal("fixture changed")
	}
}
