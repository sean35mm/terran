package terran

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func preflightFixture(t *testing.T) (string, string, func(...string) string) {
	t.Helper()
	if _, err := exec.LookPath("/usr/bin/git"); err != nil {
		t.Skip("system git unavailable")
	}
	_, repo := testEnvironment(t)
	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("/usr/bin/git", append([]string{"-C", root, "-c", "user.name=test", "-c", "user.email=", "-c", "init.defaultBranch=main"}, args...)...)
		cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "PATH=/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("add", "-A")
	git("commit", "-qm", "project")
	t.Setenv("PATH", filepath.Join(runtime.GOROOT(), "bin"))
	t.Setenv("GOROOT", "")
	return root, git("rev-parse", "HEAD"), git
}

func TestLocalPreflight(t *testing.T) {
	root, head, git := preflightFixture(t)
	check := func(path, rev, checkout, toolchain string) {
		t.Helper()
		if c, v := localPreflight(t.Context(), path, rev); c != checkout || v != toolchain {
			t.Fatalf("got %s, %s; want %s, %s", c, v, checkout, toolchain)
		}
	}
	check(".", head, "unknown", "unknown")
	check(filepath.Join(root, "absent"), head, "missing_checkout", "unknown")
	check(filepath.Join(root, "skills"), head, "missing_checkout", "unknown")
	check(root, head[:7], "unknown", "unknown")
	check(root, strings.Repeat("A", 40), "unknown", "unknown")
	check(root, strings.Repeat("0", 40), "wrong_revision", "unknown")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if c, v := localPreflight(ctx, root, head); c != "unknown" || v != "unknown" {
		t.Fatalf("cancelled: %s, %s", c, v)
	}
	git("config", "status.showUntrackedFiles", "no")
	t.Setenv("GIT_DIR", t.TempDir())
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "index"))
	t.Setenv("GIT_CONFIG_COUNT", "1") // Incomplete inherited config would break Git.
	index := filepath.Join(root, ".git", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if version := strings.TrimPrefix(runtime.Version(), "go"); stableGo.MatchString(version) {
		check(root, head, "match", version)
		t.Setenv("GOOS", "windows")
		check(root, head, "match", "unknown")
		t.Setenv("GOOS", runtime.GOOS)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "info", "exclude"), []byte("extra_test.go\n"), 0600); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(root, "extra_test.go")
	if err := os.WriteFile(extra, []byte("package extra"), 0600); err != nil {
		t.Fatal(err)
	}
	check(root, head, "unknown", "unknown")
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOROOT", t.TempDir())
	check(root, head, "match", "unknown")
	t.Setenv("PATH", t.TempDir())
	check(root, head, "match", "missing")
	if after, err := os.ReadFile(index); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("index changed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "untracked"), []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(root, head, "dirty_checkout", "unknown")
	git("add", "untracked")
	check(root, head, "dirty_checkout", "unknown")
}

func TestLocalPreflightRejectsOtherGoPrograms(t *testing.T) {
	root, head, _ := preflightFixture(t)
	bin := t.TempDir()
	if err := os.Symlink(filepath.Join(runtime.GOROOT(), "bin", "gofmt"), filepath.Join(bin, "go")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if c, v := localPreflight(t.Context(), root, head); c != "match" || v != "unknown" {
		t.Fatalf("gofmt as go: %s, %s", c, v)
	}
}

func TestLocalPreflightDoesNotRunShimsOrGitHelpers(t *testing.T) {
	root, head, git := preflightFixture(t)
	bin := t.TempDir()
	marker := filepath.Join(bin, "executed")
	for _, name := range []string{"go", "git", "monitor"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n: > '"+marker+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	git("config", "core.fsmonitor", filepath.Join(bin, "monitor"))
	if c, v := localPreflight(t.Context(), root, head); c != "match" || v != "unknown" {
		t.Fatalf("shim: %s, %s", c, v)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitattributes"), []byte("terran.json filter=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "terran.json"), []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("config", "filter.test.clean", ": > '"+marker+"'")
	if c, v := localPreflight(t.Context(), root, head); c != "unknown" || v != "unknown" {
		t.Fatalf("filter: %s, %s", c, v)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("project helper or shim ran: %v", err)
	}
}

func TestLocalPreflightRejectsUnreliableCheckout(t *testing.T) {
	for _, args := range [][]string{
		{"update-index", "--assume-unchanged", "terran.json"},
		{"update-index", "--skip-worktree", "terran.json"},
		{"config", "remote.origin.promisor", "true"},
		{"config", "core.worktree", ".."},
	} {
		t.Run(args[1], func(t *testing.T) {
			root, head, git := preflightFixture(t)
			git(args...)
			if err := os.WriteFile(filepath.Join(root, "terran.json"), []byte("local"), 0o600); err != nil {
				t.Fatal(err)
			}
			if c, v := localPreflight(t.Context(), root, head); c != "unknown" || v != "unknown" {
				t.Fatalf("got %s, %s", c, v)
			}
		})
	}
}

func TestLocalPreflightDiscardsStaleToolchain(t *testing.T) {
	root, head, _ := preflightFixture(t)
	checkout, toolchain := checkProject(t.Context(), root, head, func() string {
		if err := os.WriteFile(filepath.Join(root, "terran.json"), []byte("local"), 0o600); err != nil {
			t.Fatal(err)
		}
		return "1.24.3"
	})
	if checkout != "context_changed" || toolchain != "unknown" {
		t.Fatalf("stale result: %s, %s", checkout, toolchain)
	}
	if c, v := localPreflight(t.Context(), root, head); c != "dirty_checkout" || v != "unknown" {
		t.Fatalf("dirty result: %s, %s", c, v)
	}
}
