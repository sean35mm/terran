# Terran repository guidance

Terran is a security-sensitive Blood CLI for projecting catalog
skills and fixed global instruction files. Make the smallest change that
preserves its collision, drift, ownership, and receipt guarantees.

## Repository boundaries

- Canonical skills live under `skills/<name>/SKILL.md` and are declared in
  `terran.json`.
- `instructions/AGENTS.md` is the shared global policy Terran copies to Claude
  Code, OpenCode, and Codex. Keep it separate from this repository's guidance.
- Keep shared rules in `blood/` free of I/O capabilities. `blood/native/` owns the CLI, MCP server, filesystem transactions and probes.
- Do not add arbitrary catalog destinations, commands, modes, or projection
  strategies. Instruction destinations are fixed in code by target ID.
- Never include credentials, tokens, private machine state, personal absolute
  paths, email addresses, local-only URLs, or generated state/config files.
  Treat instruction prose and skill content as public source data.

## Working safely

Read `README.md`, `terran.json`, and the relevant source and tests before
editing. Preserve strict JSON decoding and schema version 1 until a released
migration requires otherwise. Tests must isolate HOME, USERPROFILE, XDG and CODEX_HOME paths;
never point Terran tests at a real home directory. Do not inspect or modify the
developer's actual Terran state except when the user explicitly requests a
machine migration.

Run the narrowest relevant check while iterating. Before delivery, run:

```sh
sh scripts/build-blood.sh
sh tests/native.sh
python3 tests/fleet.py
sh -n install.sh
sh tests/install_leaf.sh
python3 scripts/validate-docs.py docs
```

Also validate `terran.json` and scan public content for secrets and private paths.
For release-affecting changes, build Darwin/Linux amd64 and arm64 and run
`scripts/build-blood.ps1` and `tests/windows.ps1` on Windows x64 in PowerShell 7.
Do not commit, tag, publish, or replace release assets unless the user
explicitly requests that delivery step. Pushing a new `terran.json` version with
a dated `CHANGELOG.md` heading to `main` publishes a release automatically.
`main` requires the CI checks: deliver through a pull request that merges itself
once they pass (`gh pr create --fill`, then `gh pr merge --auto --rebase`), not
by pushing to `main`.
