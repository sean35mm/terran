package terran

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"time"
)

type historyFile struct {
	SchemaVersion int                        `json:"schema_version"`
	Entries       map[string]json.RawMessage `json:"entries"`
}

type historyEntry struct {
	Attempt      *Attempt     `json:"attempt"`
	Observation  *Observation `json:"observation,omitempty"`
	MeasuredFrom time.Time    `json:"measured_from,omitzero"`
}

// Cache data can provide context but never evidence for a positive verdict.
// Decode only selected entries and never relay arbitrary strings from disk.
func (h historyEntry) valid(capability string) bool {
	if h.Attempt == nil || h.Attempt.Started.IsZero() || h.Attempt.At.IsZero() {
		return false
	}
	switch h.Attempt.Outcome {
	case "observed", "timeout", "incompatible_peer", CodeUnreachable, CodeUnsafeState,
		CodeOperational, CodeManifestInvalid, CodeOverlayUnavailable, CodeRepositoryMismatch,
		CodeReceiptInvalid, "unknown", "context_changed", "toolchain_unverified", "executor_unverified":
	default:
		return false
	}
	o := h.Observation
	if o == nil {
		return h.Attempt.Outcome != "observed"
	}
	if o.At.IsZero() || h.MeasuredFrom.IsZero() {
		return false
	}
	if capability == "configuration" {
		c := o.Configuration
		return o.Value == "" && summaryVersionPattern.MatchString(o.TerranVersion) && c != nil &&
			c.Held >= 0 && c.Drifted >= 0 && c.Blocked >= 0 && c.ToolsMissing >= 0 && (!c.Clean || c.Drifted+c.Blocked == 0)
	}
	if o.Configuration != nil || o.TerranVersion != "" {
		return false
	}
	switch capability {
	case "environment.os":
		return o.Value == "linux" || o.Value == "darwin"
	case "checkout.matches":
		return slices.Contains([]string{"match", "dirty_checkout", "wrong_revision", "missing_checkout"}, o.Value)
	case "go.active":
		return o.Value == "missing" || stableGo.MatchString(o.Value)
	case "executor.available":
		return o.Value == "native_go" || o.Value == "unavailable"
	}
	return false
}

func (s scope) history(q reportRequest, out *Report) error {
	// Serialize only the local merge, never the probes. A busy cache must not
	// stall a report or contend with apply's independent lock.
	if q.Refresh {
		dir, err := os.Open(s.paths.StateDir)
		if err != nil {
			return err
		}
		defer dir.Close()
		for tries := 0; ; tries++ {
			err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				break
			}
			if !errors.Is(err, syscall.EWOULDBLOCK) || tries == 50 {
				return err
			}
			time.Sleep(2 * time.Millisecond)
		}
		if !s.current(q) {
			return scopeChanged
		}
	}
	path := filepath.Join(s.paths.StateDir, "observations.json")
	var file historyFile
	data, _, err := readTrustedFile(path, "observations", 2<<20, 0600)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil && (DecodeObject(data, &file) != nil || file.SchemaVersion != 1 || file.Entries == nil) {
		return errors.New("invalid history")
	}
	if file.Entries == nil {
		file = historyFile{1, make(map[string]json.RawMessage)}
	}
	changed := false
	if q.Refresh {
		// Forget revoked bindings even on a refresh with no new attempts.
		allowed := make(map[string]bool, len(s.bindings))
		for _, binding := range s.bindings {
			allowed[binding] = true
		}
		for key := range file.Entries {
			binding, _, _ := strings.Cut(key, ":")
			if !allowed[binding] {
				delete(file.Entries, key)
				changed = true
			}
		}
	}
	for _, row := range out.Devices {
		id := row.ID
		if q.Task != nil {
			id += ":" + q.Task.ProjectID
		}
		binding, ok := s.bindings[id]
		if !ok {
			continue
		}
		for i := range row.Checks {
			c := &row.Checks[i]
			key := binding + ":" + c.Capability
			var h historyEntry
			if data, ok := file.Entries[key]; ok && (DecodeObject(data, &h) != nil || !h.valid(c.Capability)) {
				return errors.New("invalid observation")
			}
			if c.Attempt == nil {
				c.Attempt, c.Observation = h.Attempt, h.Observation
				continue
			}
			// A slow success may fill a gap left by a newer timeout, but
			// must not replace a newer measurement or attempt.
			if h.Attempt == nil || c.Attempt.Started.After(h.Attempt.Started) {
				h.Attempt = c.Attempt
			} else if !c.Fresh || !c.Attempt.Started.After(h.MeasuredFrom) {
				continue
			}
			if c.Fresh {
				c.Change = "first"
				if h.Observation != nil {
					old := *h.Observation
					old.At = c.Observation.At
					c.Change = "unchanged"
					if !reflect.DeepEqual(old, *c.Observation) {
						c.Change = "changed"
					}
				}
				h.Observation, h.MeasuredFrom = c.Observation, c.Attempt.Started
			} else if h.Observation != nil {
				c.Change, c.Observation = "lost_visibility", h.Observation
			}
			file.Entries[key], err = json.Marshal(h)
			if err != nil {
				return err
			}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return atomicJSON(path, file)
}
