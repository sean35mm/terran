# Set up this computer with Terran

Open an agent on the computer you want to set up. In Amp, select that computer's runner. Give it one request:

> Set this computer up as cc3 using github.com/sean35mm/terran. My private catalog is github.com/OWNER/REPO.

Replace `cc3` and `OWNER/REPO` with your own, or omit the second sentence for a public-only setup. You handle sign-ins and approve changes. If setup stops, say **“Resume Terran setup on this computer.”**

## For the agent

1. **Check the target first.** Confirm the host and user before changing anything. An unrelated cloud workspace is not the target. If you cannot reach the computer, ask the user to open a local agent or connect its runner. For remote Linux setup, use an existing Command Center with authorized Tailscale SSH. Start a new Mac locally. For Windows apps, follow the [Windows x64 preview](README.md#windows-x64-preview) in local PowerShell instead of the Unix installer and platform commands below. WSL manages only its own Linux home. Skip private fleet or SSH setup unless requested.
2. **Reuse what you know.** Read the [agent rules](README.md#agent-guide). Use the name and repositories the user supplied. Accept `owner/repo` for a GitHub repository. Check both `PATH` and `$HOME/.local/bin/terran`. If installed, run `terran doctor --json` and `terran status --local --json`. Preserve existing enrollment, holds and local edits. If the identity or catalog differs, ask before switching. A failed health check alone doesn't mean the machine is new.
3. **Offer one setup plan.** Group missing prerequisites, catalog revisions, the exact installer version and enrollment into one approval with the commands. Skip completed steps. If a requested private catalog is inaccessible, pause for the user's login rather than quietly enrolling without it. Never ask for a token or private key in chat.
4. **Follow [terran-provision](skills/terran-provision/SKILL.md).** Read the linked skill and its references directly from the trusted repository until installed. Use its fresh or existing path. Show the actual Terran plan separately before applying it. A request to set up this computer alone does not authorize changing access, pushing inventory or updating other computers. Explain those steps and get approval before joining a fleet.
5. **Report what works.** Verify local health and Git access separately from fleet connectivity. Name any sign-ins, decisions or offline peers still outstanding. Resume from the first unfinished step without repeating successful installs.
