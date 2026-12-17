package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"
)

type diskProbeResult struct {
	Dir               string    `json:"dir"`
	SequentialMiB     int       `json:"sequential_mib"`
	SequentialMS      int64     `json:"sequential_ms"`
	SequentialMiBPerS float64   `json:"sequential_mib_per_second"`
	FsyncCount        int       `json:"fsync_count"`
	FileSizeBytes     int       `json:"file_size_bytes"`
	FsyncP50Micros    float64   `json:"fsync_p50_us"`
	FsyncP90Micros    float64   `json:"fsync_p90_us"`
	FsyncP99Micros    float64   `json:"fsync_p99_us"`
	FsyncMaxMicros    float64   `json:"fsync_max_us"`
	MeasuredAt        time.Time `json:"measured_at"`
	Filesystem        string    `json:"filesystem,omitempty"`
}

func percentileMicros(sorted []float64, fraction float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	index := int(float64(len(sorted)-1) * fraction)
	return sorted[index]
}

func diskProbeCommand(args []string) {
	flags := flag.NewFlagSet("diskprobe", flag.ExitOnError)
	dir := flags.String("dir", "", "directory for temporary probe files")
	sizeMiB := flags.Int("size-mb", 64, "sequential write size")
	fsyncCount := flags.Int("fsync", 200, "number of 4 KiB write+fsync probes")
	_ = flags.Parse(args)
	if *dir == "" {
		*dir = os.TempDir()
	}
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	file, err := os.CreateTemp(*dir, "lrbench-seq-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	path := file.Name()
	defer func() { _ = os.Remove(path) }()
	chunk := make([]byte, 1<<20)
	for index := range chunk {
		chunk[index] = byte(index*31 + 7)
	}
	start := time.Now()
	for count := 0; count < *sizeMiB; count++ {
		if _, err := file.Write(chunk); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
	}
	if err := file.Sync(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	elapsed := time.Since(start)
	_ = file.Close()
	_ = os.Remove(path)

	syncFile, err := os.CreateTemp(*dir, "lrbench-fsync-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	syncPath := syncFile.Name()
	defer func() { _ = os.Remove(syncPath) }()
	small := make([]byte, 4096)
	latencies := make([]float64, 0, *fsyncCount)
	for count := 0; count < *fsyncCount; count++ {
		start := time.Now()
		if _, err := syncFile.Write(small); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		if err := syncFile.Sync(); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		latencies = append(latencies, float64(time.Since(start).Microseconds()))
	}
	_ = syncFile.Close()
	sort.Float64s(latencies)
	info, _ := os.Stat(syncPath)
	result := diskProbeResult{
		Dir: *dir, SequentialMiB: *sizeMiB, SequentialMS: elapsed.Milliseconds(),
		SequentialMiBPerS: float64(*sizeMiB) / elapsed.Seconds(),
		FsyncCount:        *fsyncCount, FileSizeBytes: 4096,
		FsyncP50Micros: percentileMicros(latencies, 0.50),
		FsyncP90Micros: percentileMicros(latencies, 0.90),
		FsyncP99Micros: percentileMicros(latencies, 0.99),
		FsyncMaxMicros: percentileMicros(latencies, 1.0),
		MeasuredAt:     time.Now(),
	}
	if info != nil {
		result.FileSizeBytes = int(info.Size())
	}
	raw, _ := json.MarshalIndent(result, "", "  ")
	fmt.Println(string(raw))
}
