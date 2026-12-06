// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWatchdogTimerReport(t *testing.T) {
	const timer = "Watchdog pet_timer on cpu 2, expires = 0xffffaa11, jiffies = 0xffffac01"
	const header = "<6>[   50.411048]I[0:     private-task:    0] qcom-wdt: "
	const snapshot = "bark snapshot ns: pet=38368274074 fired=38368102824 started=38368171001 ping=1 pending=00 freeze=0"
	data := strings.Join([]string{
		"[ 0.000000] Linux version 5.4.302-qgki (private-host)",
		header + snapshot, header + timer, header + "failed to stop secondary CPUs 0,2",
		header + timer + " private-text", header + strings.Replace(timer, "cpu 2", "cpu 8", 1),
		header + "user-provided private-text",
	}, "\n")
	rows, hint := watchdogTimerRecords([]byte(data))
	if len(rows) != 4 || hint != "50.411048 "+timer || rows[1] != "50.411048 "+snapshot ||
		rows[2] != hint || rows[3] != "50.411048 failed to stop secondary CPUs 0,2" ||
		strings.Contains(strings.Join(rows, "\n"), "private") {
		t.Fatalf("unexpected records %v or hint %q", rows, hint)
	}
	rows, hint = watchdogTimerRecords([]byte(data + "\n[ 0.000000] Linux version 5.4.302-qgki"))
	if len(rows) != 5 || hint != "" {
		t.Fatalf("stale timer across boots: %v, hint %q", rows, hint)
	}
	missing := strings.Replace(timer, "cpu 2", "cpu -1", 1)
	rows, hint = watchdogTimerRecords([]byte(header + missing))
	if len(rows) != 1 || hint != "50.411048 "+missing {
		t.Fatalf("kernel timer search result missing: %v", rows)
	}
}

func TestCompressedWatchdogTimer(t *testing.T) {
	prev := packageName
	packageName = watchdogTimerPackage
	t.Cleanup(func() { packageName = prev })
	dir := t.TempDir()
	path := filepath.Join(dir, "dmesg-ramoops-0.enc.z")
	const timer = "Watchdog pet_timer on cpu -1, expires = 0x1234, jiffies = 0x5678"
	var encoded bytes.Buffer
	z, err := flate.NewWriter(&encoded, flate.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	// Linux appends ECC notices outside the compressed record.
	_, _ = io.WriteString(z, "[ 50.41105] private-name: "+timer+"\n")
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	encoded.WriteString("ECC: private-trailer")
	if err := os.WriteFile(path, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	rows, _, ok := collectFile(path)
	if !ok || !strings.Contains(strings.Join(rows, "\n"), timer) || strings.Contains(strings.Join(rows, "\n"), "private") {
		t.Fatalf("unexpected decompression result %v", rows)
	}
	if err := os.WriteFile(path, []byte{0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	rows, _, ok = collectFile(path)
	if ok || !strings.Contains(strings.Join(rows, "\n"), "Could not decode") {
		t.Fatalf("corrupt DEFLATE result %v", rows)
	}
	encoded.Reset()
	z.Reset(&encoded)
	if _, err := z.Write(bytes.Repeat([]byte{'x'}, (8<<20)+1)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	rows, _, ok = collectFile(path)
	if ok || !strings.Contains(strings.Join(rows, "\n"), "Expanded dmesg exceeds") {
		t.Fatalf("oversized expansion result %v", rows)
	}
}

func lengthField(number byte, data []byte) []byte {
	return append(binary.AppendUvarint([]byte{number<<3 | 2}, uint64(len(data))), data...)
}

func TestSavedWatchdogs(t *testing.T) {
	subject := []byte("Blocked in monitor com.android.server.Watchdog$BinderThreadMonitor on monitor thread (watchdog.monitor) for 64s, Blocked in handler on Example (Example) for 63s")
	full := lengthField(2, append(lengthField(1, subject), lengthField(2, []byte("private-uuid"))...))
	anr := lengthField(4, lengthField(1, subject))
	events := append(lengthField(1, append([]byte{8, 91}, full...)), lengthField(1, anr)...)
	events = append(events, lengthField(1, append(append([]byte{}, full...), anr...))...)
	events = append(events, lengthField(1, lengthField(3, lengthField(1, []byte("private subject"))))...)
	records, err := savedWatchdogs(events)
	want := "full watchdog | watchdog.monitor blocked 64s in com.android.server.Watchdog$BinderThreadMonitor, Example blocked 63s\npre watchdog | no recognized checker"
	if err != nil || strings.Join(records, "\n") != want {
		t.Fatalf("records %q, error %v", records, err)
	}
	for _, bad := range [][]byte{{0}, {0x0a, 0x7f}, {0x0a, 1, 0xff}, {0x0a, 3, 0x12, 2, 0x0a}, {0x0a, 3, 0x12, 1, 0x80}} {
		if records, err := savedWatchdogs(append(append([]byte{}, events...), bad...)); err == nil || len(records) != 0 {
			t.Errorf("accepted corrupt protobuf: %x", bad)
		}
	}
	d := t.TempDir()
	if status := exportWatchdogs(io.Discard, d); !strings.Contains(status, "unavailable") {
		t.Fatal(status)
	}
	entry := filepath.Join(d, "misc", "critical-events")
	if err := os.MkdirAll(entry, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entry, "critical_event_log.pb"), events, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if status := exportWatchdogs(&out, d); !strings.HasSuffix(status, ": 2") || out.String() != want+"\n" {
		t.Fatal(status, out.String())
	}
	link := filepath.Join(t.TempDir(), "data")
	if err := os.Symlink(d, link); err != nil {
		t.Fatal(err)
	}
	if status := exportWatchdogs(io.Discard, link); !strings.Contains(status, "unavailable") {
		t.Fatal(status)
	}
}

func TestCameraFrameAttribution(t *testing.T) {
	e := evidence{}
	header := "pid: 100, ppid: 1, tid: 101, name: private  >>> /vendor/bin/hw/android.hardware.camera.provider-service.samsung <<<"
	frame := "#00 pc 0000000000012345  /vendor/lib64/unihal_main@2.15.so (private_symbol+186) (BuildId: 1234abcd)"
	e.cameraLine(2, header)
	e.cameraLine(2, "backtrace:")
	e.cameraLine(9, frame)
	e.cameraLine(2, frame)
	e.cameraLine(2, "#01 pc 0000000000012345  /data/private_file.so (BuildId: 1234abcd)")
	e.cameraLine(2, "--- --- ---")
	e.cameraLine(2, "backtrace:")
	e.cameraLine(2, frame)
	e.cameraLine(1, strings.ReplaceAll(header, "/vendor/bin/hw/android.hardware.camera.provider-service.samsung", "unrelated"))
	e.cameraLine(1, "backtrace:")
	e.cameraLine(1, frame)
	got := strings.Join(e.lines(), "\n")
	if got != "camera frame | PID 100 #00 /vendor/lib64/unihal_main@2.15.so relative pc 0000000000012345 build ID 1234abcd" {
		t.Fatal(got)
	}
}
