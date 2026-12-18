package terran

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type reportRequest struct {
	DeviceIDs    []string      `json:"device_ids"`
	Refresh      bool          `json:"refresh"`
	Task         *Task         `json:"task"`
	Requirements []Requirement `json:"requirements"`
}

type Task struct {
	Activity  string `json:"activity"`
	ProjectID string `json:"project_id"`
	Revision  string `json:"revision"`
}

type Requirement struct {
	Capability string `json:"capability"`
	Equals     string `json:"equals"`
}

// The private roster is an allowlist. An inventory entry alone never grants
// an MCP client permission to see or contact a peer.
type roster struct {
	SchemaVersion int    `json:"schema_version"`
	LocalID       string `json:"local_id"`
	EnrollmentID  string `json:"enrollment_id"`
	Devices       []struct {
		ID         string `json:"id"`
		LegacyName string `json:"legacy_name,omitempty"`
	} `json:"devices,omitempty"`
	Projects []project `json:"projects,omitempty"`
}

type project struct {
	ID         string `json:"id"`
	Revision   string `json:"revision"`
	MinimumGo  string `json:"minimum_go"`
	Checkout   string `json:"checkout"`
	Permission string `json:"permission"`
}

type device struct {
	ID    string
	Route string
	Peer  CommandCenter
}

type scope struct {
	paths      Paths
	enrollment Enrollment
	localError string
	devices    []device
	project    project
	digest     string
	bindings   map[string]string
}

