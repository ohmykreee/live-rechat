package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/consumer/dglab"
	"github.com/ohmykreee/live-rechat/internal/consumer/osc"
	"github.com/ohmykreee/live-rechat/internal/consumer/web"
	"github.com/ohmykreee/live-rechat/internal/consumer/webhook"
	"github.com/ohmykreee/live-rechat/internal/pipeline"
)

type memoryStats struct {
	RSS          uint64  `json:"rss_bytes"`
	PeakRSS      uint64  `json:"peak_rss_bytes"`
	HeapAlloc    uint64  `json:"heap_alloc_bytes"`
	HeapInuse    uint64  `json:"heap_inuse_bytes"`
	HeapSys      uint64  `json:"heap_sys_bytes"`
	StackSys     uint64  `json:"stack_sys_bytes"`
	OtherSys     uint64  `json:"other_sys_bytes"`
	TotalSys     uint64  `json:"total_sys_bytes"`
	HeapObjects  uint64  `json:"heap_objects"`
	NumGC        uint32  `json:"num_gc"`
	NumGoroutine int     `json:"goroutines"`
	CPUSeconds   float64 `json:"cpu_seconds"`
	GOMAXPROCS   int     `json:"gomaxprocs"`
}

type state struct {
	Now        time.Time      `json:"now"`
	UptimeMS   int64          `json:"uptime_ms"`
	Running    bool           `json:"running"`
	Offered    uint64         `json:"offered"`
	LastResult *genResult     `json:"last_result,omitempty"`
	Engine     pipeline.Stats `json:"engine"`
	Web        *web.Status    `json:"web,omitempty"`
	OSC        osc.Status     `json:"osc"`
	DGLab      dglab.Status   `json:"dglab"`
	Webhook    webhook.Status `json:"webhook"`
	Memory     memoryStats    `json:"memory"`
}

func readMemory() memoryStats {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	stats := memoryStats{
		HeapAlloc:    mem.HeapAlloc,
		HeapInuse:    mem.HeapInuse,
		HeapSys:      mem.HeapSys,
		StackSys:     mem.StackSys,
		OtherSys:     mem.OtherSys,
		TotalSys:     mem.Sys,
		HeapObjects:  mem.HeapObjects,
		NumGC:        mem.NumGC,
		NumGoroutine: runtime.NumGoroutine(),
		GOMAXPROCS:   runtime.GOMAXPROCS(0),
	}
	for _, line := range readProcStatus() {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "VmRSS:":
			stats.RSS = value * 1024
		case "VmHWM:":
			stats.PeakRSS = value * 1024
		}
	}
	stats.CPUSeconds = readProcCPUSeconds()
	return stats
}

func readProcStatus() []string {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return nil
	}
	lines := make([]string, 0, 64)
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines
}

func readProcCPUSeconds() float64 {
	data, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0
	}
	// The comm field can contain spaces, so fields after the final ')' are
	// indexed relative to that boundary.
	text := string(data)
	end := strings.LastIndexByte(text, ')')
	if end < 0 || end+2 >= len(text) {
		return 0
	}
	fields := strings.Fields(text[end+2:])
	// After comm: state is field 3; utime=14 and stime=15, so indexes 11 and
	// 12 in the remaining slice.
	if len(fields) < 13 {
		return 0
	}
	userTicks, err1 := strconv.ParseUint(fields[11], 10, 64)
	systemTicks, err2 := strconv.ParseUint(fields[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0
	}
	// Linux USER_HZ is 100 on the supported Linux targets.
	return float64(userTicks+systemTicks) / 100.0
}

func cpuInfo() map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		if key == "model name" {
			out["cpu_model"] = strings.TrimSpace(parts[1])
			break
		}
	}
	out["num_cpu"] = strconv.Itoa(runtime.NumCPU())
	out["go_version"] = runtime.Version()
	out["goos"] = runtime.GOOS
	out["goarch"] = runtime.GOARCH
	return out
}

func jsonLine(prefix string, value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%s {\"error\":%q}", prefix, err.Error())
	}
	return prefix + " " + string(raw)
}
