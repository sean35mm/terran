package terran

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// localPreflight observes the native PATH with GOTOOLCHAIN=local, without
// executing go, activating a workspace or consulting a version manager.
func localPreflight(ctx context.Context, root, revision string) (checkout, toolchain string) {
	return checkProject(ctx, root, revision, activeLocalGo)
}

func checkProject(ctx context.Context, root, revision string, observe func() string) (string, string) {
	if ctx.Err() != nil || !filepath.IsAbs(root) || filepath.Clean(root) != root || !revisionPattern.MatchString(revision) {
		return "unknown", "unknown"
	}
	before, err := os.Lstat(root)
	if errors.Is(err, os.ErrNotExist) {
		return "missing_checkout", "unknown"
	}
	if err != nil || !before.IsDir() {
		return "unknown", "unknown"
	}
	if state := projectCheckout(ctx, root, revision); state != "match" {
		return state, "unknown"
	}
	version := observe()
	state := projectCheckout(ctx, root, revision)
	after, err := os.Lstat(root)
	if ctx.Err() != nil || state == "unknown" && err == nil && os.SameFile(before, after) {
		return "unknown", "unknown"
	}
	if state != "match" || err != nil || !os.SameFile(before, after) {
		return "context_changed", "unknown"
	}
	return "match", version
}

func projectCheckout(ctx context.Context, root, revision string) string {
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil || canonical != root || validateTrustedDirectory(root, "project") != nil {
		return "unknown"
	}
	meta, err := os.Lstat(filepath.Join(root, ".git"))
	if errors.Is(err, os.ErrNotExist) {
		return "missing_checkout"
	}
	if err != nil || !(meta.IsDir() || meta.Mode().IsRegular()) {
		return "unknown"
	}

	// Use system Git, not a project PATH shim. No inherited Git overrides,
	// user config, optional index writes, hooks, replacement refs or transports.
	git := func(args ...string) ([]byte, bool) {
		flags := []string{"--no-optional-locks", "--no-replace-objects", "-C", root,
			"-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "core.untrackedCache=false",
			"-c", "core.filemode=true", "-c", "core.trustctime=true", "-c", "core.checkstat=default", "-c", "core.ignorecase=false"}
		cmd := exec.CommandContext(ctx, "/usr/bin/git", append(flags, args...)...)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_TERMINAL_PROMPT=0"}
		out, warnings := &cappedBuffer{limit: 4 << 20}, &cappedBuffer{}
		cmd.Stdout, cmd.Stderr = out, warnings
		err := cmd.Run()
		return out.buf.Bytes(), err == nil && !out.over && !warnings.over && ctx.Err() == nil
	}
	// Older Git interprets core.fsmonitor=false as a hook pathname.
	gitVersion, ok := git("--version")
	var major, minor int
	if n, _ := fmt.Sscanf(string(gitVersion), "git version %d.%d", &major, &minor); !ok || n != 2 || major < 2 || major == 2 && minor < 36 {
		return "unknown"
	}
	// Git status may run a clean/process filter. Decline these repositories
	// before reading objects or the index, including partial clones on older Git.
	keys, ok := git("config", "--includes", "--name-only", "--null", "--list")
	if !ok {
		return "unknown"
	}
	for key := range strings.SplitSeq(string(keys), "\x00") {
		if strings.HasPrefix(key, "filter.") || key == "core.worktree" || key == "extensions.partialclone" ||
			strings.HasSuffix(key, ".promisor") || strings.HasSuffix(key, ".partialclonefilter") {
			return "unknown"
		}
	}
	head, ok := git("rev-parse", "--show-toplevel", "--verify", "HEAD^{commit}")
	id, found := strings.CutPrefix(strings.TrimSuffix(string(head), "\n"), root+"\n")
	if !ok || !found || !revisionPattern.MatchString(id) {
		return "unknown"
	}
	if id != revision {
		return "wrong_revision"
	}
	// A lowercase or S tag can hide edits (assume-unchanged, skip-worktree).
	// Do not recurse into another repository's config to inspect a submodule.
	index, ok := git("ls-files", "-vz", "--stage")
	if !ok {
		return "unknown"
	}
	for entry := range bytes.SplitSeq(index, []byte{0}) {
		if len(entry) != 0 && (!bytes.HasPrefix(entry, []byte("H ")) || bytes.HasPrefix(entry, []byte("H 160000 "))) {
			return "unknown"
		}
	}
	status, ok := git("status", "--porcelain", "-z", "--untracked-files=all", "--ignore-submodules=dirty", "--no-renames")
	if !ok {
		return "unknown"
	}
	if len(status) != 0 {
		return "dirty_checkout"
	}
	// Ignored generated sources still participate in a Go build.
	ignored, ok := git("ls-files", "-oz", "--ignored", "--exclude-standard", "--",
		"*.go", "*.mod", "*.sum", "*.work", "*.s", "*.S", "*.syso", "*.c", "*.h", "*.cc", "*.cpp")
	if !ok || len(ignored) != 0 {
		return "unknown"
	}
	end, ok := git("rev-parse", "--show-toplevel", "--verify", "HEAD^{commit}")
	if !ok {
		return "unknown"
	}
	if !bytes.Equal(head, end) {
		return "context_changed"
	}
	return "match"
}

func activeLocalGo() string {
	if target := os.Getenv("GOOS"); target != "" && target != runtime.GOOS {
		return "unknown"
	}
	if target := os.Getenv("GOARCH"); target != "" && target != runtime.GOARCH {
		return "unknown"
	}
	// LookPath alone conflates inaccessible entries with confirmed absence,
	// and relative entries would be resolved in Terran's working directory.
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			return "unknown"
		}
		path := filepath.Join(dir, "go")
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		bin, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "unknown"
		}
		root := filepath.Dir(filepath.Dir(bin))
		if override := os.Getenv("GOROOT"); override != "" {
			root, err = filepath.EvalSymlinks(override)
			if err != nil || !filepath.IsAbs(root) {
				return "unknown"
			}
		}
		version, ok := strings.CutPrefix(nativeGoBinary(bin, "cmd/go"), "go")
		compiler := filepath.Join(root, "pkg", "tool", runtime.GOOS+"_"+runtime.GOARCH, "compile")
		if !ok || !stableGo.MatchString(version) || nativeGoBinary(compiler, "cmd/compile") != "go"+version {
			return "unknown"
		}
		return version
	}
	return "missing"
}

func nativeGoBinary(path, command string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	if _, err := exec.LookPath(path); err != nil {
		return ""
	}
	build, err := buildinfo.ReadFile(path)
	if err != nil || build.Path != command {
		return ""
	}
	var osName, arch string
	for _, setting := range build.Settings {
		switch setting.Key {
		case "GOOS":
			osName = setting.Value
		case "GOARCH":
			arch = setting.Value
		}
	}
	if osName != runtime.GOOS || arch != runtime.GOARCH {
		return ""
	}
	return build.GoVersion
}
