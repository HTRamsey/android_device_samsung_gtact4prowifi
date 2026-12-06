// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// The timer's owner and deadline are printed after the secondary CPU stop
// attempt. Preserve the timestamps and boot boundaries in their original order.
var wdtTimer = regexp.MustCompile(`\b(Watchdog pet_timer on cpu (?:-1|[0-7]), expires = 0x[[:xdigit:]]{1,16}, jiffies = 0x[[:xdigit:]]{1,16})\s*$`)
var wdtContext = regexp.MustCompile(`\b(QCOM Apps Watchdog bark! Now = [0-9]{1,8}\.[0-9]{1,9}|Causing a QCOM Apps Watchdog bite!|(?:SMP: )?failed to stop secondary CPUs [0-7,-]{1,20}|cpu alive mask from last pet [[:xdigit:],]{1,20})\s*$`)

func watchdogTimerRecords(data []byte) (records []string, lastTimer string) {
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte{'\n'})
		data = rest
		if len(line) > 16384 {
			continue
		}
		s := string(line)
		when := match(timestamp, s)
		if when == "" {
			continue
		}
		if version := match(kernelVersion, s); version != "" {
			records = append(records, when+" Linux version "+version)
			lastTimer = ""
			continue
		}
		if timer := match(wdtTimer, s); timer != "" {
			lastTimer = when + " " + timer
			records = append(records, lastTimer)
		} else if snapshot := match(watchdogPet, s); snapshot != "" {
			records = append(records, when+" bark snapshot ns: "+snapshot)
		} else if context := match(wdtContext, s); context != "" {
			records = append(records, when+" "+context)
		}
	}
	return records, lastTimer
}

// Read only fields of the wire types used by critical_event_log.proto.
// Length-delimited fields outside the requested watchdog messages stay opaque.
func visitFields(data []byte, visit func(uint64, []byte) error) error {
	for len(data) > 0 {
		tag, n := binary.Uvarint(data)
		if n <= 0 || tag>>3 == 0 || tag>>3 >= 1<<29 {
			return errWire
		}
		data = data[n:]
		var size uint64
		switch tag & 7 {
		case 0:
			_, n = binary.Uvarint(data)
			if n <= 0 {
				return errWire
			}
			size = uint64(n)
		case 1:
			size = 8
		case 2:
			size, n = binary.Uvarint(data)
			if n <= 0 {
				return errWire
			}
			data = data[n:]
		case 5:
			size = 4
		default:
			return errWire
		}
		if size > uint64(len(data)) {
			return errWire
		}
		if err := visit(tag, data[:size]); err != nil {
			return err
		}
		data = data[size:]
	}
	return nil
}

// Watchdog.describeCheckersLocked joins complete checker descriptions with ", ".
var savedChecker = regexp.MustCompile(`^Blocked in (?:handler|monitor ([A-Za-z_$][A-Za-z0-9_.$]{0,160})) on [A-Za-z0-9_ ./-]{1,100} \(([A-Za-z0-9_.$:/-]{1,80})\) for ([0-9]{1,8})s$`)

var errWire = errors.New("invalid critical event encoding")

