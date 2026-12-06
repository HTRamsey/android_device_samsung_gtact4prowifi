// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	timestamp     = regexp.MustCompile(`\[\s*([0-9]{1,8}\.[0-9]{1,9})\]`)
	kernelVersion = regexp.MustCompile(`Linux version ([0-9][A-Za-z0-9.+_-]{2,85})`)
	watchdogPet   = regexp.MustCompile(`\bbark snapshot ns: (pet=[0-9]{1,20} fired=[0-9]{1,20} started=[0-9]{1,20} ping=[01] pending=[[:xdigit:]]{1,8}(?:,[[:xdigit:]]{8}){0,7} freeze=[01])[[:space:]]*$`)
	service       = regexp.MustCompile(`(?i)\b(?:starting service|service) '([a-zA-Z0-9_.@:-]{1,90})'([^\n]{0,160})`)
	exitStatus    = regexp.MustCompile(`(?i)(?:exited with status|(?:killed by |received )?signal) ([0-9]{1,3})`)
	critical      = regexp.MustCompile(`(?i)\bService '?([a-z0-9_.@:-]{1,90})'? has 'reboot_on_failure'`)
	reason        = regexp.MustCompile(`(?i)(?:shutdown_command '|reboot start, reason: |restarting system with command '|rebooting into recovery, reason: |reboot_target: )([a-z0-9_,.-]{1,80})`)
	frame         = regexp.MustCompile(`\b([a-zA-Z_][a-zA-Z_0-9.]{0,95}\+0x[0-9a-fA-F]{1,8}/0x[0-9a-fA-F]{1,8})(?: \[([a-zA-Z_0-9-]{1,64})\])?`)
	avc           = regexp.MustCompile(`avc:\s*denied\s*\{ ([a-z_0-9 ]{1,96}) \}`)
	sourceContext = regexp.MustCompile(`scontext=u:[^: ]+:([a-zA-Z0-9_]{1,80}):`)
	targetContext = regexp.MustCompile(`tcontext=u:[^: ]+:([a-zA-Z0-9_]{1,80}):`)
	class         = regexp.MustCompile(`\btclass=([a-z_0-9]{1,64})`)
	enforcing     = regexp.MustCompile(`\bpermissive=([01])`)
	mapName       = regexp.MustCompile(`(?i)(?:map '([a-z0-9_]{1,80})'|bpf_create_map_xattr\(([a-z0-9_]{1,80})\))`)
	errno         = regexp.MustCompile(`(?i)(?:errno[ =:(]*|os error |invalid argument\(|Status\(|error: )(-?[0-9]{1,5})`)
	failure       = regexp.MustCompile(`(?i)fail|error|denied|panic|timed? ?out|timeout|invalid|cannot|could not|unable|not found|not supported|aborted|crash|corrupt|not permitted|died|killed`)
	exception     = regexp.MustCompile(`\b((?:java|android|com\.android)\.[A-Za-z0-9_.]{1,110}(?:Exception|Error))\b`)
	nativeSignal  = regexp.MustCompile(`(?i)Fatal signal ([0-9]{1,3})(?: \((SIG[A-Z0-9]+)\))?`)
	component     = regexp.MustCompile(`(?i)\b(vold|vdc|fscrypt|F2FS-fs|EXT4-fs|dm-default-key|keymint|keymaster|keystore2|apexd|hwservicemanager|servicemanager|surfaceflinger|zygote64|zygote|system_server|systemserver|bootanimation|netd|bpfloader|netbpfload|libbpf|fs_mgr|qcom_q6v5|adreno|kgsl|drm|composer|ueventd)\b`)
	object        = regexp.MustCompile(`/([a-zA-Z0-9_.-]{1,70}\.o)\b`)
	firmware      = regexp.MustCompile(`/(?:vendor|odm)/firmware(?:_mnt/image)?/([A-Za-z0-9_.-]{1,96})\b`)
	linkerTarget  = regexp.MustCompile(`(?:library|symbol) "([a-zA-Z0-9_.$@+-]{1,120})"`)
	installStatus = regexp.MustCompile(`(?i)install completed with status ([0-9]{1,3})`)
	logCPU        = regexp.MustCompile(`\]\s*[A-Z]\[\s*([0-9]{1,3}):`)
	cpuPID        = regexp.MustCompile(`\bCPU: ([0-9]{1,3}) PID: ([0-9]{1,8})\b`)
	regLabel      = regexp.MustCompile(`(?i)\b(pc|lr)\s*:\s*`)
	faultType     = regexp.MustCompile(`(?i)unable to handle kernel (NULL pointer dereference|paging request|write to read-only memory|read from unreadable memory|access to user memory with fs=KERNEL_DS|execution of user memory|access to user memory outside uaccess routines)`)
	syndrome      = regexp.MustCompile(`\bESR = (0x[0-9a-fA-F]{8})\b`)
	androidFrame  = regexp.MustCompile(`\bat ((?:com\.android\.server|android\.os|android\.app)\.[A-Za-z0-9_.$]{2,128})\(`)
	halName       = regexp.MustCompile(`\b((?:android\.hardware\.|vendor\.(?:qti|samsung)\.hardware\.)[a-zA-Z0-9_.:@-]{1,105}(?:/[a-zA-Z0-9_-]{1,32})?)\b`)
	resetField    = regexp.MustCompile(`"(PC|LR|STACK|KTIME|CPU|ESR)":"([^"]+)"`)
	resetTime     = regexp.MustCompile(`^[0-9]{1,9}\.[0-9]{6}$`)
	resetCPU      = regexp.MustCompile(`^[0-9]{1,3}$`)
	resetESR      = regexp.MustCompile(`^[0-9a-fA-F]{8}$`)
)

