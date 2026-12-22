---
name: terran-provision
description: Sets up a Terran Command Center. Use to enroll a new computer, resume interrupted setup, or bring an existing machine up to date. Skip generic OS setup.
---

# Provision a Terran Command Center

A Command Center is one machine enrolled in Terran. Terran projects the public catalog and the user's optional private overlay onto fixed destinations; everything else on the machine (packages, logins, MCP servers) is set up by you, one approved step at a time.

Command Center names are a convention the user chooses (for example `cc1`, `cc2`). Never assume a scheme; propose the next free name only when the private inventory shows one, and let the user confirm or change it.

Installed skill copies lag the catalog: a machine that has not applied the new catalog still carries the old text of this skill. After fetching a catalog, read the skill from the fetched checkout (`<catalog>/skills/<name>/SKILL.md`) and follow that copy when it differs from the installed one.

## Rules

- Group routine setup commands into one proposal. Show the exact commands, including any `sudo`, and get approval before running them. Skip completed steps and don't ask twice for unchanged commands. If the user explicitly requested unattended setup, proceed with routine steps only. Still stop for privileged commands, logins, conflicts, the Terran plan and changes to access or other machines.
- Run installers non-interactively with a timeout (stdin from `/dev/null`, for example `timeout 600 <installer> </dev/null`). An installer that waits for input is a failure to report, not a prompt to answer.
- Local setup does not authorize fleet changes. Before joining, get approval for the access changes, private inventory commit and push, and affected machines. Follow `terran-fleet` only within that scope.
- Never edit Terran-managed destinations (`~/.claude/CLAUDE.md`, `~/.claude/settings.json` keys Terran owns, skill copies, `mise` config) directly. Change the catalog and apply.
- Never read, print, or store secrets, tokens, or private keys. The user performs every login.
- Always run `terran plan --json`, show the plan and digest, get explicit approval, then `terran apply --expect <digest>`. Only use `--decide <id>=replace|keep` for an actual content conflict after the user chooses. For sensitive files, describe the difference by item ID and reason and have the user inspect locally.
- Explain every `excluded` item to the user (it does not apply to this platform) and every `held` item (pinned on this machine).
- Use only catalog and overlay URLs the user supplied. Never invent a URL, tag, or version.

## Where to run

- From an existing Command Center: for Linux with Tailscale SSH enabled and authorized, follow `terran-fleet` for each remote command. If unreachable, ask the user to connect a runner or open an agent on the target. Never provision the controlling machine or an unrelated cloud workspace instead.
- On the new machine itself (required for macOS, whose Remote Login accepts only fleet keys it has not applied yet): run the stages locally; the last stage hands the fleet side to a machine that can reach the others.

## Route

1. Check `PATH` and `$HOME/.local/bin/terran`. Use the absolute path if necessary. If missing, follow [fresh setup](references/fresh.md) through installation, then check enrollment before continuing.
2. Run `terran doctor --json` and `terran status --local --json`. Only `not_enrolled` means to follow [fresh setup](references/fresh.md). For a valid enrollment, even with missing tools, follow [existing setup](references/existing.md). Diagnose invalid state instead of replacing it.
3. Use [macOS](references/darwin.md) or [Omarchy / Arch](references/omarchy.md) for platform commands. On other Linux distributions, check prerequisites and propose native equivalents. Never assume `pacman` is available.

## Plan and verify on either route

Terran 0.5.0 can report `blocked_collision` with `parent directory missing` on first setup. For that exact reason on a new `json-keys` target, propose creating only the missing directory for the fixed target: `~/.claude`, `~/.t3/userdata` or `${XDG_CONFIG_HOME:-$HOME/.config}/opencode`. Check for symlinks, unsafe ownership and group- or world-writable ancestors first. Stop if unsafe or previously managed. With approval use `mkdir -p` under `umask 077`, never create a settings file, then re-plan. Never use `replace` or `keep` for this case.

Finish with `terran doctor --json` and `terran status --local --json`. Check Git identity without printing it and verify read access to each approved catalog with noninteractive `git ls-remote origin HEAD` from its checkout. Report any missing sign-ins together. Check `terran status --json` and Herdr links for fleet setups only. Report local readiness separately from offline peers; never claim untested links work.

Items that should flow back into a catalog go through `terran-curate-skills`. Failures go through `terran-diagnose`.

## Should trigger

- "Set this machine up as a Terran Command Center."
- "Bring cc2 up to date with the catalog."
- "This laptop is half set up; finish provisioning it with Terran."
- "Add this new Mac to my Terran fleet."

## Should not trigger

- "Install Homebrew" or other OS setup with no Terran involved.
- "Why does `terran doctor` fail?" (use `terran-diagnose`).
- "Add this skill to the catalog." (use `terran-curate-skills`).
- "Upgrade the Terran binary." (use `terran-update`).
