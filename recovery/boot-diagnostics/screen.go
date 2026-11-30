// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strings"
)

// Index of the package, process, or ComponentName in each r4 event-log-tags list.
// Emit only these built-in components. Other fields can contain intent data.
var screenTags = map[uint32]struct {
	action string
	field  int
}{
	30001: {"activity finished", 3},
	30005: {"activity created", 3},
	30007: {"activity resumed", 3},
	30008: {"ANR", 2},
	30009: {"activity displayed", 2},
	30011: {"process died", 2},
	30014: {"process started", 3},
	30023: {"process killed", 2},
	30037: {"process start timed out", 3},
	30039: {"process crashed", 2},
	30043: {"activity set resumed", 1},
}

var screenApps = map[string]string{
	"org.lineageos.setupwizard": "Setup Wizard",
	"com.android.launcher3":     "Launcher",
	"com.android.systemui":      "SystemUI",
	"system_server":             "system_server",
	"com.android.settings":      "Settings",
}

// Each record has already passed the pmsg record length check. These particular
// events are flat lists of integers, longs, or strings.
func listString(data []byte, index int) string {
	if len(data) < 2 || data[0] != 3 || index >= int(data[1]) {
		return ""
	}
	count := int(data[1])
	data = data[2:]
	var value string
	for i := 0; i < count; i++ {
		if len(data) < 1 {
			return ""
		}
		kind := data[0]
		data = data[1:]
		size := 4
		switch kind {
		case 0: // INT
		case 1:
			size = 8 // LONG
		case 2: // STRING
			if len(data) < 4 {
				return ""
			}
			n := binary.LittleEndian.Uint32(data)
			data = data[4:]
			if uint64(n) > uint64(len(data)) {
				return ""
			}
			size = int(n)
		default:
			return ""
		}
		if size > len(data) {
			return ""
		}
		if i == index && kind == 2 {
			value = string(data[:size])
		}
		data = data[size:]
	}
	if len(data) != 0 {
		return ""
	}
	return value
}

func (e *evidence) screenEvent(tag uint32, data []byte) bool {
	if tag == 70000 && len(data) == 5 && data[0] == 0 {
		state := binary.LittleEndian.Uint32(data[1:])
		if state <= 2 {
			e.add("display", "", "screen_toggled "+fmt.Sprint(state))
			return true
		}
	}
	desc, ok := screenTags[tag]
	if !ok {
		return false
	}
	value := listString(data, desc.field)
	pkg, _, _ := strings.Cut(value, "/")
	name, ok := screenApps[pkg]
	if !ok {
		return false
	}
	msg := name + " " + desc.action
	if tag == 30039 {
		if kind := match(exception, listString(data, 4)); kind != "" {
			msg += " " + kind
		}
	}
	e.add("UI "+name, "", msg)
	return true
}

var (
	displayState = regexp.MustCompile(`^Display device changed state: "[^"]*", (ON|OFF|DOZE|DOZE_SUSPEND|ON_SUSPEND|VR|UNKNOWN)$`)
	sleepReason  = regexp.MustCompile(`^Powering off display group due to (lid_switch|power_button|timeout|inattentive|sleep_button|application|device_admin|accessibility) \(`)
	displayed    = regexp.MustCompile(`^(Displayed|Fully drawn) ([a-zA-Z0-9_.]+)/`)
)

func (e *evidence) screenMessage(tag, msg string) {
	switch tag {
	case "ActivityTaskManager", "ActivityMetricsLogger":
		if m := displayed.FindStringSubmatch(msg); m != nil {
			if name, ok := screenApps[m[2]]; ok {
				e.add("UI "+name, "", name+" "+m[1])
			}
		}
	case "AndroidRuntime":
		if strings.HasPrefix(msg, "Process: ") {
			pkg, _, _ := strings.Cut(strings.TrimPrefix(msg, "Process: "), ",")
			if name, ok := screenApps[pkg]; ok {
				e.add("UI "+name, "", name+" listed in AndroidRuntime crash header")
			}
		}
	case "DisplayDeviceRepository":
		if state := match(displayState, msg); state != "" {
			e.add("display", "", "display device state "+state)
		}
	case "PowerGroup", "PowerManagerService":
		if reason := match(sleepReason, msg); reason != "" {
			e.add("power", "", "display sleep reason "+reason)
		}
		if strings.HasPrefix(msg, "Waking up power group from ") {
			e.add("power", "", "wake requested")
		}
	}
}
