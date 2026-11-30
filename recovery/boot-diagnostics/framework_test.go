// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestRetainedFrameworkEvidence(t *testing.T) {
	var data []byte
	record := func(id byte, payload []byte) {
		b := make([]byte, 18)
		b[0], b[7] = 'l', id
		binary.LittleEndian.PutUint16(b[1:], uint16(18+len(payload)))
		binary.LittleEndian.PutUint16(b[5:], 1702)
		data = append(append(data, b...), payload...)
	}
	for _, msg := range []string{
		"FallbackHome\x00User not yet unlocked",
		"SystemServiceManager\x00Starting phase 550",
		"libc\x00Fatal signal 11 (SIGSEGV), code 1 (SEGV_MAPERR) in tid 12 (private.thread), pid 95 (unrelated.private.app)",
		"DEBUG\x00pid: 95, tid: 12, name: private.thread  >>> unrelated.private.app <<<",
		"Zygote\x00Process 1702 exited due to signal 9 (Killed)",
		"Zygote\x00Exit zygote because system server (pid 1702) has terminated",
	} {
		record(4, []byte("\x06"+msg+"\x00"))
	}
	subject := "Blocked in monitor com.android.server.Example on foreground thread (android.fg) for 61s; private payload"
	payload := binary.LittleEndian.AppendUint32(nil, 2802)
	payload = binary.LittleEndian.AppendUint32(append(payload, 2), uint32(len(subject)))
	record(2, append(payload, subject...))
	state := []byte{3, 2, 0, 0, 0, 0, 0, 0, 3, 0, 0, 0}
	record(2, append(binary.LittleEndian.AppendUint32(nil, 30051), state...))
	e := evidence{frameworkDetail: true}
	e.pmsg(data)
	e.kernelFramework("[ 249.75] sysrq: Show Blocked State")
	got := strings.Join(e.lines(), "\n")
	for _, want := range []string{"user 0 | unlocked", "waiting for user unlock", "PID 1702 starting 550",
		"PID 95 other signal 11", "tombstone | PID 95 other", "PID 1702 terminated", "PID 1702 signal 9",
		"system_server watchdog event", "com.android.server.Example", "android.fg blocked 61s", "249.75 Show Blocked State"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(got, "private") {
		t.Fatalf("raw payload in filtered events: %s", got)
	}
	state[3] = 1
	if e.frameworkEvent(30051, state) || e.frameworkEvent(2802, []byte{2, 255, 0, 0, 0}) || e.frameworkEvent(30071, []byte{0, 7, 0, 0, 0}) {
		t.Fatal("accepted other user or malformed event")
	}
}

func TestCameraInitStages(t *testing.T) {
	var e evidence
	e.cameraInitMessage("CamPrvdr", "initCamera: Camera info query failed!", 502)
	e.cameraInitMessage("CamPrvdr", "initCamera: Camera info query failed for ID 54: -22", 503)
	e.cameraInitMessage("HAL", "load: module=/vendor/lib64/hw/camera.qcom.so\ndlopen failed: library \"libcamera_missing.so\" not found by /data/private", 504)
	e.cameraInitMessage("Other", "Could not load camera HAL module: -14", 505)
	e.cameraInitMessage("CamPrvdr", "Loaded \"private label\" camera module", 506)
	e.cameraInitMessage("CameraProviderManager", "Camera provider android.hardware.camera.provider.ICameraProvider/internal/0 ready with 2 camera devices", 507)
	e.cameraInitMessage("CameraProviderManager", "Camera provider external/private ready with 3 camera devices", 508)
	e.cameraInitMessage("android.hardware.camera.provider-service.samsung", "Camera HAL initialization failed; skipping provider registration.", 509)
	text := strings.Join(e.lines(), "\n")
	for _, want := range []string{"PID 507 internal provider ready devices=2", "PID 509 registration skipped after initialization failure", "PID 502 Camera info query failed", "PID 503 Camera info query failed id=54 code=-22", "PID 504 loader failure camera.qcom.so dependency=libcamera_missing.so", "PID 506 loaded camera module"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s in %s", want, text)
		}
	}
	for _, raw := range []string{"/data", "private", "PID 505"} {
		if strings.Contains(text, raw) {
			t.Fatal(text)
		}
	}
}
