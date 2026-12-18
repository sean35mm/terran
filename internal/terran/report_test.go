package terran

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func reportFor(t *testing.T, args string) Report {
	t.Helper()
	result, err := NewReporter("dev").Report(t.Context(), []byte(args))
	if err != nil || result.HistoryUnavailable {
		t.Fatalf("report %s: %+v %v", args, result, err)
	}
	data, _ := json.Marshal(result)
	if strings.Contains(string(data), os.Getenv("HOME")) || strings.Contains(string(data), "private-marker") {
		t.Fatal("report exposed private data")
	}
	return result
}

func TestReportBeforeEnrollment(t *testing.T) {
	home, _ := testEnvironment(t)
	row := reportFor(t, `{"refresh":true}`).Devices[0]
	if row.Enrollment != "not_enrolled" || row.Platform != runtime.GOOS || row.Architecture != runtime.GOARCH || row.TerranVersion != "dev" || row.Checks[0].Observation != nil {
		t.Fatalf("fresh home: %+v", row)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatal("inspection wrote setup state")
	}
	paths, _ := ResolvePaths()
	if err := atomicJSON(paths.ConfigFile, struct{}{}); err != nil {
		t.Fatal(err)
	}
	row = reportFor(t, `{"refresh":true}`).Devices[0]
	if row.Enrollment != "unknown" || row.Checks[0].Reason != CodeUnsafeState {
		t.Fatalf("unsafe: %+v", row)
	}
}

func rosterFixture(t *testing.T, devices string, projects ...project) Paths {
	t.Helper()
	paths, err := ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := LoadEnrollment(paths)
	if err != nil {
		t.Fatal(err)
	}
	r := roster{SchemaVersion: 1, LocalID: "a", EnrollmentID: enrollment.CommandCenterID, Projects: projects}
	if err := json.Unmarshal([]byte(devices), &r.Devices); err != nil {
		t.Fatal(err)
	}
	if err := atomicJSON(filepath.Join(paths.ConfigDir, "fleet.json"), r); err != nil {
		t.Fatal(err)
	}
	return paths
}

func peerReply(cc CommandCenter) []byte {
	data, _ := json.Marshal(MachineSummary{Name: cc.Name, Platform: cc.Platform, Local: true, Reachable: true, TerranVersion: "0.4.6", Clean: true, Held: 1})
	return data
}