func match(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

type event struct {
	number     int
	kind, text string
}
type window struct {
	first, last []event
	count       int
	previous    string
}
type evidence struct {
	frameworkDetail bool
	cameraDetail    bool
	cameraDumps     map[uint32]*cameraDump
	events          map[string]*window
	n, frames       int
	faults          []kernelFault
	faultTTL        int
}

// Preserve the origin of an ARM64 Oops separately from the often much longer
// stack dumps printed by CPUs responding to the panic stop request.
type kernelFault struct {
	when, cpu, kind, context, esr, pc, lr string
	tracing, sawOops                      bool
	stack                                 []string
}

// Keep only the fields printed by the RPMh timeout diagnostic. A negative
// interrupt-controller result is an errno, and differs from a zero state.
var rpmhRecord = regexp.MustCompile(`\b(` +
	`RSC:(?:apps_rsc|apps-rsc)|` +
	`Request: tcs-in-use:(?:YES|NO) active_tcs=(?:YES|NO)\([0-9]+\) state=[0-9]+ wait_for_compl=[01]\]|` +
	`TCS=[0-9]+ \[ctrlr-sts:(?:IDLE|BUSY) amc-mode:0x[[:xdigit:]]+ irq-sts:(?:COMPLETED|PENDING)(?: irq-enabled:[01])?\]|` +
	`CMD=[0-9]+ \[addr=0x[[:xdigit:]]+ data=0x[[:xdigit:]]+ hdr=0x[[:xdigit:]]+ sts=0x[[:xdigit:]]+ enabled=1\]|` +
	`HW IRQ [0-9]+: pending=-?[0-9]+ active=-?[0-9]+ masked=-?[0-9]+ affinity=[0-9,-]* online=[0-9,-]+|` +
	`Software completion done=[01]|` +
	`Requested responses outstanding: accelerator mask=0x[[:xdigit:]]+ \{ [A-Z0-9 ]*\}` +
	`)[[:space:]]*$`)

func (e *evidence) kernelLine(s string) {
	if strings.Contains(s, "qcom_rpmh") {
		if row := match(rpmhRecord, s); row != "" {
			e.add("RPMh", match(timestamp, s), row)
		}
	}
	if snapshot := match(watchdogPet, s); snapshot != "" {
		e.add("watchdog pet (ns)", match(timestamp, s), snapshot)
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "kernel panic - not syncing") || strings.Contains(low, "---[ end trace") ||
		strings.Contains(low, "smp: stopping") || kernelVersion.MatchString(s) {
		e.faultTTL = 0
		return
	}
	start := strings.Contains(low, "unable to handle kernel")
	oops := strings.Contains(low, "internal error: oops:")
	cpu := match(logCPU, s)
	if start || oops {
		if start || e.faultTTL == 0 || e.faults[len(e.faults)-1].sawOops || e.faults[len(e.faults)-1].cpu != cpu {
			if len(e.faults) == 6 {
				e.faults = e.faults[1:]
			}
			kind := match(faultType, s)
			if kind == "" {
				kind = "kernel fault"
			}
			e.faults = append(e.faults, kernelFault{when: match(timestamp, s), cpu: cpu, kind: kind})
		}
		e.faultTTL = 160
		e.faults[len(e.faults)-1].sawOops = oops
		return
	}
	if e.faultTTL == 0 {
		return
	}
	f := &e.faults[len(e.faults)-1]
	if cpu != "" && f.cpu != "" && cpu != f.cpu {
		return
	}
	e.faultTTL--
	if m := cpuPID.FindStringSubmatch(s); m != nil && f.context == "" {
		f.context = "CPU " + m[1] + " PID " + m[2]
	}
	if esr := match(syndrome, s); esr != "" {
		f.esr = esr
	}
	if strings.Contains(low, "call trace:") {
		f.tracing = true
		return
	}
	m := frame.FindStringSubmatch(s)
	if m == nil {
		return
	}
	symbol := strings.TrimSpace(m[1] + " " + m[2])
	switch strings.ToLower(match(regLabel, s)) {
	case "pc":
		if f.pc == "" {
			f.pc = symbol
		}
	case "lr":
		if f.lr == "" {
			f.lr = symbol
		}
	default:
		if f.tracing && len(f.stack) < 20 {
			f.stack = append(f.stack, symbol)
		}
	}
}

func (e *evidence) add(kind, when, text string) {
	if e.events == nil {
		e.events = make(map[string]*window)
	}
	w := e.events[kind]
	if w == nil {
		w = &window{}
		e.events[kind] = w
	}
	if w.previous == text {
		return
	}
	w.previous = text
	item := event{e.n, kind, strings.TrimSpace(when + " " + text)}
	e.n++
	w.count++
	if len(w.first) < 12 {
		w.first = append(w.first, item)
		return
	}
	if len(w.last) == 32 {
		w.last = w.last[1:]
	}
	w.last = append(w.last, item)
}
func (e *evidence) lines() []string {
	var list []event
	var dropped int
	for _, w := range e.events {
		list = append(list, w.first...)
		list = append(list, w.last...)
		dropped += w.count - len(w.first) - len(w.last)
	}
	slices.SortFunc(list, func(a, b event) int { return a.number - b.number })
	var out []string
	for _, item := range list {
		out = append(out, item.kind+" | "+item.text)
	}
	if dropped > 0 {
		out = append(out, fmt.Sprintf("Middle events omitted by per-category limits: %d", dropped))
	}
	if len(out) == 0 {
		out = append(out, "No recognized boot events in this source.")
	}
	for _, f := range e.faults {
		out = append(out, strings.TrimSpace("ARM64 fault | "+f.when+" "+f.kind))
		if f.context != "" {
			out = append(out, "fault task | "+f.context)
		} else if f.cpu != "" {
			out = append(out, "fault CPU | "+f.cpu)
		}
		if f.esr != "" {
			out = append(out, "fault ESR | "+f.esr)
		}
		if f.pc != "" {
			out = append(out, "fault PC | "+f.pc)
		}
		if f.lr != "" {
			out = append(out, "fault LR | "+f.lr)
		}
		for _, sym := range f.stack {
			out = append(out, "fault stack | "+sym)
		}
	}
	return out
}

func (e *evidence) line(s string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return
	}
	when := match(timestamp, s)
	if packageName == displayPackage {
		e.displayLine(s, when)
	}
	low := strings.ToLower(s)
	add := func(kind, text string) { e.add(kind, when, text) }
	if strings.Contains(low, "watchdog killing system process") {
		add("framework", "Watchdog killing system process")
	}
	if strings.Contains(low, "fatal exception in system process") {
		add("framework", "Fatal exception in system process")
	}
	if strings.HasPrefix(s, "AndroidRuntime:") || strings.HasPrefix(s, "Watchdog:") {
		if method := match(androidFrame, s); method != "" {
			add("framework stack", method)
		}
	}
	if k := match(kernelVersion, s); k != "" {
		add("kernel", "Linux "+k)
	}
	if r := match(reason, s); r != "" {
		add("reboot", r)
	}
	if c := match(critical, s); c != "" {
		add("reboot", "reboot_on_failure "+c)
	}
	if m := service.FindStringSubmatch(s); m != nil {
		name, rest := m[1], m[2]
		if x := exitStatus.FindStringSubmatch(rest); x != nil {
			add("service", name+" "+x[0])
		} else if strings.Contains(low, "starting service '") {
			add("start", name)
		}
	}
	if m := avc.FindStringSubmatch(s); m != nil {
		add("selinux", fmt.Sprintf("%s -> %s : %s { %s } permissive=%s", match(sourceContext, s), match(targetContext, s), match(class, s), m[1], match(enforcing, s)))
		return
	}
	if strings.Contains(low, "call trace:") {
		e.frames = 32
		add("crash", "Call trace")
		return
	}
	if e.frames > 0 || strings.Contains(low, "pc :") || strings.Contains(low, "lr :") {
		if m := frame.FindStringSubmatch(s); m != nil {
			add("frame", strings.TrimSpace(m[1]+" "+m[2]))
		}
	}
	if e.frames > 0 {
		e.frames--
	}
	for _, mark := range []string{"kernel panic - not syncing", "watchdog bark", "watchdog bite", "user pet timeout", "hard lockup", "soft lockup", "subsystem restart", "unable to handle kernel", "out of memory:", "oops:"} {
		if strings.Contains(low, mark) {
			add("crash", mark)
		}
	}
	if m := nativeSignal.FindStringSubmatch(s); m != nil {
		add("crash", strings.TrimSpace("fatal signal "+m[1]+" "+m[2]))
	}
	if x := match(exception, s); x != "" {
		add("framework", x)
	}
	if x := match(installStatus, s); x != "" {
		add("installer", "status "+x)
	}
	if strings.Contains(low, "installation aborted") {
		add("installer", "installation aborted")
	}
	for _, mark := range []string{"init_user0_failed", "bpfloader-failed", "netd-oneshot-failed", "critical failure loading bpf programs", "service.bootanim.exit=1", "sys.boot_completed=1", "boot_progress_start", "boot_progress_system_run", "boot_progress_ams_ready", "boot_progress_enable_screen"} {
		if strings.Contains(low, mark) {
			add("milestone", mark)
		}
	}
	if strings.Contains(low, "netbpfload: success") {
		add("milestone", "NetBpfLoad succeeded")
	}
	if strings.Contains(low, "f2fs-fs") && strings.Contains(low, "mounted with checkpoint") {
		add("storage", "F2FS mounted")
	}
	if strings.Contains(low, "cryptfs init_user0") && failure.MatchString(s) {
		add("storage", "cryptfs init_user0 failure "+match(errno, s))
	}
	if strings.Contains(low, "cannot link executable") || strings.Contains(low, "cannot locate symbol") || strings.Contains(low, "dlopen failed") {
		add("linker", "dynamic link failure "+match(linkerTarget, s))
	}
	if c := match(component, s); c != "" && failure.MatchString(s) {
		details := []string{c, failure.FindString(s)}
		if strings.EqualFold(c, "servicemanager") || strings.EqualFold(c, "hwservicemanager") {
			if name := match(halName, s); name != "" {
				details = append(details, "HAL="+name)
			}
		}
		if name := match(firmware, s); name != "" {
			details = append(details, "firmware="+name)
		}
		if m := mapName.FindStringSubmatch(s); m != nil {
			details = append(details, "map="+m[1]+m[2])
		}
		if o := match(object, s); o != "" {
			details = append(details, "object="+o)
		}
		if n := match(errno, s); n != "" {
			details = append(details, "code="+n)
		}
		add("error", strings.Join(details, " "))
	}
}

