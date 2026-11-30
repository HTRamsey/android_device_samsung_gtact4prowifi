// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const livePackage = "03-T630-READ-LIVE.zip"
const liveMarker = "r4-watch-1"

var liveSlots = map[string]int{"watch": 16, "stack": 32, "camera": 28, "phase": 24}
var logBrief = regexp.MustCompile(`^[VDIWEFA]/([A-Za-z0-9_]+)\s*\(\s*([0-9]{1,8})\): (.*)$`)
var liveSubject = regexp.MustCompile(`^Blocked in (?:handler|monitor ([A-Za-z_$][A-Za-z0-9_.$]{0,125})) on [A-Za-z0-9_ ./-]{1,100} \(([A-Za-z0-9_.$:/-]{1,60})\) for ([0-9]{1,6})s$`)
var liveThread = regexp.MustCompile(`^([A-Za-z0-9_.$:/-]{1,60})(?: annotated)? stack trace:$`)
var liveMethod = regexp.MustCompile(`^at ((?:android\.|com\.android\.|org\.lineageos\.|java\.|dalvik\.|libcore\.|vendor\.)[A-Za-z0-9_$.-]{1,150})\(`)
var liveHeader = regexp.MustCompile(`^pid: ([0-9]{1,8}), .* >>> (?:/vendor/bin/hw/)?android\.hardware\.camera\.provider-service\.samsung <<<$`)
var livePC = regexp.MustCompile(`^#([0-9]{2}) pc ([0-9a-f]{8,16})\s+/(?:vendor|odm|system|apex)/[a-zA-Z0-9_@.+/-]+/([a-zA-Z0-9_@+.-]+)(?:\s|$)`)
var liveBuild = regexp.MustCompile(`\(BuildId: ([a-fA-F0-9]{8,64})\)$`)
var livePhase = regexp.MustCompile(`^Starting phase (100|200|480|500|520|550|600|1000)$`)
var liveValue = regexp.MustCompile(`^[A-Za-z0-9_ /@=+.$:-]{1,178}$`)

type liveCamera struct {
	pid     string
	tracing bool
}
type liveLog struct {
	put       func(string, string) bool
	counts    map[string]int
	threads   map[string]string
	traces    map[string]int
	cameras   map[string]liveCamera
	phaseKeys map[string]bool
}

