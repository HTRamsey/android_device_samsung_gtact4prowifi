// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWatchdogPetSnapshot(t *testing.T) {
	const header = "<6>[ 192.650542] qcom-wdt: bark snapshot ns: "
	const fields = "pet=192000000000 fired=191900000000 started=191930000000 ping=1 pending=05 freeze=0"
	kmsg := filepath.Join(t.TempDir(), "console-ramoops-0")
	for _, tc := range []struct {
		fields string
		valid  bool
	}{
		{fields, true},
		{strings.ReplaceAll(fields, "pending=05", "pending=0"), true},
		{strings.ReplaceAll(fields, "pending=05", "pending=1,00000005"), true},
		{strings.ReplaceAll(fields, "pending=05", "pending=oops"), false},
		{fields + " unrelated-content", false},
	} {
		if err := os.WriteFile(kmsg, []byte(header+tc.fields+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		lines, _, _ := collectFile(kmsg)
		want := "watchdog pet (ns) | 192.650542 " + tc.fields
		got := strings.Join(lines, "\n")
		if strings.Contains(got, "watchdog pet (ns) |") != tc.valid ||
			(tc.valid && !strings.Contains(got, want)) || strings.Contains(got, "unrelated-content") {
			t.Errorf("unexpected report for %q: %s", tc.fields, got)
		}
	}
}

func TestRPMhTimeoutRecords(t *testing.T) {
	lines := []string{
		"RSC:apps_rsc",
		"Request: tcs-in-use:YES active_tcs=YES(2) state=2 wait_for_compl=0]",
		"TCS=0 [ctrlr-sts:IDLE amc-mode:0x1010000 irq-sts:COMPLETED irq-enabled:1]",
		"CMD=1 [addr=0x50004 data=0x628a9fb9 hdr=0x10108 sts=0x10101 enabled=1]",
		"HW IRQ 37: pending=0 active=-22 masked=0 affinity=0 online=0-7",
		"HW IRQ 37: pending=1 active=0 masked=1 affinity= online=0,4-7",
		"Software completion done=0",
		"Requested responses outstanding: accelerator mask=0x20 { BUS }",
	}
	var e evidence
	for _, line := range lines {
		e.kernelLine("[ 13.280104] qcom_rpmh " + line)
	}
	e.kernelLine("[ 13.280113] qcom_rpmh Software completion done=1 unrelated field")
	e.kernelLine("[ 13.280119] unrelated driver: Software completion done=1")
	got := e.lines()
	if len(got) != len(lines) {
		t.Fatalf("unexpected records %v", got)
	}
	for i, line := range lines {
		if got[i] != "RPMh | 13.280104 "+line {
			t.Errorf("unexpected record %q", got[i])
		}
	}
}

func TestEvents(t *testing.T) {
	var e evidence
	for _, line := range []string{
		"[ 4.20000] NetBpfLoad: libbpf: map 'blocked_ports_map': failed to create: Invalid argument(-22)",
		"[ 24.10000] init: Service 'bpfloader' (pid 111) exited with status 38 waiting took 20 seconds",
		"init: Reboot start, reason: reboot,bpfloader-failed, reboot_target: bpfloader-failed",
		"vdc: Command: cryptfs init_user0 Failed: Status(-8, EX_SERVICE_SPECIFIC)",
		"avc: denied { open } for path=/data/secret scontext=u:r:netd:s0 tcontext=u:object_r:fs_bpf:s0 tclass=file permissive=0",
		"Kernel panic - not syncing: redacted payload",
		"Call trace:", "  vfs_read+0x20/0x100 [module_a]", "user unrelated redacted payload",
		"AndroidRuntime: java.lang.IllegalStateException: redacted payload",
	} {
		e.line(line)
	}
	got := strings.Join(e.lines(), "\n")
	for _, want := range []string{"map=blocked_ports_map code=-22", "bpfloader exited with status 38", "reboot,bpfloader-failed", "init_user0 failure -8", "netd -> fs_bpf : file { open } permissive=0", "vfs_read+0x20/0x100 module_a", "java.lang.IllegalStateException"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, omit := range []string{"/data/secret", "redacted payload"} {
		if strings.Contains(got, omit) {
			t.Fatalf("unexpected raw content")
		}
	}
}

func TestSamsungResetMessage(t *testing.T) {
	var e evidence
	e.line("sec_debug_user_reset:sec_restore_modem_reset_data() it was not kernel panic/cp crash.")
	if e.events["crash"] != nil {
		t.Fatal("negated Samsung status reported as a panic")
	}
	e.line("Kernel panic - not syncing: Fatal exception")
	if e.events["crash"] == nil {
		t.Fatal("kernel panic missed")
	}
}

func TestFaultOrigin(t *testing.T) {
	var e evidence
	record := func(cpu int, line string) {
		s := fmt.Sprintf("[ 131.219946]I[%d:      test-task:  123] %s", cpu, line)
		e.kernelLine(s)
		e.line(s)
	}
	record(1, "Unable to handle kernel NULL pointer dereference at virtual address deadbeef")
	record(1, "ESR = 0x96000004")
	record(1, "Internal error: Oops: 96000004 [#1] PREEMPT SMP")
	record(2, "pc : other_cpu+0x10/0x20")
	record(1, "CPU: 1 PID: 123 Comm: private-task-name")
	record(1, "pc : fault_site+0x28/0xa0 [driver]")
	record(1, "lr : caller+0xc/0x28")
	record(1, "Call trace:")
	record(1, " caller+0xc/0x28")
	record(1, "Kernel panic - not syncing: Fatal exception")
	for i := 0; i < 220; i++ {
		record(3, fmt.Sprintf("pc : cpu_stop+0x%x/0x400", i))
	}
	got := strings.Join(e.lines(), "\n")
	for _, s := range []string{"ARM64 fault | 131.219946 NULL pointer dereference", "fault task | CPU 1 PID 123", "fault ESR | 0x96000004", "fault PC | fault_site+0x28/0xa0 driver", "fault LR | caller+0xc/0x28", "fault stack | caller+0xc/0x28"} {
		if !strings.Contains(got, s) {
			t.Error("missing", s)
		}
	}
	for _, s := range []string{"fault PC | other_cpu", "fault stack | cpu_stop", "deadbeef", "private-task-name"} {
		if strings.Contains(got, s) {
			t.Error("unexpected", s)
		}
	}
	if len(e.faults) != 1 {
		t.Fatal("split one fault into multiple records")
	}
}

func TestFrameworkEvidence(t *testing.T) {
	var e evidence
	e.line("Watchdog: *** WATCHDOG KILLING SYSTEM PROCESS: private text")
	e.line("AndroidRuntime: *** FATAL EXCEPTION IN SYSTEM PROCESS: private text")
	e.line("AndroidRuntime:   at com.android.server.Example.run(Example.java:24) private text")
	got := strings.Join(e.lines(), "\n")
	if !strings.Contains(got, "Watchdog killing system process") || !strings.Contains(got, "Fatal exception in system process") || !strings.Contains(got, "framework stack | com.android.server.Example.run") || strings.Contains(got, "private text") {
		t.Fatal(got)
	}
}

func TestSamsungResetFields(t *testing.T) {
	fields := samsungReset([]byte(`"CPU":"2","KTIME":"131.236873","ESR":"96000004","PC":"driver+0x10/0x80","LR":"0000deadbeef","PANIC":"private","STACK":"func+0x1/0x20 : handler+0x4/0x10"`))
	got := strings.Join(fields, "\n")
	if len(fields) != 6 || !strings.Contains(got, "Samsung reset PC | driver+0x10/0x80") || strings.Contains(got, "private") || strings.Contains(got, "deadbeef") {
		t.Fatal(got)
	}
}
func TestPmsg(t *testing.T) {
	record := func(id byte, payload []byte) []byte {
		out := make([]byte, 18+len(payload))
		out[0] = 'l'
		binary.LittleEndian.PutUint16(out[1:], uint16(len(out)))
		out[7] = id
		copy(out[18:], payload)
		return out
	}
	clock := make([]byte, 13)
	binary.LittleEndian.PutUint32(clock, 3040)
	clock[4] = 1
	binary.LittleEndian.PutUint64(clock[5:], 3775)
	data := bytes.Join([][]byte{[]byte("truncated prefix"), record(2, clock), record(4, []byte("\x06AndroidRuntime\x00java.lang.IllegalStateException: private text\x00")), []byte("l\xff\xff")}, nil)
	var e evidence
	if e.pmsg(data) != 2 {
		t.Fatal("record count")
	}
	s := strings.Join(e.lines(), "\n")
	if !strings.Contains(s, "boot_progress_ams_ready 3775 ms") || !strings.Contains(s, "java.lang.IllegalStateException") || strings.Contains(s, "private text") {
		t.Fatal(s)
	}
}

func TestRetentionAndSaving(t *testing.T) {
	var e evidence
	for i := 0; i < 150; i++ {
		e.add("example", "", fmt.Sprint(i))
	}
	got := strings.Join(e.lines(), "\n")
	if !strings.Contains(got, "example | 0\n") || !strings.Contains(got, "example | 149\n") || !strings.Contains(got, "omitted") {
		t.Fatal(got)
	}
	card := t.TempDir()
	for _, text := range []string{"first", "second"} {
		name, err := save(card, []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(card, name))
		if err != nil || string(data) != text {
			t.Fatalf("saved %q: %s, %v", name, data, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(card, "SM-T630-boot-001/report.txt"))
	if err != nil || string(data) != "first" {
		t.Fatal("first report overwritten")
	}
}

func TestInstalledImage(t *testing.T) {
	file := filepath.Join(t.TempDir(), "boot")
	buf := make([]byte, 4096)
	bootBytes = "4096"
	bootDigest = fmt.Sprintf("%x", sha256.Sum256(buf))
	if err := os.WriteFile(file, buf, 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(installedBoot(file), "matches") {
		t.Fatal("match missed")
	}
	buf[0] = 1
	os.WriteFile(file, buf, 0600)
	if !strings.HasPrefix(installedBoot(file), "differs") {
		t.Fatal("mismatch missed")
	}
	os.Truncate(file, 1)
	if !strings.HasPrefix(installedBoot(file), "short") {
		t.Fatal("short read missed")
	}
}