// sec_hw_param's extra_info describes the last retained Samsung reset, which
// may be older than pstore. Its other fields can include memory addresses.
func samsungReset(data []byte) []string {
	var out []string
	for _, m := range resetField.FindAllStringSubmatch(string(data), -1) {
		key, value := m[1], m[2]
		switch key {
		case "KTIME", "CPU", "ESR":
			if (key == "KTIME" && resetTime.MatchString(value)) || (key == "CPU" && resetCPU.MatchString(value)) || (key == "ESR" && resetESR.MatchString(value)) {
				out = append(out, "Samsung reset "+key+" | "+value)
			}
		default:
			for _, sym := range frame.FindAllString(value, 20) {
				out = append(out, "Samsung reset "+key+" | "+sym)
			}
		}
	}
	return out
}

// Only decode event IDs declared as boot timings in the r4 system event-log-tags.
var bootTimings = map[uint32]string{
	3000: "boot_progress_start", 3010: "boot_progress_system_run",
	3020: "boot_progress_preload_start", 3030: "boot_progress_preload_end",
	3040: "boot_progress_ams_ready", 3050: "boot_progress_enable_screen",
	3060: "boot_progress_pms_start", 3070: "boot_progress_pms_system_scan_start",
	3080: "boot_progress_pms_data_scan_start", 3090: "boot_progress_pms_scan_end",
	3100: "boot_progress_pms_ready", 31007: "wm_boot_animation_done", 60110: "sf_stop_bootanim",
}

