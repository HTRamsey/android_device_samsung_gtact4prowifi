// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const installPackage = "04-T630-CHECK-INSTALL.zip"

func region(r io.ReaderAt, offset int64, size int) ([]byte, error) {
	data := make([]byte, size)
	_, err := r.ReadAt(data, offset)
	return data, err
}

func signedField(data []byte, index int) bool {
	ref := bytes.Clone(data[index : index+32])
	copyData := bytes.Clone(data)
	clear(copyData[index : index+32])
	digest := sha256.Sum256(copyData)
	return bytes.Equal(ref, digest[:])
}

var le = binary.LittleEndian

type systemExtent struct {
	size, physical int64 // physical = -1 for an explicitly zero-filled extent
}

type superSystem struct {
	device  io.ReaderAt
	extents []systemExtent
	size    int64
}

func (s superSystem) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("negative image offset")
	}
	done := 0
	for _, e := range s.extents {
		if off >= e.size {
			off -= e.size
			continue
		}
		count := min(int64(len(p)-done), e.size-off)
		out := p[done : done+int(count)]
		if e.physical < 0 {
			clear(out)
		} else {
			n, err := s.device.ReadAt(out, e.physical+off)
			if err != nil {
				return done + n, err
			}
		}
		done += len(out)
		if done == len(p) {
			return done, nil
		}
		off = 0
	}
	return done, io.EOF
}

// Slot zero is the active slot on this non-A/B device. Field offsets follow
// system/fs/fs_mgr/liblp/include/liblp/metadata_format.h.
func metadataTable(header, tables []byte, field, width int) ([]byte, bool) {
	start := uint64(le.Uint32(header[field:]))
	count := uint64(le.Uint32(header[field+4:]))
	end := start + count*uint64(width)
	if le.Uint32(header[field+8:]) != uint32(width) || end > uint64(len(tables)) {
		return nil, false
	}
	return tables[start:end], true
}

func superGeometry(r io.ReaderAt, offset int64) (uint32, uint32, bool) {
	g, err := region(r, offset, 52)
	if err != nil || le.Uint32(g) != 0x616c4467 || le.Uint32(g[4:]) != 52 || !signedField(g, 8) {
		return 0, 0, false
	}
	maxSize, slots := le.Uint32(g[40:]), le.Uint32(g[44:])
	return maxSize, slots, maxSize >= 512 && maxSize <= 1<<20 && maxSize%512 == 0 && slots >= 1 && slots <= 4
}

func readSuperSystem(r io.ReaderAt, offset int64, maxSize uint32, diskSize, firstData int64) (*superSystem, string, error) {
	bad := errors.New("invalid logical partition metadata")
	header, err := region(r, offset, 128)
	if err != nil || le.Uint32(header) != 0x414c5030 || le.Uint16(header[4:]) != 10 || le.Uint16(header[6:]) > 2 {
		return nil, "", bad
	}
	hsize, n := le.Uint32(header[8:]), le.Uint32(header[44:])
	if (hsize != 128 && hsize != 256) || hsize > maxSize || n > maxSize-hsize {
		return nil, "", bad
	}
	header, err = region(r, offset, int(hsize))
	if err != nil || !signedField(header, 12) {
		return nil, "", bad
	}
	tables, err := region(r, offset+int64(hsize), int(n))
	digest := sha256.Sum256(tables)
	if err != nil || !bytes.Equal(digest[:], header[48:80]) {
		return nil, "", bad
	}
	parts, pok := metadataTable(header, tables, 80, 52)
	exts, eok := metadataTable(header, tables, 92, 24)
	devs, dok := metadataTable(header, tables, 116, 64)
	if !pok || !eok || !dok || len(devs) != 64 || string(bytes.TrimRight(devs[24:60], "\x00")) != "super" || le.Uint64(devs[16:]) != uint64(diskSize) {
		return nil, "", bad
	}
	first := le.Uint64(devs)
	if first < uint64(firstData+511)/512 || first > uint64(diskSize/512) {
		return nil, "", bad
	}
	for i := 0; i < len(parts); i += 52 {
		p := parts[i : i+52]
		if string(bytes.TrimRight(p[:36], "\x00")) != "system" {
			continue
		}
		index, count := uint64(le.Uint32(p[40:])), uint64(le.Uint32(p[44:]))
		if count == 0 || index+count > uint64(len(exts)/24) {
			return nil, "", bad
		}
		s := &superSystem{device: r}
		for j := index; j < index+count; j++ {
			e := exts[j*24:]
			sectors, start := le.Uint64(e), le.Uint64(e[12:])
			if sectors == 0 || sectors > uint64((diskSize-s.size)/512) || le.Uint32(e[20:]) != 0 {
				return nil, "", bad
			}
			x := systemExtent{size: int64(sectors) * 512, physical: -1}
			switch le.Uint32(e[8:]) {
			case 0:
				if start < first || start > uint64(diskSize/512)-sectors {
					return nil, "", bad
				}
				x.physical = int64(start) * 512
			case 1:
				if start != 0 {
					return nil, "", bad
				}
			default:
				return nil, "", bad
			}
			s.extents = append(s.extents, x)
			s.size += x.size
		}
		return s, fmt.Sprintf("%x", digest), nil
	}
	return nil, "", errors.New("system partition absent")
}

