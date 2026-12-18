package terran

import (
	"context"
	"encoding/json"
	"errors"
	"go/version"
	"runtime"
	"sync"
	"time"
)

// Report has its own wire format. Neither the CLI nor SSH uses this schema.
type Report struct {
	SchemaVersion      int            `json:"schema_version"`
	Observer           string         `json:"observer"`
	EvaluatedAt        time.Time      `json:"evaluated_at"`
	Refresh            bool           `json:"refresh"`
	Task               *Task          `json:"task,omitempty"`
	MinimumGo          string         `json:"minimum_go,omitempty"`
	Requirements       []Requirement  `json:"requirements,omitempty"`
	Devices            []DeviceReport `json:"devices"`
	Incomplete         bool           `json:"incomplete"`
	HistoryUnavailable bool           `json:"history_unavailable,omitempty"`
	Placement          *Placement     `json:"placement,omitempty"`
}

type DeviceReport struct {
	ID            string     `json:"id"`
	Route         string     `json:"route"`
	Platform      string     `json:"platform,omitempty"`
	Architecture  string     `json:"architecture,omitempty"`
	TerranVersion string     `json:"terran_version,omitempty"`
	Enrollment    string     `json:"enrollment"`
	Checks        []Evidence `json:"checks"`
	Fit           string     `json:"fit,omitempty"`
	Permission    string     `json:"permission,omitempty"`
}

type Placement struct {
	Result   string   `json:"result"`
	DeviceID string   `json:"device_id,omitempty"`
	Route    string   `json:"route,omitempty"`
	Choices  []string `json:"choices,omitempty"`
	Reason   string   `json:"reason,omitempty"`
}

type Attempt struct {
	Started time.Time `json:"started"`
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
}

type Observation struct {
	At            time.Time      `json:"at"`
	Value         string         `json:"value,omitempty"`
	Configuration *Configuration `json:"configuration,omitempty"`
	TerranVersion string         `json:"terran_version,omitempty"`
}

type Evidence struct {
	Capability  string       `json:"capability"`
	Attempt     *Attempt     `json:"attempt,omitempty"`
	Observation *Observation `json:"observation,omitempty"`
	Fresh       bool         `json:"fresh"`
	Result      string       `json:"result"`
	Reason      string       `json:"reason,omitempty"`
	Change      string       `json:"change,omitempty"`
}

type Reporter struct {
	version string
	slots   chan struct{}
	mu      sync.Mutex
	active  map[string]*refresh
}

type refresh struct {
	readers int
	done    chan struct{}
	cancel  context.CancelFunc
	report  Report
	err     error
}

func NewReporter(buildVersion string) *Reporter {
	return &Reporter{version: buildVersion, slots: make(chan struct{}, 4), active: make(map[string]*refresh)}
}

// Report resolves the entire selection before reading history or contacting
// any computer. Only identical, overlapping refreshes share work.
func (r *Reporter) Report(ctx context.Context, raw json.RawMessage) (Report, error) {
	q, err := parseReportRequest(raw)
	if err != nil {
		return Report{}, err
	}
	s, err := resolveScope(q)
	if err != nil {
		return Report{}, err
	}
	if ctx.Err() != nil {
		return Report{}, ctx.Err()
	}
	if !q.Refresh || len(s.devices) == 0 {
		return r.collect(ctx, s, q)
	}
	args, _ := json.Marshal(q)
	key := s.digest + string(args)
	r.mu.Lock()
	f := r.active[key]
	if f == nil {
		work, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		f = &refresh{done: make(chan struct{}), cancel: cancel}
		r.active[key] = f
		go func() {
			defer cancel()
			f.report, f.err = r.collect(work, s, q)
			r.mu.Lock()
			if r.active[key] == f {
				delete(r.active, key)
			}
			close(f.done)
			r.mu.Unlock()
		}()
	}
	f.readers++
	r.mu.Unlock()
	select {
	case <-f.done:
		return f.report, f.err
	case <-ctx.Done():
		r.mu.Lock()
		f.readers--
		if f.readers == 0 && r.active[key] == f {
			delete(r.active, key)
			f.cancel()
		}
		r.mu.Unlock()
		return Report{}, ctx.Err()
	}
}

