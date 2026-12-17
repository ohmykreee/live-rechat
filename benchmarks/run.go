package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type scenarioOverrides struct {
	Out         string
	Keep        bool
	Rate        float64
	DurationMS  int64
	VirtualDays float64
	WSClients   int
	Prefill     int
	PrefillSet  bool
	Persist     bool
	PersistSet  bool
	Churn       bool
	ChurnSet    bool
	ChatOnly    bool
	ChatOnlySet bool
	GoMaxProcs  int
	SampleMS    int
	Quiet       bool
}

func applyOverrides(spec *runSpec, o scenarioOverrides) {
	if o.Rate > 0 {
		spec.Generation.Mode = "rate"
		spec.Generation.Rate = o.Rate
	}
	if o.DurationMS > 0 {
		spec.Generation.DurationMS = o.DurationMS
	}
	if o.VirtualDays > 0 {
		spec.Generation.VirtualSpanMS = int64(o.VirtualDays * 24 * float64(time.Hour/time.Millisecond))
	}
	if o.WSClients >= 0 {
		spec.WSClients = o.WSClients
	}
	if o.PrefillSet {
		spec.PrefillPresence = o.Prefill
	}
	if o.PersistSet {
		spec.PersistQueue = o.Persist
	}
	if o.ChurnSet {
		spec.Generation.UniquePresence = o.Churn
	}
	if o.ChatOnlySet {
		spec.Generation.ChatOnly = o.ChatOnly
	}
	if o.GoMaxProcs > 0 {
		spec.GoMaxProcs = o.GoMaxProcs
	}
	if o.SampleMS > 0 {
		spec.SampleMS = o.SampleMS
	}
}

