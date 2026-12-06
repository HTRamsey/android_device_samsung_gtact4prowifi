// SPDX-License-Identifier: Apache-2.0
// A non-A/B Lineage Recovery update-binary. All persistent input is opened read-only.
package main

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var packageName = "SM-T630-r4-boot-report.zip"

const watchdogTimerPackage = "SM-T630-read-watchdog-timer.zip"

const cameraInitPackage = "05-T630-CAMERA-INIT.zip"
const cameraResultPackage = "06-T630-CAMERA-RESULT.zip"
const displayPackage = "07-T630-LIVEDISPLAY.zip"

func cameraDetails() bool {
	return packageName == cameraInitPackage || packageName == cameraResultPackage || packageName == displayPackage
}

const frameworkPackage = "01-T630-READ-FRAMEWORK.zip"

const watchdogPackage = "02-T630-READ-WATCHDOG.zip"

var bootDigest, bootBytes string // Set by the packager from the signed r4 installer.
var cardPath = regexp.MustCompile(`^/storage/[[:xdigit:]]{4}-[[:xdigit:]]{4}$`)
var reasonToken = regexp.MustCompile(`^[a-zA-Z0-9,_.-]{1,80}$`)

func liveDetails() bool {
	return packageName == livePackage || packageName == installPackage || cameraDetails()
}

func getprop(name string) string {
	out, err := exec.Command("/system/bin/getprop", name).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func installedBoot(path string) string {
	size, err := strconv.ParseInt(bootBytes, 10, 64)
	if err != nil || size < 4096 || size > 256<<20 || len(bootDigest) != 64 {
		return "reference unavailable"
	}
	f, err := os.Open(path)
	if err != nil {
		return "unreadable"
	}
	defer f.Close()
	hash := sha256.New()
	if _, err = io.CopyN(hash, f, size); err != nil {
		return "short or unreadable"
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) == bootDigest {
		return "matches reference installer boot image"
	}
	return "differs from reference installer boot image"
}

func cardFor(mounts, selected string) (string, error) {
	var candidates []string
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 || !cardPath.MatchString(f[1]) {
			continue
		}
		switch f[2] {
		case "vfat", "exfat", "sdfat", "msdos":
		default:
			continue
		}
		file := filepath.Join(f[1], packageName)
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if file == selected {
			return f[1], nil
		}
		candidates = append(candidates, f[1])
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	return "", errors.New("could not identify a single mounted microSD containing " + packageName)
}

func collectFile(path string) ([]string, []string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return []string{"Unreadable or absent."}, nil, false
	}
	defer f.Close()
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return []string{"Read failed."}, nil, false
	}
	meta := []string{fmt.Sprintf("Read %d bytes.", min(len(data), limit))}
	// The SM-T630 pstore backend uses raw DEFLATE. Recovery exposes the
	// .enc.z suffix when the kernel leaves a dmesg record compressed.
	if name := filepath.Base(path); strings.HasPrefix(name, "dmesg-ramoops-") && strings.HasSuffix(name, ".enc.z") {
		if len(data) > limit {
			return append(meta, "Compressed dmesg exceeds the input limit."), nil, false
		}
		decoder := flate.NewReader(bytes.NewReader(data))
		data, err = io.ReadAll(io.LimitReader(decoder, limit+1))
		decoder.Close()
		if err != nil {
			return append(meta, "Could not decode the compressed dmesg record."), nil, false
		}
		if len(data) > limit {
			return append(meta, "Expanded dmesg exceeds the input limit."), nil, false
		}
		meta = append(meta, fmt.Sprintf("Decoded %d bytes of kernel log.", len(data)))
	}
	if len(data) > limit {
		data = data[:limit]
		meta = append(meta, "Input limit reached; later records may be missing.")
	}
	if packageName == watchdogTimerPackage {
		records, timer := watchdogTimerRecords(data)
		var hints []string
		if timer != "" {
			hints = append(hints, timer)
		}
		return append(meta, records...), hints, len(records) != 0
	}
	e := evidence{frameworkDetail: packageName == frameworkPackage || packageName == watchdogPackage || liveDetails(), cameraDetail: packageName == watchdogPackage || liveDetails()}
	if filepath.Base(path) == "last_install" {
		fields := bytes.SplitN(data, []byte{'\n'}, 3)
		if len(fields) >= 2 {
			ident := "other package"
			switch filepath.Base(string(fields[0])) {
			case "lineage-24.0-20261127-UNOFFICIAL-gtact4prowifi-r4.zip":
				ident = "r4 installer"
			case "lineage-24.0-20261127-UNOFFICIAL-gtact4prowifi-r4-watch.zip":
				ident = "r4-watch installer"
			case "lineage-24.0-20261127-UNOFFICIAL-gtact4prowifi-r4-ui.zip":
				ident = "r4-ui installer"
			case packageName:
				ident = "this diagnostic"
			}
			switch string(bytes.TrimSpace(fields[1])) {
			case "1":
				e.add("installer", "", ident+" succeeded")
			case "0":
				e.add("installer", "", ident+" failed")
			}
		}
	}
	isPmsg := strings.Contains(filepath.Base(path), "pmsg-")
	isKernel := filepath.Base(path) == "last_kmsg" || strings.HasPrefix(filepath.Base(path), "console-ramoops") || strings.HasPrefix(filepath.Base(path), "dmesg-ramoops")
	if isPmsg {
		n := e.pmsg(data)
		meta = append(meta, fmt.Sprintf("Decoded %d supported Android records.", n))
		if n == 0 { // Samsung kernels may already have rendered pmsg to text.
			data = bytes.ReplaceAll(data, []byte{0}, []byte{' '})
		} else {
			data = nil
		}
	}
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte{'\n'})
		data = rest
		if len(line) <= 16384 {
			if isKernel {
				e.kernelLine(string(line))
				if e.frameworkDetail {
					e.kernelFramework(string(line))
				}
			}
			e.line(string(line))
		}
	}
	var hints []string
	for _, kind := range []string{"reboot", "crash", "storage", "error", "framework"} {
		if group := e.events[kind]; group != nil {
			hints = append(hints, group.first[0].text)
			if len(hints) == 2 {
				break
			}
		}
	}
	if isPmsg && cameraDetails() && e.events["camera init"] == nil {
		meta = append(meta, "No recognized camera initialization record in this saved log.")
	}
	return append(meta, e.lines()...), hints, e.n > 0
}

