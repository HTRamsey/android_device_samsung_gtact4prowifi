// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestScreenReport(t *testing.T) {
	list := func(fields ...any) []byte {
		data := []byte{3, byte(len(fields))}
		for _, field := range fields {
			switch x := field.(type) {
			case string:
				data = append(data, 2)
				data = binary.LittleEndian.AppendUint32(data, uint32(len(x)))
				data = append(data, x...)
			case int:
				data = binary.LittleEndian.AppendUint32(append(data, 0), uint32(x))
			case int64:
				data = binary.LittleEndian.AppendUint64(append(data, 1), uint64(x))
			default:
				t.Fatal("invalid test field")
			}
		}
		return data
	}
	var e evidence
	fields := list(0, 217, "org.lineageos.setupwizard/.Welcome", int64(12))
	if !e.screenEvent(30009, fields) || !e.screenEvent(30039, list(42, 0, "com.android.systemui", 0, "java.lang.IllegalStateException", "private message", "Location.java", 32, 0)) {
		t.Fatal("missed UI event")
	}
	if e.screenEvent(30009, fields[:len(fields)-1]) || e.screenEvent(30009, list(0, 1, "org.lineageos.setupwizard.other/.Secret", int64(4))) || e.screenEvent(30005, list(0, 2, 4, "some.private/.Name", "org.lineageos.setupwizard", "private URI", 0)) {
		t.Fatal("accepted invalid or unrelated event")
	}
	e.screenMessage("DisplayDeviceRepository", `Display device changed state: "private display label", DOZE`)
	e.screenMessage("ActivityTaskManager", "Displayed com.android.launcher3/.Launcher for user 0: +42ms")
	e.screenMessage("PowerGroup", "Powering off display group due to lid_switch (groupId= 0, uid= 1000)")
	got := strings.Join(e.lines(), "\n")
	for _, want := range []string{"Setup Wizard activity displayed", "SystemUI process crashed java.lang.IllegalStateException", "display device state DOZE", "Launcher Displayed", "display sleep reason lid_switch"} {
		if !strings.Contains(got, want) {
			t.Error("missing", want)
		}
	}
	if strings.Contains(got, "private") || strings.Contains(got, "Location.java") {
		t.Fatal("unfiltered text in report")
	}
}
