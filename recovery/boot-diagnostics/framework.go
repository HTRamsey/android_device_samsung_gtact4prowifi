// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strings"
)

var (
	fatalPID       = regexp.MustCompile(`\bpid ([0-9]{1,8}) \(([^()]{1,160})\)\s*$`)
	tombstonePID   = regexp.MustCompile(`^pid: ([0-9]{1,8}), .* >>> ([^ ]{1,160}) <<<\s*$`)
	halProcess     = regexp.MustCompile(`^(android\.hardware\.|vendor\.(qti|samsung)\.)[a-zA-Z0-9@._-]{1,110}$`)
	serverGone     = regexp.MustCompile(`^Exit zygote because system server \(pid ([0-9]{1,8})\) has terminated`)
	childSignal    = regexp.MustCompile(`^Process ([0-9]{1,8}) exited due to signal ([0-9]{1,3})\b`)
	bootPhase      = regexp.MustCompile(`^Starting phase (100|200|480|500|520|550|600|1000)$`)
	blockedMonitor = regexp.MustCompile(`Blocked in monitor ((?:com\.android\.server|android\.os)\.[A-Za-z0-9_.$]{1,140}) on `)
	blockedThread  = regexp.MustCompile(`\((main|watchdog\.monitor|android\.(?:fg|ui|io|display|anim|anim\.lf|bg)|ActivityManager|PowerManagerService|PackageManager)\) for ([0-9]{1,5})s`)
)

func frameworkProcess(name string) string {
	if _, ok := screenApps[name]; ok {
		return name
	}
	switch name {
	case "zygote", "zygote64", "surfaceflinger", "audioserver", "cameraserver", "com.android.nfc":
		return name
	}
	name = strings.TrimPrefix(name, "/vendor/bin/hw/")
	if halProcess.MatchString(name) {
		return name
	}
	return "other"
}

func (e *evidence) watchdogSubject(s string) {
	for _, m := range blockedMonitor.FindAllStringSubmatch(s, 10) {
		e.add("framework monitor", "", m[1])
	}
	for _, m := range blockedThread.FindAllStringSubmatch(s, 10) {
		e.add("framework thread", "", m[1]+" blocked "+m[2]+"s")
	}
}

// Emit known components and numeric fields. Crash messages and complete
// tombstones can contain application data.
func (e *evidence) frameworkMessage(tag, msg string, writerPID uint16) {
	switch tag {
	case "FallbackHome":
		switch msg {
		case "User not yet unlocked":
			e.add("home", "", "waiting for user unlock")
		case "User unlocked but no home; let's hope someone enables one soon?":
			e.add("home", "", "user unlocked, HOME resolves to FallbackHome")
		case "User unlocked and real home found; let's go!":
			e.add("home", "", "user unlocked, handing off to HOME")
		}
	case "SystemServiceManager":
		if phase := match(bootPhase, msg); phase != "" {
			e.add("framework phase", "", fmt.Sprintf("PID %d starting %s", writerPID, phase))
		}
	case "Watchdog":
		e.watchdogSubject(msg)
	case "Zygote":
		if pid := match(serverGone, msg); pid != "" {
			e.add("system_server exit", "", "PID "+pid+" terminated")
		}
		if m := childSignal.FindStringSubmatch(msg); m != nil {
			e.add("zygote child exit", "", "PID "+m[1]+" signal "+m[2])
		}
	case "libc":
		if sig := nativeSignal.FindStringSubmatch(msg); sig != nil {
			if m := fatalPID.FindStringSubmatch(msg); m != nil {
				e.add("native crash", "", "PID "+m[1]+" "+frameworkProcess(m[2])+" signal "+sig[1])
			} else {
				e.add("native crash", "", fmt.Sprintf("pmsg writer PID %d signal %s", writerPID, sig[1]))
			}
		}
	case "DEBUG":
		if m := tombstonePID.FindStringSubmatch(msg); m != nil {
			e.add("tombstone", "", "PID "+m[1]+" "+frameworkProcess(m[2]))
		}
	}
}