func TestReportVisibilityHistoryAndRecovery(t *testing.T) {
	fleetEnvironment(t, fleetInventory)
	paths := rosterFixture(t, `[{"id":"d"},{"id":"c","legacy_name":"cc3"},{"id":"b","legacy_name":"cc2"}]`)
	if err := os.WriteFile(paths.Receipt, []byte("private-marker"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	offline := false
	stubSSH(t, func(ctx context.Context, cc CommandCenter, args ...string) ([]byte, error) {
		calls.Add(1)
		if cc.Name != "cc2" && cc.Name != "cc3" {
			t.Errorf("hidden peer: %s", cc.Name)
		}
		if offline && cc.Name == "cc3" {
			return []byte("private-marker"), context.DeadlineExceeded
		}
		return peerReply(cc), nil
	})
	for _, bad := range []string{`"device_ids":["cc4","b"]`, `"device_ids":["b","b"]`, `"device_ids":null`, `"DEVICE_IDS":[]`, `"device_ids":[],"device_ids":["b"]`, `"requirements":[{"capability":"invalid"}]`, `"refresh":false`, `"task":{}`, `"path":"private-marker"`} {
		if _, err := NewReporter("dev").Report(t.Context(), []byte(`{"refresh":true,`+bad+`}`)); err == nil || strings.Contains(err.Error(), "private-marker") {
			t.Fatalf("accepted or echoed %s", bad)
		}
	}
	if len(reportFor(t, `{"refresh":true,"device_ids":[]}`).Devices) != 0 || len(reportFor(t, `{}`).Devices) != 4 || calls.Load() != 0 {
		t.Fatal("empty selection, invalid request or inventory contacted a peer")
	}
	rows := reportFor(t, `{"refresh":true}`).Devices
	if calls.Load() != 2 || len(rows) != 4 || rows[0].Checks[0].Reason != CodeReceiptInvalid || rows[1].Checks[0].Observation.Configuration.Held != 1 || rows[2].ID != "c" || rows[3].Checks[0].Reason != "no_binding" {
		t.Fatalf("unexpected reports: %+v", rows)
	}
	when := rows[2].Checks[0].Observation.At
	offline = true
	const onlyC = `{"refresh":true,"device_ids":["c"]}`
	c := reportFor(t, onlyC).Devices[0].Checks[0]
	if c.Fresh || c.Reason != "timeout" || c.Change != "lost_visibility" || c.Observation.At != when {
		t.Fatalf("timeout replaced observation: %+v", c)
	}
	c = reportFor(t, `{"device_ids":["c"]}`).Devices[0].Checks[0]
	if calls.Load() != 3 || c.Fresh || c.Attempt.Outcome != "timeout" || c.Observation.At != when {
		t.Fatalf("stale observation: %+v", c)
	}
	offline = false
	if c := reportFor(t, onlyC).Devices[0].Checks[0]; !c.Fresh || !c.Observation.At.After(when) || c.Change != "unchanged" {
		t.Fatalf("recovery: %+v", c)
	}
	rosterFixture(t, `[{"id":"d"},{"id":"c"},{"id":"b","legacy_name":"cc2"}]`)
	reportFor(t, onlyC)
	rosterFixture(t, `[{"id":"d"},{"id":"c","legacy_name":"cc3"},{"id":"b","legacy_name":"cc2"}]`)
	rows = reportFor(t, `{}`).Devices
	if rows[2].Checks[0].Observation != nil || rows[1].Checks[0].Observation == nil {
		t.Fatal("revocation must forget only the revoked peer")
	}
	rosterFixture(t, `[{"id":"c","legacy_name":"cc2"}]`)
	if c := reportFor(t, `{"device_ids":["c"]}`).Devices[0].Checks[0]; c.Observation != nil || c.Attempt != nil {
		t.Fatal("history survived rebinding")
	}
}

func TestReportTask(t *testing.T) {
	root, head, _ := preflightFixture(t)
	overlay := writeOverlay(t, filepath.Join(filepath.Dir(root), "overlay"), nil, nil, false)
	if err := os.WriteFile(filepath.Join(overlay, inventoryFile), []byte(fleetInventory), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Enroll(root, "cc1", overlay, false); err != nil {
		t.Fatal(err)
	}
	stubSSH(t, func(context.Context, CommandCenter, ...string) ([]byte, error) {
		t.Error("SSH summary cannot prove readiness")
		return nil, nil
	})
	p := project{ID: "app", Revision: head, MinimumGo: "1.24.0", Checkout: root, Permission: "allowed"}
	const devices = `[{"id":"b","legacy_name":"cc2"},{"id":"c"}]`
	rosterFixture(t, devices, p)
	args := fmt.Sprintf(`{"refresh":true,"task":{"activity":"go.test.linux","project_id":"app","revision":%q}}`, head)
	r := reportFor(t, args)
	if len(r.Devices) != 3 || !r.Incomplete || r.Devices[1].Checks[0].Reason != "unsupported_on_peer" || r.Devices[2].Fit != "unknown" {
		t.Fatalf("unsupported peers: %+v", r)
	}
	if runtime.GOOS != "linux" {
		local := r.Devices[0]
		if local.Fit != "blocked" || local.Checks[1].Reason != "wrong_os" || local.Checks[2].Attempt != nil || r.Placement.Result != "none" {
			t.Fatalf("non-Linux host: %+v", r)
		}
		return
	}
	if stableGo.MatchString(strings.TrimPrefix(runtime.Version(), "go")) && (r.Placement.DeviceID != "a" || r.Placement.Route != "local" || r.Devices[0].Fit != "ready") {
		t.Fatalf("local: %+v", r)
	}
	cached := reportFor(t, strings.Replace(args, "true", "false", 1))
	if cached.Placement.Reason != "refresh_required" || cached.Devices[0].Fit != "unknown" || cached.Devices[0].Checks[2].Observation == nil {
		t.Fatalf("cached: %+v", cached)
	}
	p.Permission = "needs_approval"
	rosterFixture(t, devices, p)
	if r := reportFor(t, args); r.Placement.Result != "none" || r.Devices[0].Permission != "needs_approval" {
		t.Fatal("permission lost")
	}
	p.Permission = "allowed"
	rosterFixture(t, devices, p)
	t.Setenv("PATH", t.TempDir())
	if r := reportFor(t, args); r.Devices[0].Fit != "blocked" || r.Devices[0].Checks[3].Reason != "runtime_missing" || r.Placement.Result != "none" {
		t.Fatalf("missing go: %+v", r)
	}
	if _, err := NewReporter("dev").Report(t.Context(), []byte(strings.Replace(args, head, strings.Repeat("0", 40), 1))); err == nil || err.Error() != "task_unresolved" {
		t.Fatalf("unreviewed revision: %v", err)
	}
}

// Simulate the evidence from independent native observers. Legacy SSH has
// no such observations; TestReportTask checks that distinction on the wire.
func TestPlacementNeedsCompleteEvidenceOnOnePermittedRoute(t *testing.T) {
	q := reportRequest{Task: &Task{Activity: "go.test.linux"}}
	worker := func(id, goVersion string) DeviceReport {
		row := DeviceReport{ID: id, Route: "local", Permission: "allowed"}
		values := []string{"native_go", "linux", "match", goVersion}
		for i, name := range q.capabilities() {
			row.Checks = append(row.Checks, Evidence{Capability: name, Fresh: true, Observation: &Observation{Value: values[i]}})
		}
		return row
	}
	assess := func(devices ...DeviceReport) Report {
		r := Report{Refresh: true, Task: q.Task, MinimumGo: "1.24.0", Devices: devices}
		r.assess()
		return r
	}
	offline := worker("c", "1.25.0")
	for i := range offline.Checks {
		offline.Checks[i].Fresh = false
		offline.Checks[i].Reason = "timeout"
	}
	r := assess(worker("a", "1.24.0"), worker("b", "1.9.1"), offline, DeviceReport{ID: "d", Route: "inventory"})
	for i, want := range []string{"ready", "blocked", "unknown", "unknown"} {
		if r.Devices[i].Fit != want {
			t.Fatalf("%d: %+v", i, r.Devices[i])
		}
	}
	if !r.Incomplete || r.Placement.DeviceID != "a" || r.Devices[1].Checks[3].Reason != "below_minimum" {
		t.Fatalf("placement: %+v", r)
	}
	a, b := worker("a", "1.25.0"), worker("b", "1.24.1")
	if assess(a, b).Placement.Result != "tie" {
		t.Fatal("roster order broke a tie")
	}
	a.Permission = "needs_approval"
	b.Checks = b.Checks[:3]
	if assess(a, b).Placement.Result != "none" {
		t.Fatal("mixed permission or evidence from separate devices")
	}
}

func TestReportDiscardsRevokedRead(t *testing.T) {
	fleetEnvironment(t, fleetInventory)
	paths := rosterFixture(t, `[{"id":"b","legacy_name":"cc2"},{"id":"c","legacy_name":"cc3"}]`)
	r := NewReporter("dev")
	r.slots = make(chan struct{}, 1)
	var calls atomic.Int32
	stubSSH(t, func(ctx context.Context, cc CommandCenter, args ...string) ([]byte, error) {
		if calls.Add(1) > 1 {
			t.Error("started another probe after revocation")
			return nil, context.Canceled
		}
		if err := os.Remove(filepath.Join(paths.ConfigDir, "fleet.json")); err != nil {
			t.Error(err)
		}
		return peerReply(cc), nil
	})
	if _, err := r.Report(t.Context(), []byte(`{"refresh":true}`)); err != scopeChanged {
		t.Fatalf("revoked: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.StateDir, "observations.json")); !os.IsNotExist(err) {
		t.Fatal("stored a revoked result")
	}
}

func TestReportSharesOnlyOverlappingRefreshes(t *testing.T) {
	fleetEnvironment(t, fleetInventory)
	rosterFixture(t, `[{"id":"b","legacy_name":"cc2"},{"id":"c","legacy_name":"cc3"},{"id":"d","legacy_name":"cc4"},{"id":"e","legacy_name":"cc5"}]`)
	var calls atomic.Int32
	release := make(chan struct{})
	stubSSH(t, func(ctx context.Context, cc CommandCenter, args ...string) ([]byte, error) {
		calls.Add(1)
		select {
		case <-release:
			return peerReply(cc), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	r := NewReporter("dev")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 5)
	for i := 0; i < 5; i++ {
		child := t.Context()
		if i == 0 {
			child = ctx
		}
		go func() {
			out, err := r.Report(child, []byte(`{"refresh":true}`))
			if err == nil && (len(out.Devices) != 5 || out.Incomplete || out.HistoryUnavailable) {
				err = fmt.Errorf("incomplete: %+v", out)
			}
			done <- err
		}()
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		readers := 0
		r.mu.Lock()
		for _, f := range r.active {
			readers += f.readers
		}
		r.mu.Unlock()
		if readers == 5 && calls.Load() == 4 {
			break
		}
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("refreshes failed to overlap")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; err != context.Canceled {
		t.Fatal(err)
	}
	close(release)
	for range 4 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 4 {
		t.Fatal("duplicated checks")
	}
}
