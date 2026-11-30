// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var ownerField = `(unknown|none|other|fallback_home|status_bar|navigation_bar|notification_shade|(org\.lineageos\.setupwizard|com\.android\.(systemui|launcher3|settings)|com\.google\.android\.setupwizard|android)/[A-Za-z0-9_.$]{1,46})`
var uptimeField = `^[0-9]{1,10},`
var sampleOwner = regexp.MustCompile(uptimeField + ownerField + "$")
var samplePower = regexp.MustCompile(uptimeField + `(unknown|Awake|Dreaming|Dozing|Asleep),(unknown|ON|OFF|DOZE|DOZE_SUSPEND|ON_SUSPEND|VR|UNKNOWN)$`)
var sampleServices = regexp.MustCompile(uptimeField + `[01](,[RSXTU]){3}(,[0-9]{1,8}){4}$`)

func readSample(path string) string { return readBounded(path, 91) }

func readBounded(path string, limit int64) string {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "missing"
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil || !s.Mode().IsRegular() || s.Size() > limit {
		return "invalid"
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return "invalid"
	}
	return string(data)
}

func startupSamples(w io.Writer, cache string) int {
	if packageName == installPackage {
		for _, name := range []string{"last_log", "last_log.1", "last_log.2", "last_install"} {
			readInstallLog(w, filepath.Join(cache, "recovery", name))
		}
	}
	if liveDetails() {
		exportLiveCache(w, cache)
	}
	dir := filepath.Join(cache, "t630-screen")
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || readSample(filepath.Join(dir, "version")) != "r4-ui-1" {
		fmt.Fprintln(w, "Recorder marker unavailable.")
		return 0
	}
	fmt.Fprintln(w, "r4-ui-1 recorder started. Each record begins with Android uptime in seconds.")
	fmt.Fprintln(w, "services = uptime,boot_complete,surfaceflinger,zygote,bootanim,system_server_pid,SystemUI_pid,SetupWizard_pid,launcher_pid")
	fmt.Fprintln(w, "R running, S stopped, X restarting, T stopping, U unknown. PID 0 means no visible process.")
	fmt.Fprintln(w, "focus = focused window; app = focused application; power = uptime,wakefulness,built-in screen state")
	valid := 0
	for i := 0; i < 7; i++ {
		for _, field := range []struct {
			name    string
			pattern *regexp.Regexp
		}{{"services", sampleServices}, {"focus", sampleOwner}, {"app", sampleOwner}, {"power", samplePower}} {
			value := readSample(filepath.Join(dir, fmt.Sprintf("%s%d", field.name, i)))
			switch {
			case field.pattern.MatchString(value):
				valid++
			case value != "missing" && value != "pending":
				value = "invalid"
			}
			fmt.Fprintf(w, "sample %d %s %s\n", i, field.name, value)
		}
	}
	return valid
}

func exportStartup(w io.Writer, mounts string) (int, error) {
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) >= 4 && f[1] == "/cache" {
			if f[2] != "ext4" {
				return 0, fmt.Errorf("unexpected /cache filesystem")
			}
			return startupSamples(w, "/cache"), nil
		}
	}
	dir, err := os.MkdirTemp("/tmp", "t630-cache-")
	if err != nil {
		return 0, err
	}
	defer os.Remove(dir)
	const flags = syscall.MS_RDONLY | syscall.MS_NODEV | syscall.MS_NOSUID | syscall.MS_NOEXEC
	if err := syscall.Mount("/dev/block/bootdevice/by-name/cache", dir, "ext4", flags, "noload"); err != nil {
		return 0, fmt.Errorf("read-only cache mount: %w", err)
	}
	n := startupSamples(w, dir)
	return n, syscall.Unmount(dir, 0)
}

// Compare the embedded system vbmeta to each archived block OTA. This is a
// build identifier. A full filesystem integrity check would need every block.
func vbmetaDigest(r io.ReaderAt, size int64) string {
	const footerSize = 64
	if size < footerSize {
		return "unrecognized"
	}
	var footer [footerSize]byte
	if _, err := r.ReadAt(footer[:], size-footerSize); err != nil {
		return "unreadable"
	}
	if string(footer[:4]) != "AVBf" || binary.BigEndian.Uint32(footer[4:8]) != 1 {
		return "unrecognized"
	}
	offset := binary.BigEndian.Uint64(footer[20:28])
	n := binary.BigEndian.Uint64(footer[28:36])
	end := uint64(size - footerSize)
	if n < 256 || n > 65536 || offset > end || n > end-offset {
		return "unrecognized"
	}
	data := make([]byte, n)
	if _, err := r.ReadAt(data, int64(offset)); err != nil {
		return "unreadable"
	}
	if string(data[:4]) != "AVB0" {
		return "unrecognized"
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func systemMetadata(r io.ReaderAt, size int64) string {
	switch digest := vbmetaDigest(r, size); digest {
	case "unrecognized", "unreadable":
		return digest
	case "68993f4d2905570cf05a27aed39b6cffb9f236c9048d10578b37eb27b79db333":
		return "r4"
	case "01e90ba4b9cd583048d6f8c183b1c8f30ca419afd7707021e5d2b1decee2066a":
		return "r4-ui"
	case "7e7c679ef099272b1b07e4debda09c66dece5e16e1ab28e4524a5750d5bf2051":
		return "r4-watch"
	default:
		return "other build"
	}
}

func installedPartitionMetadata(partition string, identify func(io.ReaderAt, int64) string) string {
	paths := []string{filepath.Join("/dev/block/mapper", partition)}
	devices, _ := filepath.Glob("/sys/class/block/dm-*/dm/name")
	for _, p := range devices {
		name, err := os.ReadFile(p)
		if err == nil && strings.TrimSpace(string(name)) == partition {
			node := filepath.Base(filepath.Dir(filepath.Dir(p)))
			paths = append(paths, filepath.Join("/dev/block", node))
		}
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		size, err := f.Seek(0, io.SeekEnd)
		if err == nil && size >= 64 {
			id := identify(f, size)
			f.Close()
			return id
		}
		f.Close()
	}
	return "unavailable"
}

func exportLiveCache(w io.Writer, cache string) {
	dir := filepath.Join(cache, "t630-live")
	info, err := os.Lstat(dir)
	fmt.Fprintln(w, "Live Android watchdog and camera records")
	if err != nil || !info.IsDir() || readSample(filepath.Join(dir, "version")) != liveMarker {
		fmt.Fprintln(w, "Live recorder marker unavailable.")
		return
	}
	for _, group := range []string{"reader", "probe", "watch", "stack", "camera", "phase"} {
		count, grouped := liveSlots[group]
		if !grouped {
			count = 1
		}
		saved := 0
		for i := 0; i < count; i++ {
			name := group
			if grouped {
				name += fmt.Sprint(i)
			}
			raw := readBounded(filepath.Join(dir, name), 180)
			value, complete := strings.CutSuffix(raw, "!")
			if complete && liveValue.MatchString(value) {
				fmt.Fprintln(w, "live", name, value)
				saved++
			}
		}
		if saved == 0 {
			fmt.Fprintln(w, "No complete live record for", group)
		}
	}
}