func describeImage(w io.Writer, r io.ReaderAt, size int64) string {
	footer := systemMetadata(r, size)
	fmt.Fprintf(w, "size=%d footer=%s\n", size, footer)
	watchMatches := 0
	magic, err := region(r, 1080, 2)
	fmt.Fprintln(w, "ext4 signature:", err == nil && bytes.Equal(magic, []byte{0x53, 0xef}))
	// Extents from debugfs on the archived uncompressed r4-watch filesystem.
	// The first probe covers page 0 of the recorder, the second its entire init file.
	for _, p := range []struct {
		name      string
		offset    int64
		length    int
		watch, ui string
	}{
		{"recorder first page", 356331520, 4096, "91e50a0584b65033aeccaf6c82e0a029b12b3c2d3d8c5cdbf3415e862c3bbbf4", "a76caae5370bbfbf7dbfcccc5bd8ba7555e2edf51b0205077d6e16211956f3bc"},
		{"recorder init file", 370434048, 18162, "4c2c345850ab94e58cba6c46b3ee9160733769afccef9bc24f1eb254c1f986ea", "241d79886426d10223497261ca5e569297f0aa4a5dbe586ce0df7018a40add50"},
	} {
		id := "unreadable"
		if data, err := region(r, p.offset, p.length); err == nil {
			switch fmt.Sprintf("%x", sha256.Sum256(data)) {
			case p.watch:
				id = "r4-watch"
				watchMatches++
			case p.ui:
				id = "r4-ui"
			default:
				id = "other bytes"
			}
		}
		fmt.Fprintln(w, p.name+":", id)
	}
	return fmt.Sprintf("footer %s, recorder checks %d/2", footer, watchMatches)
}

func describeSuper(w io.Writer, r io.ReaderAt, size int64, say func(string)) {
	maxSize, slots, ok := superGeometry(r, 4096)
	backupMax, backupSlots, bok := superGeometry(r, 8192)
	fmt.Fprintf(w, "super geometry primary=%t backup=%t\n", ok, bok)
	if !ok && !bok {
		return
	}
	if ok && bok && (maxSize != backupMax || slots != backupSlots) {
		fmt.Fprintln(w, "geometry copies disagree")
		return
	}
	if !ok {
		maxSize, slots = backupMax, backupSlots
	}
	span := int64(maxSize) * int64(slots)
	var primary string
	for i, name := range []string{"primary", "backup"} {
		s, digest, err := readSuperSystem(r, 12288+int64(i)*span, maxSize, size, 12288+2*span)
		if err != nil {
			fmt.Fprintln(w, name, err)
			continue
		}
		fmt.Fprintf(w, "slot 0 %s: %d system extents, tables SHA256 %s\n", name, len(s.extents), digest)
		if i == 1 && digest == primary {
			fmt.Fprintln(w, "backup tables match primary")
			continue
		}
		if i == 0 {
			primary = digest
		}
		summary := describeImage(w, s, s.size)
		say("On-disk " + name + ": " + summary)
	}
}

var reasonLine = regexp.MustCompile(`reason is \[([a-zA-Z0-9_,.-]{0,72})\]|--reason=([a-zA-Z0-9_,.-]{1,72})(?:["'\s]|$)`)
var logStatus = regexp.MustCompile(`Install completed with status ([0-9]{1,3})\.`)
var extDevice = regexp.MustCompile(`EXT4-fs (?:error |warning )?\((?:device )?(dm-[0-9]+|sd[a-z][0-9]+|mmcblk[0-9]+p[0-9]+)\)`)

// Keep only known install names, state transitions and storage error attributes.
func installLog(w io.Writer, data []byte) {
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "-- Install ") || strings.HasPrefix(line, "/storage/") {
			for _, name := range []string{"gtact4prowifi-r4-watch.zip", "gtact4prowifi-r4-ui.zip", livePackage, installPackage} {
				if strings.Contains(line, name) {
					fmt.Fprintln(w, "package", name)
				}
			}
		}
		if m := logStatus.FindStringSubmatch(line); m != nil {
			fmt.Fprintln(w, "install status", m[1])
		}
		if m := reasonLine.FindStringSubmatch(line); m != nil {
			reason := m[1] + m[2]
			switch reason {
			case "", "update_in_progress", "init_user0_failed", "fs_mgr_mount_all", "reboot_on_failure", "rescueparty", "RescueParty", "enablefilecrypto_failed", "mount_failed", "bpfloader-failed":
			default:
				reason = "other"
			}
			fmt.Fprintf(w, "recovery reason [%s]\n", reason)
		}
		if m := extDevice.FindStringSubmatch(line); m != nil {
			for _, tag := range []string{"bad geometry", "unable to read superblock", "checksum", "I/O error", "journal aborted", "unsupported optional features", "error"} {
				if strings.Contains(strings.ToLower(line), strings.ToLower(tag)) {
					fmt.Fprintln(w, "ext4", m[1], tag)
					break
				}
			}
		}
	}
}

func exportInstall(w io.Writer, say func(string)) {
	fmt.Fprintln(w, "\nInstalled system spot checks")
	for _, path := range []string{"/dev/block/mapper/system", "/dev/block/by-name/super", "/dev/block/bootdevice/by-name/super"} {
		f, err := os.Open(path)
		if err != nil {
			fmt.Fprintln(w, path, "unavailable")
			continue
		}
		size, err := f.Seek(0, io.SeekEnd)
		fmt.Fprintln(w, path)
		if err == nil && size > 0 {
			if filepath.Base(path) == "super" {
				describeSuper(w, f, size, say)
				f.Close()
				break
			}
			say("Recovery mapping: " + describeImage(w, f, size))
		}
		f.Close()
	}
	readInstallLog(w, "/tmp/recovery.log")
	readInstallLog(w, "/sys/fs/pstore/console-ramoops-0")
}

func readInstallLog(w io.Writer, path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4<<20))
	if err == nil {
		fmt.Fprintln(w, "Filtered", filepath.Base(path))
		installLog(w, data)
	}
}