func newLiveLog(put func(string, string) bool) *liveLog {
	return &liveLog{put: put, counts: map[string]int{}, threads: map[string]string{}, traces: map[string]int{}, cameras: map[string]liveCamera{}, phaseKeys: map[string]bool{}}
}
func (l *liveLog) save(group, value string) {
	index := l.counts[group]
	if index >= liveSlots[group] || !liveValue.MatchString(value) {
		return
	}
	if l.put(group+strconv.Itoa(index), value) {
		l.counts[group]++
	}
}
func (l *liveLog) subject(pid, stage, subject string) {
	for _, part := range strings.Split(subject, ", ") {
		m := liveSubject.FindStringSubmatch(part)
		if m == nil {
			continue
		}
		l.save("watch", stage+" pid="+pid+" thread="+m[2]+" seconds="+m[3])
		if m[1] != "" {
			l.save("watch", "pid="+pid+" monitor="+m[1])
		}
	}
}
func (l *liveLog) line(line string) {
	m := logBrief.FindStringSubmatch(line)
	if m == nil {
		return
	}
	tag, pid, msg := m[1], m[2], strings.TrimSpace(m[3])
	switch tag {
	case "T630Watch":
		if msg == "reader-probe" {
			l.put("probe", "seen")
		}
	case "SystemServiceManager":
		if phase := livePhase.FindStringSubmatch(msg); phase != nil {
			v := "pid=" + pid + " phase=" + phase[1]
			if !l.phaseKeys[v] && len(l.phaseKeys) < 24 {
				l.save("phase", v)
				l.phaseKeys[v] = true
			}
		}
	case "watchdog":
		l.subject(pid, "event", msg)
	case "Watchdog":
		if subject, ok := strings.CutPrefix(msg, "*** WATCHDOG KILLING SYSTEM PROCESS: "); ok {
			l.subject(pid, "kill", subject)
			return
		}
		if msg == "*** GOODBYE!" {
			delete(l.threads, pid)
			return
		}
		if t := liveThread.FindStringSubmatch(msg); t != nil {
			l.threads[pid] = t[1]
			l.save("stack", "pid="+pid+" thread="+t[1])
			return
		}
		thread := l.threads[pid]
		key := pid + "/" + thread
		if method := liveMethod.FindStringSubmatch(msg); thread != "" && method != nil && l.traces[key] < 10 {
			l.save("stack", "pid="+pid+" "+method[1])
			l.traces[key]++
		}
	case "DEBUG":
		if strings.HasPrefix(msg, "pid:") || strings.HasPrefix(msg, "*** ***") || strings.HasPrefix(msg, "--- ---") {
			delete(l.cameras, pid)
			if h := liveHeader.FindStringSubmatch(msg); h != nil && len(l.cameras) < 16 {
				l.cameras[pid] = liveCamera{pid: h[1]}
			}
			return
		}
		c, ok := l.cameras[pid]
		if !ok {
			return
		}
		if msg == "backtrace:" {
			c.tracing = true
			l.cameras[pid] = c
			return
		}
		if !c.tracing {
			return
		}
		if !strings.HasPrefix(msg, "#") {
			delete(l.cameras, pid)
			return
		}
		f := livePC.FindStringSubmatch(msg)
		if f == nil {
			return
		}
		n, _ := strconv.Atoi(f[1])
		if n >= 12 {
			delete(l.cameras, pid)
			return
		}
		if f[3] != "android.hardware.camera.provider-service.samsung" && !strings.HasSuffix(f[3], ".so") {
			return
		}
		value := "pid=" + c.pid + " frame=" + f[1] + " " + f[3] + " pc=" + f[2]
		if id := liveBuild.FindStringSubmatch(msg); id != nil {
			value += " id=" + id[1]
		}
		l.save("camera", value)
	}
}
func streamLive(r io.Reader, l *liveLog) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 8192), 1<<17)
	for scanner.Scan() {
		l.line(scanner.Text())
	}
	return scanner.Err()
}

// Init writes only fixed cache paths. Set the final property last so each
// stored record contains both halves, even for long Java method names.
func publishLive(slot, value string) bool {
	end := min(len(value), 89)
	key := "debug.t630.live." + slot
	for _, part := range []struct{ name, value string }{{".a", value[:end]}, {".b", value[end:] + "!"}} {
		if exec.Command("/system/bin/setprop", key+part.name, part.value).Run() != nil {
			return false
		}
	}
	return true
}
func recordLive() error {
	if !publishLive("reader", "started") {
		return fmt.Errorf("cannot mark reader startup")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	// The tag filter runs inside logcat before any text is sent to this process.
	cmd := exec.CommandContext(ctx, "/system/bin/logcat", "-v", "brief", "-b", "main", "-b", "system", "-b", "events", "-b", "crash", "-s",
		"watchdog:V", "Watchdog:V", "SystemServiceManager:I", "DEBUG:F", "T630Watch:I")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		publishLive("reader", "logcat-start-failed")
		return err
	}
	_ = exec.Command("/system/bin/log", "-t", "T630Watch", "reader-probe").Run()
	err = streamLive(out, newLiveLog(publishLive))
	if err != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		publishLive("reader", "five-minutes-complete")
		return nil
	}
	if err != nil || waitErr != nil {
		publishLive("reader", "logcat-read-failed")
		return fmt.Errorf("logcat read failed")
	}
	publishLive("reader", "logcat-closed")
	return nil
}
