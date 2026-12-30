# Contributing

Open an issue before broad or compatibility-changing work. Keep the shared Blood rules free of I/O capabilities. The proposed [Laravel Go server](ARCHITECTURE.md#the-dependency-points-from-the-server-to-the-core) belongs in its own module. Changes should be focused, portable across macOS, Linux and the Windows x64 preview, and accompanied by tests where behavior changes.

Use the [design principles](ARCHITECTURE.md#design-principles) when proposing a fleet feature. Explain how a second coding agent could use it, what still works offline, and where Terran enforces the user's decisions.

Before submitting a pull request:

```sh
sh scripts/build-blood.sh
sh tests/native.sh
python3 tests/fleet.py
sh -n install.sh
sh tests/install_leaf.sh
python3 scripts/validate-docs.py
```

On [Windows x64](README.md#windows-x64-preview), run `scripts/build-blood.ps1` and `tests/windows.ps1` in PowerShell 7. Tests must isolate `USERPROFILE` on Windows, `HOME` on Unix, and any XDG and Codex overrides on both.

Terran is used by AI agents and never prompts; keep every command scriptable with `--json` and flag-based decisions. Skills under `skills/` are declared in `terran.json`, and the repository catalog must keep loading (the test suite checks it).

Update `CHANGELOG.md`, documentation, licenses, and third-party notices when applicable. Review changes to the shared global policy in [`instructions/AGENTS.md`](instructions/AGENTS.md) for authorization behavior and portability across Claude Code, OpenCode, and Codex. Never include credentials, private machine state, generated binaries, email addresses, local URLs, or personal absolute paths. Contributions are accepted under the repository's MIT License unless a file states another license.

For a release, set the new version in `terran.json` and date its `CHANGELOG.md` heading (`## X.Y.Z - YYYY-MM-DD`). Review skill provenance and instruction sources, rerun the checks above, scan public content, and build both binaries for all five targets. Merge through a pull request after CI passes. The Release workflow publishes `vX.Y.Z` from `main` once, with `install.sh`, all platform archives, and checksums. An undated `Unreleased` heading or an already released version publishes nothing. The Unix installer syntax is `sh install.sh vX.Y.Z [destination-directory]`; verify those assets, the Windows ZIP and the pinned install instructions in GitHub. Never move a published tag; correct release mistakes transparently with a new release.