func runScenario(spec runSpec, outPath string, keepWork bool, quiet bool) (runResult, error) {
	spec.WorkDir, _ = os.MkdirTemp("", "lrbench-"+spec.Name+"-*")
	spec.DBPath = filepath.Join(spec.WorkDir, "live-rechat.db")
	if spec.Generation.PoolSize == 0 && spec.PrefillPresence > 0 {
		// Every measured event uses a viewer already present at the start when
		// unique presence churn is off; the optional churn path replaces the
		// Enter and Membership viewer with a new identity.
		spec.Generation.PoolSize = spec.PrefillPresence
	}
	result := runResult{Name: spec.Name, StartedAt: time.Now(), Spec: spec, Host: cpuInfo()}
	startedSetup := time.Now()

	var (
		receivers *testReceivers
		child     *childProcess
		control   *controlClient
		clients   *runClients
	)
	cleanup := func() {
		if clients != nil {
			clients.close()
		}
		if child != nil {
			child.shutdown(control)
		}
		if receivers != nil {
			receivers.close()
		}
		if !keepWork {
			_ = os.RemoveAll(spec.WorkDir)
		}
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			cleanup()
			panic(recovered)
		}
	}()

	runErr := func() error {
		if err := os.MkdirAll(spec.WorkDir, 0o755); err != nil {
			return err
		}
		total, active, err := prepareDB(spec.DBPath, spec.MappingsTotal)
		if err != nil {
			return fmt.Errorf("prepare db: %w", err)
		}
		result.Prep.MappingsTotal = total
		result.Prep.ActiveKeys = active
		if total > 4096 {
			return fmt.Errorf("unexpected full mappings table: %d", total)
		}
		if spec.MappingsTotal == 4096 && total != 4096 {
			return fmt.Errorf("expected 4096 full mapping rows, got %d", total)
		}

		receivers, err = startReceivers()
		if err != nil {
			return err
		}
		spec.OSCPort = receivers.oscPort
		spec.WebhookURL = receivers.webhookURL
		spec.WebPort, err = reserveFreePort()
		if err != nil {
			return err
		}
		spec.ControlPort, err = reserveFreePort()
		if err != nil {
			return err
		}
		result.Spec = spec
		if spec.SampleMS <= 0 {
			spec.SampleMS = 1000
		}
		specPath := filepath.Join(spec.WorkDir, "run-spec.json")
		if err := writeSpec(specPath, spec); err != nil {
			return err
		}
		child, err = startChild(specPath, filepath.Join(spec.WorkDir, "server.stderr"), spec.GoMaxProcs)
		if err != nil {
			return fmt.Errorf("%w: %s", err, readFileTail(filepath.Join(spec.WorkDir, "server.stderr"), 8192))
		}
		control = newControlClient(spec.ControlPort)
		if err := waitHealthy(control, 20*time.Second); err != nil {
			return err
		}
		fresh, err := control.getState(true)
		if err != nil {
			return err
		}
		result.Fresh = &fresh

		if spec.PrefillPresence > 0 {
			// Filling 100,000 unique present entries one-by-one while the web
			// consumer is enabled makes every new entry compute and marshal a
			// top-N presence snapshot even with no clients. Disable only that
			// broadcast path during fixture setup so the full-cache initial
			// state can be reached; re-enable it before warm-up and measurement.
			if err := control.post("/web-enabled", map[string]any{"enabled": false}); err != nil {
				return err
			}
			request := genRequest{
				Mode: "presence_fill", Count: int64(spec.PrefillPresence),
				Profile: spec.Profile, Seed: spec.Generation.Seed + 1000,
				PoolSize: spec.Generation.PoolSize,
			}
			if err := control.post("/generate", request); err != nil {
				return err
			}
			if err := waitGeneratorDone(control, 120*time.Second); err != nil {
				return fmt.Errorf("prefill: %w", err)
			}
			if _, err := waitEngineDrained(control, 90*time.Second); err != nil {
				return fmt.Errorf("prefill drain: %w", err)
			}
			st, err := control.getState(false)
			if err != nil {
				return err
			}
			result.PrefillResult = st.LastResult
			if err := control.post("/web-enabled", map[string]any{"enabled": true}); err != nil {
				return err
			}
			warm := genRequest{
				Mode: "warm_web", Count: 3000, Profile: spec.Profile, Seed: spec.Generation.Seed + 2000,
				PoolSize: spec.Generation.PoolSize,
			}
			if err := control.post("/generate", warm); err != nil {
				return err
			}
			if err := waitGeneratorDone(control, 60*time.Second); err != nil {
				return fmt.Errorf("warm web: %w", err)
			}
			if _, err := waitEngineDrained(control, 60*time.Second); err != nil {
				return fmt.Errorf("warm web drain: %w", err)
			}
			if err := waitWebhookIdle(control, 15*time.Second); err != nil {
				return fmt.Errorf("prefill webhook drain: %w", err)
			}
			time.Sleep(200 * time.Millisecond)
		}

		info, err := getInfo(control)
		if err != nil {
			return err
		}
		clients = &runClients{}
		clients.dg, err = dialDGLabMock(spec.WebPort, info["dglab_target"])
		if err != nil {
			return err
		}
		if err := waitDGLabDevice(control, 15*time.Second); err != nil {
			return err
		}
		clients.ws, err = connectWSClients(spec.WebPort, spec.WSClients)
		if err != nil {
			return err
		}
		result.Loadgen.WSRequested = spec.WSClients
		result.Loadgen.WSConnected = int(clients.ws.connected.Load())
		if spec.WSClients == 1 && result.Loadgen.WSConnected != 1 {
			return fmt.Errorf("overlay websocket client did not connect")
		}
		if spec.WSClients <= 32 {
			if _, err := waitConnected(control, spec.WSClients, 30*time.Second); err != nil {
				return err
			}
		} else {
			time.Sleep(2 * time.Second)
		}
		if err := clients.ws.waitSnapshots(120 * time.Second); err != nil {
			return err
		}

		before, err := control.getState(true)
		if err != nil {
			return err
		}
		// Capture load-generator baselines after prefill so deltas describe only
		// the measured generation phase.
		loadBaseline := loadgenResult{
			WSFrames: clients.ws.frames.Load(), WSBytes: clients.ws.bytes.Load(),
			WSErrors: clients.ws.errors.Load(), OSCPackets: receivers.oscPackets.Load(),
			WebhookRequests: receivers.hookRequests.Load(), DGLabOperations: clients.dg.ops.Load(),
			ParentCPUSec: readParentCPUSeconds(),
		}
		result.Before = &before
		result.SetupMS = time.Since(startedSetup).Milliseconds()

		runStart := time.Now()
		if err := control.post("/generate", spec.Generation); err != nil {
			return err
		}
		hardDeadline := runStart.Add(time.Duration(spec.Generation.DurationMS)*time.Millisecond + 150*time.Second)
		var afterGenerate *state
		for {
			st, err := control.getState(false)
			if err != nil {
				return fmt.Errorf("poll state: %w", err)
			}
			elapsed := time.Since(runStart)
			result.Timeline = append(result.Timeline, timelinePoint{ElapsedMS: elapsed.Milliseconds(), State: st})
			if !st.Running {
				copy := st
				afterGenerate = &copy
				break
			}
			if time.Now().After(hardDeadline) {
				return fmt.Errorf("generation did not finish before deadline")
			}
			time.Sleep(time.Duration(spec.SampleMS) * time.Millisecond)
		}
		result.AfterGenerate = afterGenerate
		result.RunMS = time.Since(runStart).Milliseconds()
		if _, err := waitEngineDrained(control, 45*time.Second); err != nil {
			return fmt.Errorf("measured drain: %w", err)
		}
		_ = waitWebhookIdle(control, 8*time.Second)
		time.Sleep(500 * time.Millisecond)
		final, err := control.getState(true)
		if err != nil {
			return err
		}
		result.AfterSettled = &final
		copyFinal := final
		result.Final = &copyFinal

		result.Loadgen.WSFrames = clients.ws.frames.Load() - loadBaseline.WSFrames
		result.Loadgen.WSBytes = clients.ws.bytes.Load() - loadBaseline.WSBytes
		result.Loadgen.WSErrors = clients.ws.errors.Load() - loadBaseline.WSErrors
		result.Loadgen.OSCPackets = receivers.oscPackets.Load() - loadBaseline.OSCPackets
		result.Loadgen.WebhookRequests = receivers.hookRequests.Load() - loadBaseline.WebhookRequests
		result.Loadgen.DGLabOperations = clients.dg.ops.Load() - loadBaseline.DGLabOperations
		result.Loadgen.ParentCPUSec = readParentCPUSeconds() - loadBaseline.ParentCPUSec
		return nil
	}()

	result.FinishedAt = time.Now()
	cleanup()
	child = nil
	if runErr == nil && outPath != "" {
		raw, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return result, err
		}
		if err := os.WriteFile(outPath, raw, 0o644); err != nil {
			return result, err
		}
	}
	if runErr != nil {
		return result, runErr
	}
	if !quiet {
		printSummary(result)
	}
	return result, nil
}

