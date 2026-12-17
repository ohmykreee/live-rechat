package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

type testReceivers struct {
	oscPort      int
	webhookURL   string
	oscPackets   atomic.Uint64
	hookRequests atomic.Uint64
	udp          *net.UDPConn
	httpServer   *http.Server
	httpListener net.Listener
}

func startReceivers() (*testReceivers, error) {
	r := &testReceivers{}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		return nil, err
	}
	_ = udp.SetReadBuffer(16 << 20)
	r.udp = udp
	r.oscPort = udp.LocalAddr().(*net.UDPAddr).Port
	go func() {
		buffer := make([]byte, 4096)
		for {
			_, _, readErr := udp.ReadFromUDP(buffer)
			if readErr != nil {
				return
			}
			r.oscPackets.Add(1)
		}
	}()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = udp.Close()
		return nil, err
	}
	r.httpListener = listener
	handler := http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body)
		_ = request.Body.Close()
		r.hookRequests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	r.httpServer = &http.Server{
		Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ErrorLog: log.New(io.Discard, "", 0),
	}
	r.webhookURL = "http://" + listener.Addr().String() + "/hook"
	go func() {
		_ = r.httpServer.Serve(listener)
	}()
	return r, nil
}

func (r *testReceivers) close() {
	if r == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = r.httpServer.Shutdown(ctx)
	cancel()
	if r.udp != nil {
		_ = r.udp.Close()
	}
}

func reserveFreePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return port, nil
}

type controlClient struct {
	base string
	http *http.Client
}

func newControlClient(port int) *controlClient {
	return &controlClient{
		base: fmt.Sprintf("http://127.0.0.1:%d", port),
		http: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *controlClient) getState(full bool) (state, error) {
	var out state
	path := c.base + "/state"
	if full {
		path += "?full=1"
	}
	response, err := c.http.Get(path)
	if err != nil {
		return out, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return out, fmt.Errorf("state returned %s: %s", response.Status, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(response.Body).Decode(&out); err != nil {
		return out, err
	}
	return out, nil
}

func (c *controlClient) post(path string, body any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(http.MethodPost, c.base+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("%s returned %s: %s", path, response.Status, strings.TrimSpace(string(responseBody)))
	}
	return nil
}

type childProcess struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
}

func startChild(specPath, stderrPath string, goMaxProcs int) (*childProcess, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	commandArgs := []string{"_server", "-spec", specPath}
	commandName := executable
	// Optional measurement-side CPU quota. Linux user scopes make it possible
	// to approximate the sustained vCPU budget of a shared cloud instance
	// without changing the application under test. Windows runs take the
	// unthrottled path because the variable is absent.
	if quota := os.Getenv("LRBENCH_CHILD_CPUQUOTA"); quota != "" {
		commandName = "systemd-run"
		commandArgs = []string{
			"--user", "--scope", "-q", "-p", "CPUQuota=" + quota, "--",
			executable, "_server", "-spec", specPath,
		}
	}
	cmd := exec.Command(commandName, commandArgs...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderrFile, err := os.Create(stderrPath)
	if err != nil {
		return nil, err
	}
	cmd.Stderr = stderrFile
	cmd.Env = append(os.Environ(), fmt.Sprintf("GOMAXPROCS=%d", goMaxProcs))
	if err := cmd.Start(); err != nil {
		_ = stderrFile.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	readyErr := make(chan error, 1)
	go func() {
		reader := bufio.NewReaderSize(stdout, 64*1024)
		for {
			line, readErr := reader.ReadString('\n')
			if strings.HasPrefix(line, "LRBENCH_READY ") {
				ready <- strings.TrimSpace(strings.TrimPrefix(line, "LRBENCH_READY "))
				go func() {
					_, _ = io.Copy(io.Discard, stdout)
				}()
				return
			}
			if readErr != nil {
				readyErr <- readErr
				return
			}
		}
	}()
	select {
	case <-ready:
		_ = stderrFile.Close()
		return &childProcess{cmd: cmd, cancel: cancel}, nil
	case <-readyErr:
		cancel()
		_ = stderrFile.Close()
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return nil, fmt.Errorf("child exited before ready, see stderr file")
	case <-time.After(90 * time.Second):
		cancel()
		_ = stderrFile.Close()
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return nil, fmt.Errorf("child readiness timed out")
	case <-ctx.Done():
		cancel()
		_ = stderrFile.Close()
		_ = cmd.Process.Kill()
		return nil, ctx.Err()
	}
}

func (c *childProcess) shutdown(control *controlClient) {
	if c == nil {
		return
	}
	if control != nil {
		_ = control.post("/shutdown", nil)
	}
	done := make(chan struct{})
	go func() {
		_ = c.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(25 * time.Second):
		_ = c.cmd.Process.Kill()
		<-done
	}
	if c.cancel != nil {
		c.cancel()
	}
}

func writeSpec(path string, spec runSpec) error {
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func readFileTail(path string, limit int64) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	start := info.Size() - limit
	if start < 0 {
		start = 0
	}
	_, _ = file.Seek(start, io.SeekStart)
	data, _ := io.ReadAll(file)
	return string(data)
}

func readParentCPUSeconds() float64 {
	return readProcCPUSeconds()
}