func savedWatchdogs(data []byte) ([]string, error) {
	var records []string
	err := visitFields(data, func(tag uint64, event []byte) error {
		if tag != 1<<3|2 {
			return nil
		}
		var kind string
		var payload []byte
		err := visitFields(event, func(tag uint64, value []byte) error {
			// CriticalEventProto.event is a oneof. Its final member wins.
			if tag&7 == 2 && tag>>3 >= 2 && tag>>3 <= 9 {
				kind, payload = "", nil
				switch tag >> 3 {
				case 2:
					kind, payload = "full", value
				case 3:
					kind, payload = "pre", value
				}
			}
			return nil
		})
		if err != nil || kind == "" {
			return err
		}
		var subject []byte
		if err := visitFields(payload, func(tag uint64, value []byte) error {
			if tag == 1<<3|2 {
				subject = value
			}
			return nil
		}); err != nil {
			return err
		}
		var checkers []string
		for _, part := range strings.SplitN(string(subject), ", ", 33) {
			if m := savedChecker.FindStringSubmatch(part); m != nil {
				desc := m[2] + " blocked " + m[3] + "s"
				if m[1] != "" {
					desc += " in " + m[1]
				}
				checkers = append(checkers, desc)
			}
		}
		if len(checkers) == 0 {
			checkers = append(checkers, "no recognized checker")
		}
		line := kind + " watchdog | " + strings.Join(checkers, ", ")
		records = append(records, line)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return records, nil
}

// Use only the existing directory tree. Refuse symlinks at every component.
func exportWatchdogs(w io.Writer, dataDir string) string {
	const directory = syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
	fd, err := syscall.Open(dataDir, directory, 0)
	for _, name := range []string{"misc", "critical-events", "critical_event_log.pb"} {
		if err != nil {
			break
		}
		flags := directory
		if name == "critical_event_log.pb" {
			flags = syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK | syscall.O_CLOEXEC
		}
		next, openErr := syscall.Openat(fd, name, flags, 0)
		syscall.Close(fd)
		fd, err = next, openErr
	}
	if err != nil {
		return "Saved watchdog file unavailable in recovery."
	}
	f := os.NewFile(uintptr(fd), "critical_event_log.pb")
	defer f.Close()
	const limit = 256 << 10
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return "Saved watchdog file type or size unsupported."
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return "Saved watchdog file read failed."
	}
	records, err := savedWatchdogs(data)
	if err != nil {
		return "Saved watchdog file could not be decoded."
	}
	for _, r := range records {
		fmt.Fprintln(w, r)
	}
	return fmt.Sprintf("Saved watchdog records found: %d", len(records))
}

type cameraDump struct {
	pid       string
	backtrace bool
	last      int
}

var cameraFrame = regexp.MustCompile(`^#([0-9]{2}) pc ([0-9a-f]{8,16})\s+(/(?:vendor/(?:bin/hw|lib64(?:/hw|/camera(?:/components|/override)?)?)|odm/lib64(?:/hw)?|system/(?:bin|lib64)|apex/[A-Za-z0-9._@-]+/lib64(?:/bionic)?)/([A-Za-z0-9@_+.-]{1,128}))(?:\s|$)`)
var elfBuildID = regexp.MustCompile(`\(BuildId: ([a-fA-F0-9]{8,128})\)\s*$`)

func (e *evidence) cameraLine(writer uint32, msg string) {
	const provider = "android.hardware.camera.provider-service.samsung"
	msg = strings.TrimSpace(msg)
	if strings.HasPrefix(msg, "*** ***") || strings.HasPrefix(msg, "--- ---") || strings.HasPrefix(msg, "pid:") {
		delete(e.cameraDumps, writer)
		if m := tombstonePID.FindStringSubmatch(msg); m != nil && (m[2] == provider || m[2] == "/vendor/bin/hw/"+provider) {
			if e.cameraDumps == nil {
				e.cameraDumps = make(map[uint32]*cameraDump)
			}
			if len(e.cameraDumps) < 32 {
				e.cameraDumps[writer] = &cameraDump{pid: m[1], last: -1}
			}
		}
		return
	}
	d := e.cameraDumps[writer]
	if d == nil {
		return
	}
	if msg == "backtrace:" {
		if d.backtrace {
			delete(e.cameraDumps, writer)
			return
		}
		d.backtrace = true
		return
	}
	if !d.backtrace {
		return
	}
	if !strings.HasPrefix(msg, "#") {
		delete(e.cameraDumps, writer)
		return
	}
	m := cameraFrame.FindStringSubmatch(msg)
	if m == nil {
		return
	}
	n, _ := strconv.Atoi(m[1])
	if n <= d.last || n >= 24 {
		delete(e.cameraDumps, writer)
		return
	}
	d.last = n
	if m[4] != provider && !strings.HasSuffix(m[4], ".so") {
		return
	}
	if filepath.Clean(m[3]) != m[3] {
		return
	}
	text := "PID " + d.pid + " #" + m[1] + " " + m[3] + " relative pc " + m[2]
	if id := match(elfBuildID, msg); id != "" {
		text += " build ID " + id
	}
	e.add("camera frame", "", text)
}