func (r *Reporter) collect(ctx context.Context, s scope, q reportRequest) (Report, error) {
	out := Report{
		SchemaVersion: 1, Observer: "local", Refresh: q.Refresh,
		Task: q.Task, MinimumGo: s.project.MinimumGo, Requirements: q.Requirements,
		Devices: make([]DeviceReport, len(s.devices)),
	}
	var wg sync.WaitGroup
	for i, d := range s.devices {
		wg.Add(1)
		go func() { defer wg.Done(); out.Devices[i] = r.inspect(ctx, s, q, d) }()
	}
	wg.Wait()
	if ctx.Err() == context.Canceled {
		return Report{}, ctx.Err()
	}
	if len(out.Devices) > 0 && s.localError == "" {
		if err := s.history(q, &out); err != nil {
			if errors.Is(err, scopeChanged) {
				return Report{}, err
			}
			out.HistoryUnavailable = true
		}
	}
	if !s.current(q) {
		return Report{}, scopeChanged
	}
	out.EvaluatedAt = time.Now().UTC()
	out.assess()
	return out, nil
}

var scopeChanged = errors.New("scope_changed")

func (s scope) current(q reportRequest) bool {
	next, err := resolveScope(q)
	return err == nil && s.digest == next.digest
}

func (q reportRequest) capabilities() []string {
	if q.Task != nil {
		return []string{"executor.available", "environment.os", "checkout.matches", "go.active"}
	}
	if len(q.Requirements) > 0 {
		return []string{"environment.os"}
	}
	return []string{"configuration"}
}

func (r *Reporter) inspect(ctx context.Context, s scope, q reportRequest, d device) DeviceReport {
	row := DeviceReport{ID: d.ID, Route: d.Route, Enrollment: "unknown"}
	switch d.Route {
	case "local":
		row.Platform, row.Architecture, row.TerranVersion = runtime.GOOS, runtime.GOARCH, r.version
		switch s.localError {
		case "":
			row.Enrollment = "enrolled"
		case CodeNotEnrolled:
			row.Enrollment = "not_enrolled"
		}
	case "legacy":
		row.Platform = d.Peer.Platform
	}
	if q.Task != nil {
		row.Permission = "undetermined"
		if d.Route == "local" && s.localError == "" {
			row.Permission = s.project.Permission
		}
	}
	capabilities := q.capabilities()
	reason := ""
	switch {
	case d.Route == "inventory":
		reason = "no_binding"
	case d.Route == "legacy" && capabilities[0] != "configuration":
		reason = "unsupported_on_peer"
	case d.Route == "local" && s.localError != "" && (s.localError != CodeNotEnrolled || capabilities[0] != "environment.os"):
		reason = s.localError
	case row.Permission == "denied":
		reason = "denied"
	case !q.Refresh:
		reason = "refresh_required"
	case d.Route == "legacy":
		select {
		case r.slots <- struct{}{}:
			defer func() { <-r.slots }()
			// A peer may have lost authorization while waiting for a slot.
			if !s.current(q) {
				reason = "scope_changed"
			}
		case <-ctx.Done():
		}
	}
	if ctx.Err() != nil {
		reason = "not_started"
	}
	if reason != "" {
		for _, c := range capabilities {
			row.Checks = append(row.Checks, Evidence{Capability: c, Result: "unknown", Reason: reason})
		}
		return row
	}
	start := time.Now().UTC()
	record := func(capability string, obs Observation, reason string) {
		now := time.Now().UTC()
		e := Evidence{Capability: capability, Attempt: &Attempt{Started: start, At: now, Outcome: "observed"}, Result: "observed"}
		if ctx.Err() != nil {
			reason = "timeout"
		}
		if reason != "" {
			e.Attempt.Outcome, e.Result, e.Reason = reason, "unknown", reason
		} else {
			obs.At = now
			e.Observation = &obs
			e.Fresh = true
		}
		row.Checks = append(row.Checks, e)
	}
	switch {
	case d.Route == "legacy":
		counts, v, reason := peerConfiguration(ctx, d.Peer)
		record("configuration", Observation{Configuration: &counts, TerranVersion: v}, reason)
	case q.Task != nil && runtime.GOOS != "linux":
		// The target OS already rules out this task. Don't inspect the project.
		for _, c := range capabilities {
			if c == "environment.os" {
				record(c, Observation{Value: runtime.GOOS}, "")
			} else {
				row.Checks = append(row.Checks, Evidence{Capability: c, Result: "unknown", Reason: "not_started"})
			}
		}
	case q.Task != nil:
		// The only bound executor is native Go in this process's environment.
		// Its executable and compiler must both be usable in this checkout.
		checkout, tool := localPreflight(ctx, s.project.Checkout, s.project.Revision)
		switch {
		case stableGo.MatchString(tool):
			record("executor.available", Observation{Value: "native_go"}, "")
		case tool == "missing":
			record("executor.available", Observation{Value: "unavailable"}, "")
		default:
			record("executor.available", Observation{}, "executor_unverified")
		}
		record("environment.os", Observation{Value: runtime.GOOS}, "")
		if checkout == "unknown" || checkout == "context_changed" {
			reason = checkout
		}
		record("checkout.matches", Observation{Value: checkout}, reason)
		if checkout != "match" {
			row.Checks = append(row.Checks, Evidence{Capability: "go.active", Result: "unknown", Reason: "checkout_unverified"})
		} else {
			if tool != "missing" && !stableGo.MatchString(tool) {
				reason = "toolchain_unverified"
			}
			record("go.active", Observation{Value: tool}, reason)
		}
	case len(q.Requirements) > 0:
		record("environment.os", Observation{Value: runtime.GOOS}, "")
	default:
		counts, err := configurationCounts(s.paths, s.enrollment)
		if err != nil {
			reason, _ = ErrorCode(err)
		}
		record("configuration", Observation{Configuration: &counts, TerranVersion: r.version}, reason)
	}
	return row
}