func (e *evidence) frameworkEvent(tag uint32, data []byte) bool {
	switch tag {
	case 2802: // watchdog, one string containing the blocked checker descriptions
		if len(data) < 5 || data[0] != 2 || uint64(binary.LittleEndian.Uint32(data[1:])) != uint64(len(data)-5) {
			return false
		}
		e.add("framework watchdog", "", "system_server watchdog event")
		e.watchdogSubject(string(data[5:]))
	case 30051: // am_user_state_changed, list of two INTs
		if len(data) != 12 || data[0] != 3 || data[1] != 2 || data[2] != 0 || binary.LittleEndian.Uint32(data[3:]) != 0 || data[7] != 0 {
			return false
		}
		states := [...]string{"booting", "running locked", "unlocking", "unlocked", "stopping", "shutdown"}
		state := binary.LittleEndian.Uint32(data[8:])
		if state >= uint32(len(states)) {
			return false
		}
		e.add("user 0", "", states[state])
	case 30070, 30071, 30072: // UserController, one INT user ID
		if len(data) != 5 || data[0] != 0 || binary.LittleEndian.Uint32(data[1:]) != 0 {
			return false
		}
		e.add("user 0", "", [...]string{"finish unlocking", "finish unlocked", "finish unlocked completed"}[tag-30070])
	default:
		return false
	}
	return true
}

func (e *evidence) kernelFramework(line string) {
	for _, action := range []string{"Show Blocked State", "Show Memory", "Show backtrace of all active CPUs"} {
		if strings.HasSuffix(line, action) && strings.Contains(strings.ToLower(line), "sysrq") {
			e.add("sysrq", match(timestamp, line), action)
		}
	}
}

// Report only known provider initialization milestones, numeric IDs/errors, and
// library names from loader messages explicitly naming a Samsung camera module.
var cameraInitCode = regexp.MustCompile(`:\s*(-?[0-9]{1,6})(?:[ (]|$)`)
var cameraInitID = regexp.MustCompile(`(?:ID|Device) (-?[0-9]{1,4})\b`)
var cameraInitLibrary = regexp.MustCompile(`library "(lib[A-Za-z0-9@_.+-]{1,96}\.so)"`)

var cameraReady = regexp.MustCompile(`^Camera provider (?:android\.hardware\.camera\.provider\.ICameraProvider/)?internal/0 ready with ([0-9]{1,3}) camera devices$`)

func (e *evidence) cameraInitMessage(tag, msg string, pid uint16) {
	var stage string
	switch tag {
	case "CameraProviderManager":
		if m := cameraReady.FindStringSubmatch(msg); m != nil {
			stage = "internal provider ready devices=" + m[1]
		}
	case "android.hardware.camera.provider-service.samsung":
		if msg == "Camera HAL initialization failed; skipping provider registration." {
			stage = "registration skipped after initialization failure"
		}
	case "CamPrvdr", "CamComm1.0-CamModule":
		for _, known := range []string{"Could not load camera HAL module", "Could not initialize camera HAL module",
			"Could not set camera module callback", "Camera info query failed", "Camera version check failed",
			"has unsupported version combination", "has HAL version", "Vendor tag setup failed", "Invalid camera ID",
			"Invalid physical camera ID"} {
			if strings.Contains(msg, known) {
				stage = known
				if m := cameraInitID.FindStringSubmatch(msg); m != nil {
					stage += " id=" + m[1]
				}
				if m := cameraInitCode.FindStringSubmatch(msg); m != nil {
					stage += " code=" + m[1]
				}
				break
			}
		}
		if strings.HasPrefix(msg, "Loaded \"") && strings.HasSuffix(msg, "\" camera module") {
			stage = "loaded camera module"
		}
	case "HAL", "linker":
		for _, name := range []string{"camera.unihal.default.so", "camera.qcom.so"} {
			if strings.Contains(msg, name) && (strings.Contains(msg, "load: module=") || strings.Contains(msg, "dlopen failed")) {
				stage = "loader failure " + name
				if m := cameraInitLibrary.FindStringSubmatch(msg); m != nil {
					stage += " dependency=" + m[1]
				}
				if strings.Contains(msg, "cannot locate symbol") {
					stage += " unresolved symbol"
				}
				break
			}
		}
	}
	if stage != "" {
		e.add("camera init", "", fmt.Sprintf("PID %d %s", pid, stage))
	}
}
