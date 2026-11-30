// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveRecorderAndExport(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "t630-live")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "version"), []byte(liveMarker), 0600); err != nil {
		t.Fatal(err)
	}
	l := newLiveLog(func(name, value string) bool {
		if len(value) > 178 {
			t.Fatalf("oversized property record")
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value+"!"), 0600); err != nil {
			t.Fatal(err)
		}
		return true
	})
	fixture := `I/T630Watch( 1224): reader-probe
I/SystemServiceManager( 1702): Starting phase 550
I/watchdog( 1702): Blocked in monitor com.android.server.Example on monitor thread (watchdog.monitor) for 63s
W/Watchdog( 1702): *** WATCHDOG KILLING SYSTEM PROCESS: Blocked in handler on main thread (main) for 64s
W/Watchdog( 1702): main annotated stack trace:
W/Watchdog( 1702):     at android.os.BinderProxy.transactNative(Native Method)
W/Watchdog( 1702):     - waiting to lock <PRIVATE_ADDRESS> (a private.Class)
W/Watchdog( 1702): *** GOODBYE!
F/DEBUG   ( 5910): pid: 5032, ppid: 1, tid: 5032, name: private  >>> /vendor/bin/hw/android.hardware.camera.provider-service.samsung <<<
F/DEBUG   ( 5910): backtrace:
F/DEBUG   ( 5910):       #00 pc 0000000000001234  /vendor/lib64/hw/camera.qcom.so (PRIVATE_SYMBOL) (BuildId: abcdef123456)
F/DEBUG   ( 5910):       #01 pc 0000000000004321  /data/PRIVATE_LIB.so
F/DEBUG   ( 5911):       #00 pc 0000000000001111  /vendor/lib64/other.so
`
	if err := streamLive(strings.NewReader(fixture), l); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "camera3"), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	exportLiveCache(&out, root)
	got := out.String()
	for _, s := range []string{"probe seen", "pid=1702 phase=550", "event pid=1702 thread=watchdog.monitor seconds=63", "pid=1702 monitor=com.android.server.Example", "kill pid=1702 thread=main seconds=64", "pid=1702 android.os.BinderProxy.transactNative", "pid=5032 frame=00 camera.qcom.so pc=0000000000001234 id=abcdef123456"} {
		if !strings.Contains(got, s) {
			t.Fatalf("missing %q in %s", s, got)
		}
	}
	for _, s := range []string{"PRIVATE", "other.so", "partial"} {
		if strings.Contains(got, s) {
			t.Fatal(got)
		}
	}
}