func waitHealthy(control *controlClient, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		response, err := control.http.Get(control.base + "/health")
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				return nil
			}
			last = fmt.Errorf("health returned %s", response.Status)
		} else {
			last = err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("control health check failed: %v", last)
}

func getInfo(control *controlClient) (map[string]string, error) {
	response, err := control.http.Get(control.base + "/info")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var raw map[string]any
	if err := json.NewDecoder(response.Body).Decode(&raw); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for key, value := range raw {
		out[key] = fmt.Sprint(value)
	}
	return out, nil
}

func waitGeneratorDone(control *controlClient, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := control.getState(false)
		if err == nil && !st.Running && st.LastResult != nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("generator did not finish")
}

func waitEngineDrained(control *controlClient, timeout time.Duration) (state, error) {
	deadline := time.Now().Add(timeout)
	var last state
	for time.Now().Before(deadline) {
		st, err := control.getState(false)
		if err != nil {
			return last, err
		}
		last = st
		if !st.Running && st.Engine.TotalOut >= st.Engine.TotalIn {
			return st, nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	return last, fmt.Errorf("engine did not drain: in=%d out=%d", last.Engine.TotalIn, last.Engine.TotalOut)
}

func waitWebhookIdle(control *controlClient, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last int
	for time.Now().Before(deadline) {
		st, err := control.getState(false)
		if err == nil {
			last = st.Webhook.Queued
			if last == 0 {
				return nil
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	return fmt.Errorf("webhook queue did not drain, queued=%d", last)
}

func waitDGLabDevice(control *controlClient, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := control.getState(false)
		if err == nil && len(st.DGLab.Devices) > 0 {
			return nil
		}
		time.Sleep(30 * time.Millisecond)
	}
	return fmt.Errorf("dglab mock device did not register")
}

func printSummary(result runResult) {
	if result.Before != nil && result.AfterGenerate != nil && result.AfterSettled != nil {
		accepted := result.AfterSettled.Engine.TotalIn - result.Before.Engine.TotalIn
		processed := result.AfterSettled.Engine.TotalOut - result.Before.Engine.TotalOut
		seconds := float64(result.RunMS) / 1000.0
		if result.AfterGenerate.LastResult != nil && result.AfterGenerate.LastResult.ElapsedMS > 0 {
			seconds = float64(result.AfterGenerate.LastResult.ElapsedMS) / 1000.0
		}
		fmt.Printf("%s: processed=%d accepted=%d offered=%d elapsed=%.2fs rate=%.0f/s rss=%.1fMiB\n",
			result.Name, processed, accepted, result.AfterGenerate.Offered, seconds,
			float64(processed)/seconds, float64(result.AfterSettled.Memory.RSS)/(1<<20))
		return
	}
}