func save(card string, report []byte) (string, error) {
	// mkdir reserves an attempt on FAT and exFAT without symlinks or hardlinks.
	for index := 1; index <= 9999; index++ {
		dir := filepath.Join(card, fmt.Sprintf("SM-T630-boot-%03d", index))
		if err := os.Mkdir(dir, 0700); errors.Is(err, os.ErrExist) {
			continue
		} else if err != nil {
			return "", err
		}
		tmp := filepath.Join(dir, "report.partial")
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return "", err
		}
		if _, err = f.Write(report); err == nil {
			err = f.Sync()
		}
		cerr := f.Close()
		if err != nil {
			return "", err
		}
		if cerr != nil {
			return "", cerr
		}
		if err = os.Rename(tmp, filepath.Join(dir, "report.txt")); err != nil {
			return "", err
		}
		// Persist directory entries on the card before the recovery menu returns.
		for _, node := range []string{dir, card} {
			d, err := os.Open(node)
			if err != nil {
				return "", err
			}
			err = d.Sync()
			d.Close()
			if err != nil {
				return "", err
			}
		}
		return filepath.Base(dir) + "/report.txt", nil
	}
	return "", errors.New("no unused report directory")
}

func run(ui io.Writer, selected string) error {
	say := func(msg string) { fmt.Fprintln(ui, "ui_print "+msg) }
	if getprop("ro.product.device") != "gtact4prowifi" {
		return errors.New("device check failed; requires gtact4prowifi recovery")
	}
	say("Collecting previous boot evidence for SM-T630")
	var b strings.Builder
	fmt.Fprintln(&b, "SM-T630 first-boot evidence, format 3")
	if packageName != watchdogTimerPackage {
		fmt.Fprintln(&b, "Installed boot partition:", installedBoot("/dev/block/by-name/boot"))
	}
	if r := getprop("ro.boot.bootreason"); reasonToken.MatchString(r) {
		fmt.Fprintln(&b, "Bootloader reason for the current recovery boot:", r)
	}
	fmt.Fprintln(&b, "Each log is separate. Samsung last_kmsg may include several boots. Missing milestones do not prove failure.")
	var hints []string
	found := false
	sources := []string{"/sys/fs/pstore/console-ramoops*", "/sys/fs/pstore/dmesg-ramoops*"}
	if packageName == watchdogTimerPackage {
		sources = append(sources, "/proc/last_kmsg")
	} else {
		const resetInfo = "/sys/class/sec/sec_hw_param/extra_info"
		if raw, err := os.ReadFile(resetInfo); err == nil {
			fmt.Fprintln(&b, "\nSource:", resetInfo, "(may describe an older reset)")
			for _, line := range samsungReset(raw) {
				fmt.Fprintln(&b, line)
			}
		}
		sources = append(sources, "/sys/fs/pstore/pmsg-ramoops*", "/proc/last_kmsg", "/cache/recovery/last_install")
	}
	for _, pattern := range sources {
		paths, _ := filepath.Glob(pattern)
		if len(paths) == 0 {
			fmt.Fprintln(&b, "\nUnavailable:", pattern)
			continue
		}
		for _, p := range paths {
			lines, quick, any := collectFile(p)
			fmt.Fprintln(&b, "\nSource:", p)
			for _, line := range lines {
				fmt.Fprintln(&b, line)
			}
			if p != "/cache/recovery/last_install" {
				found = found || any
				if len(hints) == 0 {
					hints = quick
				}
			}
		}
	}
	if !found {
		say("No recognized previous-boot events. The report lists which sources were available.")
	}
	for _, h := range hints {
		say(h)
	}
	mounts, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return err
	}
	identify := packageName == "00-T630-READ-STARTUP.zip" || packageName == frameworkPackage || packageName == watchdogPackage || liveDetails()
	if packageName == installPackage {
		exportInstall(&b, say)
	}
	if identify {
		line := "System metadata: " + installedPartitionMetadata("system", systemMetadata)
		fmt.Fprintln(&b, line)
		say(line)
	}
	if packageName == displayPackage {
		writeDisplayNodes(&b, "/sys/class")
	}
	if packageName == cameraResultPackage || packageName == displayPackage {
		line := "Vendor metadata SHA256: " + installedPartitionMetadata("vendor", vbmetaDigest)
		fmt.Fprintln(&b, line)
		say(line)
	}
	if identify || packageName == "SM-T630-r4-startup-report.zip" {
		fmt.Fprintln(&b, "\nAndroid startup snapshots")
		n, readErr := exportStartup(&b, string(mounts))
		if readErr != nil {
			fmt.Fprintln(&b, readErr)
		}
		say(fmt.Sprintf("Captured %d of 28 startup fields", n))
	}
	if packageName == watchdogPackage {
		fmt.Fprintln(&b, "\nAndroid saved watchdog records (may span boots)")
		status := exportWatchdogs(&b, "/data")
		fmt.Fprintln(&b, status)
		say(status)
	}
	card, err := cardFor(string(mounts), selected)
	if err != nil {
		return err
	}
	fmt.Fprintln(&b, "\nEnd of report.")
	location, err := save(card, []byte(b.String()))
	if err != nil {
		return err
	}
	say("Saved " + location)
	return nil
}

func main() {
	if len(os.Args) < 4 || os.Args[1] != "3" {
		os.Exit(2)
	}
	fd, err := strconv.Atoi(os.Args[2])
	if err != nil || fd < 0 {
		os.Exit(2)
	}
	ui := os.NewFile(uintptr(fd), "recovery UI")
	if ui == nil {
		os.Exit(2)
	}
	if err := run(ui, os.Args[3]); err != nil {
		fmt.Fprintln(ui, "ui_print Diagnostic failed:", err)
		os.Exit(1)
	}
}