var (
	revisionPattern = regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`)
	stableGo        = regexp.MustCompile(`^1\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})$`)
	invalidRequest  = errors.New("invalid_request")
	invalidRoster   = errors.New("invalid_roster")
)

func parseReportRequest(raw json.RawMessage) (reportRequest, error) {
	var q reportRequest
	if len(raw) > 64<<10 || DecodeObject(raw, &q) != nil || len(q.Requirements) > 1 || len(q.DeviceIDs) > 128 {
		return q, invalidRequest
	}
	if t := q.Task; t != nil && (t.Activity != "go.test.linux" || !sshAliasPattern.MatchString(t.ProjectID) || !revisionPattern.MatchString(t.Revision)) {
		return q, invalidRequest
	}
	for _, r := range q.Requirements {
		if r.Capability != "environment.os" || (r.Equals != "linux" && r.Equals != "darwin") || (q.Task != nil && r.Equals != "linux") {
			return q, invalidRequest
		}
	}
	slices.Sort(q.DeviceIDs)
	for i, id := range q.DeviceIDs {
		if !sshAliasPattern.MatchString(id) || i > 0 && id == q.DeviceIDs[i-1] {
			return q, invalidRequest
		}
	}
	return q, nil
}

func safeReportDir(path string) bool {
	info, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist) || (err == nil && info.Mode().Perm() == 0700 && validateTrustedDirectory(path, "private directory") == nil)
}

func resolveScope(q reportRequest) (scope, error) {
	paths, err := ResolvePaths()
	if err != nil {
		return scope{}, errors.New(CodeUnsafeState)
	}
	s := scope{paths: paths}
	if !safeReportDir(paths.ConfigDir) {
		return s, errors.New(CodeUnsafeState)
	}
	s.enrollment, err = LoadEnrollment(paths)
	if err != nil {
		s.localError, _ = ErrorCode(err)
	} else if !sshAliasPattern.MatchString(s.enrollment.CommandCenterID) || !filepath.IsAbs(s.enrollment.RepositoryPath) {
		s.localError = CodeUnsafeState
	}
	if !safeReportDir(paths.StateDir) {
		s.localError = CodeUnsafeState
	}
	if s.localError == CodeNotEnrolled {
		if _, err := os.Lstat(paths.Receipt); !errors.Is(err, os.ErrNotExist) {
			s.localError = CodeUnsafeState
		}
	}

	var r roster
	data, _, err := readTrustedFile(filepath.Join(paths.ConfigDir, "fleet.json"), "fleet roster", inventoryLimit, 0600)
	switch {
	case errors.Is(err, os.ErrNotExist):
		r.LocalID = "local"
		if s.localError == "" {
			r.LocalID = s.enrollment.CommandCenterID
		}
	case err != nil || DecodeObject(data, &r) != nil || r.SchemaVersion != 1 || !sshAliasPattern.MatchString(r.LocalID) || len(r.Devices) > 127 || len(r.Projects) > 64:
		return s, invalidRoster
	case s.enrollment.CommandCenterID == "" || r.EnrollmentID != s.enrollment.CommandCenterID:
		return s, errors.New("enrollment_mismatch")
	}
	s.devices = []device{{ID: r.LocalID, Route: "local"}}
	ids := map[string]bool{r.LocalID: true}
	peers := map[string]CommandCenter{}
	seen := map[string]bool{}
	for _, d := range r.Devices {
		if !sshAliasPattern.MatchString(d.ID) || ids[d.ID] {
			return s, invalidRoster
		}
		ids[d.ID] = true
		target := device{ID: d.ID, Route: "inventory"}
		if d.LegacyName != "" {
			if len(peers) == 0 {
				if validateTrustedDirectory(s.enrollment.OverlayPath, "overlay") != nil {
					return s, invalidRoster
				}
				inv, err := LoadInventory(s.enrollment.OverlayPath)
				if err != nil {
					return s, invalidRoster
				}
				for _, cc := range inv.CommandCenters {
					peers[cc.Name] = cc
				}
			}
			cc, ok := peers[d.LegacyName]
			if !ok || cc.Name == s.enrollment.DisplayName || seen[cc.SSH] {
				return s, invalidRoster
			}
			seen[cc.SSH] = true
			target.Route, target.Peer = "legacy", cc
		}
		s.devices = append(s.devices, target)
	}
	projects := map[string]bool{}
	for _, p := range r.Projects {
		if !sshAliasPattern.MatchString(p.ID) || projects[p.ID] || !revisionPattern.MatchString(p.Revision) ||
			!stableGo.MatchString(p.MinimumGo) || !filepath.IsAbs(p.Checkout) || filepath.Clean(p.Checkout) != p.Checkout ||
			strings.ContainsRune(p.Checkout, 0) || !slices.Contains([]string{"allowed", "needs_approval", "denied"}, p.Permission) {
			return s, invalidRoster
		}
		projects[p.ID] = true
		if q.Task != nil && q.Task.ProjectID == p.ID && q.Task.Revision == p.Revision {
			s.project = p
		}
	}
	if q.Task != nil && s.project.ID == "" {
		return s, errors.New("task_unresolved")
	}
	// Active reads depend on the entire scope. History depends only on the
	// installation and the particular device or project that supplied it.
	identity := s.enrollment
	identity.Holds = nil // A hold changes the measurement, not its owner.
	owner, _ := json.Marshal([]any{paths, identity, r.LocalID, s.localError})
	s.bindings = make(map[string]string)
	for _, d := range s.devices {
		if d.Route != "inventory" {
			data, _ := json.Marshal(d)
			s.bindings[d.ID] = hashBytes(append(owner, data...))
		}
	}
	for _, p := range r.Projects {
		if p.Permission != "denied" {
			data, _ := json.Marshal(p)
			s.bindings[r.LocalID+":"+p.ID] = hashBytes(append(owner, data...))
		}
	}
	snapshot, _ := json.Marshal([]any{r, s.bindings})
	s.digest = hashBytes(snapshot)
	for _, id := range q.DeviceIDs {
		if !ids[id] {
			return s, errors.New("selection_unavailable")
		}
	}
	if q.DeviceIDs != nil {
		s.devices = slices.DeleteFunc(s.devices, func(d device) bool { return !slices.Contains(q.DeviceIDs, d.ID) })
	}
	slices.SortFunc(s.devices, func(a, b device) int { return strings.Compare(a.ID, b.ID) })
	return s, nil
}