// Text Android pmsg records have a 7-byte pmsg header, an 11-byte log header,
// a priority byte, a NUL-terminated tag and a message. Other event buffers can contain private data.
func (e *evidence) pmsg(data []byte) int {
	records := 0
	for i := 0; i+20 <= len(data); {
		if data[i] != 'l' {
			i++
			continue
		}
		n := int(binary.LittleEndian.Uint16(data[i+1:]))
		if n < 20 || n > 8192 || n > len(data)-i || data[i+7] > 7 || binary.LittleEndian.Uint32(data[i+14:]) >= 1000000000 {
			i++
			continue
		}
		rec := data[i : i+n]
		i += n
		id := rec[7]
		if id == 2 && n >= 23 {
			tag := binary.LittleEndian.Uint32(rec[18:])
			if name, ok := bootTimings[tag]; ok && n == 31 && rec[22] == 1 {
				e.add("milestone", "", fmt.Sprintf("%s %d ms", name, binary.LittleEndian.Uint64(rec[23:])))
				records++
			} else if e.screenEvent(tag, rec[22:]) || (e.frameworkDetail && e.frameworkEvent(tag, rec[22:])) {
				records++
			}
			continue
		}
		if id != 0 && id != 3 && id != 4 {
			continue
		}
		tag, msg, ok := bytes.Cut(rec[19:], []byte{0})
		if !ok || len(tag) > 64 || rec[18] < 2 || rec[18] > 8 {
			continue
		}
		records++
		if cameraDetails() {
			e.cameraInitMessage(string(tag), strings.TrimRight(string(msg), "\x00"), binary.LittleEndian.Uint16(rec[5:7]))
		}
		for _, line := range strings.Split(string(msg), "\n") {
			line = strings.TrimRight(line, "\x00")
			if e.frameworkDetail {
				e.frameworkMessage(string(tag), line, binary.LittleEndian.Uint16(rec[5:7]))
				if e.cameraDetail && string(tag) == "DEBUG" {
					writer := uint32(binary.LittleEndian.Uint16(rec[5:7]))<<16 | uint32(binary.LittleEndian.Uint16(rec[8:10]))
					e.cameraLine(writer, line)
				}
			}
			e.screenMessage(string(tag), line)
			e.line(string(tag) + ": " + line)
		}
	}
	return records
}
