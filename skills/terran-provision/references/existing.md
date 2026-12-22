# Machine that is already partly set up

Fill gaps only. Do not reinstall, overwrite, or reorganize what works.

## Start with facts

```sh
terran doctor --json
terran capture --json
terran status --local --json
```

- `doctor` shows what is missing or unhealthy: enrollment, tools (`tool:<name>` checks), permissions, receipt, binary version.
- `capture` lists agent setup on this machine that no catalog owns (`unmanaged_entry`, `unowned_key`) with item ids. It never prints values.
- `status --local` shows which catalog items are pending, drifting, held, or excluded.

If Terran is missing or reports `not_enrolled`, follow fresh setup from the first unfinished step. Other errors require diagnosis, not re-enrollment.

## Fill gaps in order

1. Missing base tools: use the platform guide and group the exact commands for approval.
2. Old binary: use `terran-update`. Do not skip versions on a machine that is part of a fleet.
3. If asked to add an overlay, verify the checkout and preserve the enrolled name and catalog: `terran enroll --repo <public> --overlay <private> --name <name>`. Stop on `repository_mismatch`. Never silently change an existing enrollment.
4. For catalog updates use `terran-update` to review incoming changes first. Run `terran plan --json`. Skip apply if clean. Otherwise show the plan, get approval and run `terran apply --expect <digest>`.
5. Missing tools: use the reviewed mise config if present, then the missing items in the overlay's `provision/checklist.md`. Skip items that already work; verify them instead (`claude mcp list`, `codex mcp list`).
6. Only for an approved fleet join or repair, use `terran-fleet` to fill missing links. Preserve the existing inventory entry and fleet key; stop on a mismatch.

## Existing items that collide

Follow the collision rules in `terran-provision`. Terran plans `adopt` for identical unowned content. Stop on `blocked_drift`; do not override local changes or clear holds.

## Items that should live in a catalog

For each `capture` item the user wants on every machine, hand off to `terran-curate-skills`: it decides public versus private, platform tags, and edits the right `terran.json`. Machine-local items that should stay local: leave them, or `terran hold <id>` when a catalog item must not touch them.

## Do not

- Delete, move, or rewrite existing files to make a plan clean.
- Edit Terran-managed destinations directly.
- Print or copy credentials from existing config files.
- Push unrelated changes.
