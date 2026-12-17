package main

import (
	"time"
)

type timelinePoint struct {
	ElapsedMS int64 `json:"elapsed_ms"`
	State     state `json:"state"`
}

type loadgenResult struct {
	WSRequested     int     `json:"ws_requested"`
	WSConnected     int     `json:"ws_connected"`
	WSFrames        uint64  `json:"ws_frames"`
	WSBytes         uint64  `json:"ws_bytes"`
	WSErrors        uint64  `json:"ws_errors"`
	OSCPackets      uint64  `json:"osc_packets"`
	WebhookRequests uint64  `json:"webhook_requests"`
	DGLabOperations uint64  `json:"dglab_operations"`
	ParentCPUSec    float64 `json:"parent_cpu_seconds"`
}

type runResult struct {
	Name       string    `json:"name"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Spec       runSpec   `json:"spec"`
	Prep       struct {
		MappingsTotal int `json:"mappings_total"`
		ActiveKeys    int `json:"active_keys"`
	} `json:"prep"`
	Host          map[string]string `json:"host"`
	Fresh         *state            `json:"fresh,omitempty"`
	Before        *state            `json:"before,omitempty"`
	AfterGenerate *state            `json:"after_generate,omitempty"`
	AfterSettled  *state            `json:"after_settled,omitempty"`
	Final         *state            `json:"final,omitempty"`
	Timeline      []timelinePoint   `json:"timeline"`
	Loadgen       loadgenResult     `json:"loadgen"`
	PrefillResult *genResult        `json:"prefill_result,omitempty"`
	PrefillError  string            `json:"prefill_error,omitempty"`
	SetupMS       int64             `json:"setup_ms"`
	RunMS         int64             `json:"run_ms"`
}
