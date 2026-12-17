package main

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ohmykreee/live-rechat/internal/app"
)

type generatorState struct {
	mu      sync.RWMutex
	running bool
	last    *genResult
	offered atomic.Uint64
}

func (g *generatorState) start(application *app.App, request genRequest) error {
	g.mu.Lock()
	if g.running {
		g.mu.Unlock()
		return fmt.Errorf("a generator is already running")
	}
	g.running = true
	g.offered.Store(0)
	g.mu.Unlock()
	go func() {
		result := executeGenerate(application, request, &g.offered)
		g.mu.Lock()
		g.running = false
		g.last = &result
		g.mu.Unlock()
	}()
	return nil
}

func (g *generatorState) snapshot() (bool, uint64, *genResult) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	var result *genResult
	if g.last != nil {
		copy := *g.last
		result = &copy
	}
	return g.running, g.offered.Load(), result
}

func executeGenerate(application *app.App, request genRequest, offered *atomic.Uint64) genResult {
	start := time.Now()
	result := genResult{Request: request}
	baseAccepted := application.EngineStats().TotalIn
	switch request.Mode {
	case "presence_fill":
		result.Accepted = generatePresenceFill(application, request, offered, start)
	case "warm_web":
		result.Accepted = generateWarmWeb(application, request, offered, start)
	case "rate":
		generateRate(application, request, offered, start)
	case "max":
		generateMax(application, request, offered, start)
	default:
		// Invalid requests still finish with a clear result.
		result.Request.Mode = "invalid:" + request.Mode
	}
	result.Offered = offered.Load()
	if result.Accepted == 0 {
		result.Accepted = application.EngineStats().TotalIn - baseAccepted
	}
	result.ElapsedMS = time.Since(start).Milliseconds()
	result.FinishedAt = time.Now()
	return result
}

func generateWarmWeb(application *app.App, request genRequest, offered *atomic.Uint64, start time.Time) uint64 {
	w := newWorkload(request.Profile, request.Seed, request.PoolSize)
	base := application.EngineStats().TotalIn
	serial := uint64(0)
	for {
		application.EmitEvent(w.messageOnly(serial, time.Now()))
		serial++
		offered.Add(1)
		if serial >= uint64(request.Count) {
			accepted := application.EngineStats().TotalIn - base
			if accepted >= uint64(request.Count) {
				return accepted
			}
			// A denser offer keeps the consumer busy while retries fill gaps.
			continue
		}
	}
}

func generatePresenceFill(application *app.App, request genRequest, offered *atomic.Uint64, start time.Time) uint64 {
	w := newWorkload(request.Profile, request.Seed, request.PoolSize)
	base := application.EngineStats().TotalIn
	serial := uint64(0)
	for serial < uint64(request.Count) {
		event := w.prefillEvent(serial, time.Now())
		before := application.EngineStats().TotalIn
		application.EmitEvent(event)
		offered.Add(1)
		after := application.EngineStats().TotalIn
		if after > before {
			serial++
			continue
		}
		// Retry the same identity after backpressure so every accepted fill
		// event adds one distinct present entry.
		runtime.Gosched()
		time.Sleep(25 * time.Microsecond)
	}
	return application.EngineStats().TotalIn - base
}

func generateRate(application *app.App, request genRequest, offered *atomic.Uint64, start time.Time) {
	duration := time.Duration(request.DurationMS) * time.Millisecond
	if duration <= 0 {
		duration = time.Second
	}
	total := int64(math.Round(request.Rate * duration.Seconds()))
	if total <= 0 {
		return
	}
	w := newWorkload(request.Profile, request.Seed, request.PoolSize)
	wallStart := start
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	sent := int64(0)
	for sent < total {
		now := time.Now()
		elapsed := now.Sub(wallStart)
		due := int64(math.Floor(request.Rate * elapsed.Seconds()))
		if due > total {
			due = total
		}
		for sent < due {
			emitWorkload(application, w, request, uint64(sent), wallStart, duration, now)
			sent++
			offered.Add(1)
		}
		if sent >= total {
			break
		}
		if elapsed >= duration {
			now = time.Now()
			for sent < total {
				emitWorkload(application, w, request, uint64(sent), wallStart, duration, now)
				sent++
				offered.Add(1)
			}
			break
		}
		<-ticker.C
	}
}

func generateMax(application *app.App, request genRequest, offered *atomic.Uint64, start time.Time) {
	duration := time.Duration(request.DurationMS) * time.Millisecond
	if duration <= 0 {
		duration = time.Second
	}
	w := newWorkload(request.Profile, request.Seed, request.PoolSize)
	wallStart := start
	deadline := start.Add(duration)
	for index := uint64(0); ; index++ {
		now := time.Now()
		if !now.Before(deadline) {
			break
		}
		emitWorkload(application, w, request, index, wallStart, duration, now)
		offered.Add(1)
	}
}

func emitWorkload(application *app.App, w *workload, request genRequest, serial uint64, wallStart time.Time, duration time.Duration, now time.Time) {
	eventTime := now
	if request.VirtualSpanMS > 0 {
		virtualStart := wallStart.Add(-time.Duration(request.VirtualSpanMS) * time.Millisecond)
		frac := float64(now.Sub(wallStart)) / float64(duration)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		eventTime = virtualStart.Add(time.Duration(frac * float64(request.VirtualSpanMS) * float64(time.Millisecond)))
	}
	event := w.next(serial, request.UniquePresence, eventTime)
	if request.ChatOnly {
		event = w.messageOnly(serial, eventTime)
	}
	application.EmitEvent(event)
}