func (out *Report) assess() {
	var eligible []Placement
	required := reportRequest{Task: out.Task, Requirements: out.Requirements}.capabilities()
	for i := range out.Devices {
		row := &out.Devices[i]
		if out.Task != nil || len(out.Requirements) > 0 {
			row.Fit = "unknown"
		}
		passed := 0
		for j := range row.Checks {
			c := &row.Checks[j]
			if !out.Refresh || !c.Fresh || c.Observation == nil || j >= len(required) || c.Capability != required[j] {
				out.Incomplete = true
				continue
			}
			if c.Capability == "configuration" {
				continue
			}
			v := c.Observation.Value
			switch c.Capability {
			case "executor.available":
				if v != "native_go" {
					c.Reason = "executor_unavailable"
				}
			case "environment.os":
				want := "linux"
				if len(out.Requirements) > 0 {
					want = out.Requirements[0].Equals
				}
				if v != want {
					c.Reason = "wrong_os"
				}
			case "checkout.matches":
				if v != "match" {
					c.Reason = v
				}
			case "go.active":
				if v == "missing" {
					c.Reason = "runtime_missing"
				} else if version.Compare("go"+v, "go"+out.MinimumGo) < 0 {
					c.Reason = "below_minimum"
				}
			}
			c.Result = "pass"
			if c.Reason != "" {
				c.Result = "fail"
				row.Fit = "blocked"
			} else {
				passed++
			}
		}
		if len(row.Checks) != len(required) {
			out.Incomplete = true
		} else if passed == len(required) {
			row.Fit = "ready"
		}
		if row.Fit == "ready" && row.Permission == "allowed" {
			eligible = append(eligible, Placement{Result: "recommended", DeviceID: row.ID, Route: row.Route})
		}
	}
	if out.Task == nil {
		return
	}
	switch {
	case !out.Refresh:
		out.Placement = &Placement{Result: "none", Reason: "refresh_required"}
	case len(eligible) == 0:
		out.Placement = &Placement{Result: "none", Reason: "no_eligible_route"}
	case len(eligible) == 1:
		out.Placement = &eligible[0]
	default:
		out.Placement = &Placement{Result: "tie"}
		for _, p := range eligible {
			out.Placement.Choices = append(out.Placement.Choices, p.DeviceID)
		}
	}
}
