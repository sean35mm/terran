# Terran architecture

**Terran builds two local Blood programs.** The optional Laravel Go server
described below is a proposal, not a dependency. A user should be able to review a change from Amp, confirm it
as the owner, then ask OpenCode which machines received it. Both agents read
the same results. Each computer decides whether it can safely make the change.

**Direction, not a release specification.** The principles below guide new
work. The [README](README.md) and [security policy](SECURITY.md) describe the
current CLI. This design adds no permissions and changes no approval rules.

## How a local change reaches disk

The [shared package](blood/package.blood) has no I/O capabilities. It classifies
actions from explicit inputs. The [native package](blood/native/package.blood)
reads the catalog, enrollment, destinations and previous receipt. Both binaries
use that same view of the machine.

1. [Plan](blood/native/plan.blood) binds the selected actions and their inputs to
   a digest. Planning never creates a destination or an ownership record.
2. [Apply](blood/native/apply.blood) takes the state lock and plans again.
   A stale `--expect` digest stops the write. A collision needs a decision;
   a drifted managed item needs repair.
3. [Publication](blood/native/publish.blood) stages the approved changes and
   uses exclusive moves to avoid replacing a competing writer's file. If a
   change fails before the [receipt commits](blood/native/write.blood), apply
   rolls back in reverse order where file identities still match.

The [stdio adapter](blood/native/stdio.blood) exposes `fleet_status` only.
It can refresh [observation history](blood/native/history.blood) without
acquiring permission to apply a plan. Go appears in the optional Linux project
preflight as a tool inspected on the host, never as a Terran build dependency.

The [domain model](DOMAIN.md) defines how Terran identifies machines, judges
readiness and tracks changes and jobs across agents.
The [Terran Connect design](CONNECT.md) describes how a computer joins a
private fleet and how different agents reach the same roster.
The [server pilot](SERVER.md) defines the smallest useful two-computer setup.
The [implementation roadmap](#implementation-roadmap) orders the work by
what a user can verify at each step.

## Design principles

| Principle | What it means for a feature |
| --- | --- |
| Agent-first | People describe an outcome. Agents get structured results, reasons for blocked actions and the next decision. The CLI stays non-interactive. |
| Harness-independent | Amp and OpenCode are equal starting points. Each must work without an account, client or runner from the other. |
| MCP-native | Expose the same operations through the Model Context Protocol (MCP). A plugin may improve the interaction, but cannot be the only place a fleet rule lives. |
| Local-first | An enrolled machine can inspect and plan against its trusted local catalogs without a network, hosted agent or central controller. |
| Fleet-aware | Distinguish what a machine should have, what it last reported and what it can do right now. A clean configuration alone never establishes readiness. |
| Policy-driven | Terran checks scope and approval at the point of action. An agent's interpretation, a skill or a tool call cannot grant permission. |
| Modular | A single machine needs no reporter, scheduler or remote service. Add each integration only for a capability the user chooses. |
| Portable | Users own their catalogs, policies and history. Changing agents preserves those records. A replacement machine establishes its own ownership locally. |

## Clients and server share rules, never a writable filesystem

| Deployment | What runs | What remains available without the server |
| --- | --- | --- |
| Standalone | `terran` and optional `terran-mcp` on demand. Neither needs an account, daemon, database or inbound port. | Local inspection, planning, explicitly approved local changes and separately configured legacy SSH summaries. |
| Private fleet | One `terran-server` on a trusted host. Native clients connect on demand. Only computers offering unattended checks need a running `terran` daemon. | Standalone operations. Shared reads, admissions, new fleet actions and automatic catch-up wait for the server. |
| Hosted fleet, later | The same server contract on an operator-managed host, with authenticated remote access and fleet isolation. | The same local behavior. Hosting changes who can see shared metadata, never who owns local files. |

The server **is** the [Connect gateway](CONNECT.md). There is one authority
per connected fleet, even if the gateway also runs a native client. The server
does not enroll its host, scan its home directory or inherit the client's
permissions. Run it under a separate account. An owner may start it on a
laptop and [move it](CONNECT.md#disconnect-revoke-and-recover-have-different-consequences)
to an always-on machine later. Never maintain two writable rosters.

### The dependency points from the server to the core

Keep the proposed `terran-server` in a separate module with its own toolchain.
The [Blood workspace](blood/workspace.blood) builds without server dependencies.
Exchange versioned messages for scope, evidence and placement. Test both sides
against the same examples before rolling out either binary. A database migration
cannot change a device's catalog, enrollment or receipt format.

### One core serves multiple agents

The [CLI](blood/native/main.blood) and [MCP adapter](blood/native/server.blood)
share [Blood rules](blood/) for catalog validation, planning and assessment.
Only the [native package](blood/native/) has access to files and processes.
The CLI owns writes to managed destinations and receipts. MCP can update
private observations. Neither parses the other's human-readable output.

| Boundary | Responsibility | What stays outside it |
| --- | --- | --- |
| Shared native Blood rules | Evaluate visibility, requirements, freshness and placement using explicit inputs | Database access, networking, model prompts and file writes |
| Native client and daemon | Hold installation keys, initiate Connect, check local policy, observe and verify locally. Only the target engine plans and applies. | Shared roster authority, queue workers and inbound shell access |
| Laravel Go server | Authenticate callers, enforce grants, store fleet records, route live checks and coordinate approved releases | Device keys, catalog contents, destination paths, receipts and authority to approve its own proposals |
| Connect protocol | Pair installations and carry bounded requests and observations over authenticated channels | General network forwarding, shared login keys and implicit permission to run jobs |
| MCP adapter | Validate requests, identify the caller, return versioned results with only permitted fields | Independent policy decisions, arbitrary commands or destination paths |
| Skills and native plugins | Interpret intent, display evidence, ask for missing decisions and coordinate supported providers | Durable state and authority to bypass a blocked plan |
| Execution provider | Run an authorized task in the intended checkout and return its outcome | Authority to change fleet configuration or choose a substitute machine |

Start with [local MCP over stdio](https://opencode.ai/docs/mcp-servers/):
the client starts a short-lived adapter on the machine where its agent runs.
This works for local OpenCode and the Amp CLI without a listening service.
An [Amp orb](https://ampcode.com/docs/customize/mcp) runs on a different
machine. Its local adapter sees the orb, not the user's computers. An agent
there can delegate a read to an authorized runner. A shared, authenticated
remote MCP endpoint is optional if clients need direct access to dated reports.
No connection means no live result.

Native features belong at the edges. Amp can present a confirmation or link a
runner thread. OpenCode can use its own permissions and session UI. Either
client can impose stricter limits. Neither can expand Terran's allowed scope.
A runner still has its operating system account's permissions; Terran is
[not a sandbox](SECURITY.md).

## A fleet read never waits on a queue

For “Can this machine test my revision?”, the agent asks `fleet_status` with
a refresh. Local mode uses the native reporter. Connected mode sends one
request to the Laravel Go gateway. A local adapter never silently substitutes
its own inventory for an unavailable gateway.

1. The gateway authenticates the caller, resolves the visible selection and
   validates the named task. Reject an incompatible protocol or invalid scope
   before any probe. An inventory read stops at the database.
2. For a refresh, the gateway issues only permitted checks over each node's
   existing outbound connection. Share matching in-flight checks only within
   one authorized scope. Never hold a database transaction across network I/O.
3. Each node checks the request against its own policy and deadline. It can
   decline or return bounded facts. Older nodes that cannot perform a named
   check leave that requirement unknown. There is no fallback to shell commands.
4. The gateway rechecks access, merges observations by attempt order and uses
   the shared rules to answer. A timeout affects that row. A lost gateway
   means the shared view is unavailable. Neither case implies an empty fleet.

Keep live channels and in-flight requests in one gateway process for the
pilot. After restart, reconnect and refresh. A database row cannot establish
presence. The [report contract and budgets](FLEET_INTELLIGENCE.md) apply to
both reporters. Client and server versions may differ: negotiate a supported
Connect version and check set, validate messages strictly, and stop if the
required version or authorization semantics are missing.

## Keep intent, observations and jobs separate

| Request | Durable record | When a machine is offline |
| --- | --- | --- |
| “Which laptop can run these tests?” | A dated observation, including which checks actually ran | Preserve the last success and record the failed attempt separately. Current readiness is unknown. |
| “Keep this skill on both laptops.” | A reviewed release and the target's local record of the result | Check the latest eligible release on return. Never replay a list of old commands. |
| “Run these tests on the workstation now.” | The provider's job reference, target, source revision and outcome | Do not queue or substitute. If contact was lost after dispatch, check the original job before retrying. |

**Private inventory describes machines, not access.** A stable roster ID can
precede enrollment. Bind the [`command_center_id`](blood/native/state.blood)
explicitly. Neither ID proves possession of a paired installation's key.
Keep personal rosters and provider choices out of the public catalog.

**Each device owns its changes.** Profiles select existing fixed item IDs.
Conflicting owners block planning. Leaving a profile must surface any removal,
restoration or release of ownership for review. Tools such as chezmoi and mise
can own dotfiles and runtimes without Terran claiming the same files. Keep
holds, receipts and recovery files local. They are specific to the enrolled
paths and can contain original settings.

**Approval and validation answer different questions.** Today an agent shows
each plan and obtains [explicit approval](README.md#agent-guide). Any future
automatic sync needs a separate opt-in and a verifiable release binding exact
catalog and optional overlay revisions, profile, device IDs and allowed items.
The device checks freshness and scope, builds its own plan and rechecks it
under the [apply lock](blood/native/apply.blood). A plan digest detects a
changed plan; it cannot authorize a release. Only approved creates and updates
would be eligible. Drift, collisions, ownership transfers and access changes
still need a decision. Report outcomes per device, never as a fleet transaction.

## Laravel Go remembers progress; devices verify results

Start the private server with one local SQLite database for the roster,
grants, revocations, audit history and permitted evidence. Use Laravel Go for
HTTP routing, authentication, transactions and migrations. Map authenticated
identities to Terran principals. A login, session or workflow resume cannot
grant membership or authorize an apply. No queue worker, Redis or web dashboard
is required for pairing and status. Evaluate PostgreSQL for hosted operation
only after testing concurrent access, fleet isolation, backup and restore.

For an approved update, a stored release and a device pull on reconnect are
enough to survive sleep. Consider [Laravel Go workflows](https://laravel.com/go/docs/workflows)
only if a concrete task needs server-side progress without a connected client.
The release records must stand on their own even if a notification is lost.

1. After independent owner approval, commit the immutable release and one
   target record per approved machine and enrollment together. Read progress
   directly from those records.
2. On reconnect the node pulls the latest eligible release. It verifies the
   approval against local trust, current authority, sequence, exact inputs and
   local opt-in. If it cannot establish freshness, defer the write. Fetch the
   pinned catalogs from trusted sources. A newer release supersedes pending
   work; the queue never holds a backlog of device commands.
3. The node plans, applies under its local lock and verifies. It keeps the
   receipt and a separate result locally. If interrupted between writing and
   recording success, inspect the actual files and receipt before retrying.
4. Report the result by release, machine, enrollment and attempt. A duplicate
   acknowledgement changes nothing. A late result stays with its original
   release. Only the device can verify that files changed.

For a [one-off workload](DOMAIN.md#a-workload-is-a-one-time-request-not-persistent-configuration),
record the run before dispatch and ask the original provider for its outcome.
Never use a durable workflow retry to start the job again. Amp runners are
one possible provider. Neither agents nor providers own the fleet registry.

## First milestone: the same read-only answer in Amp and OpenCode

Start with one question: **“Which of my development machines can run this
project, and what do you still need to check?”** Build a read-only report
before adding a writer, a background process or a native plugin.

The [fleet intelligence design](FLEET_INTELLIGENCE.md) follows a Linux test
request from a project revision to a recommended execution environment. It
separates what existing summaries can show from checks that need a new observer.

The report needs these distinctions even when an older peer cannot supply all
the evidence:

| Fact | Interpretation |
| --- | --- |
| Identity and enrollment | A visible inventory entry may have no enrolled device or usable transport. |
| Last attempt and last success | Record time and outcome separately. No prior success means no historical observation. |
| Configuration | Report drift, collisions and holds independently of tool availability. A checkout revision is not proof of installation. |
| Task readiness | Report `ready`, `blocked` or `unknown` with reasons and observation times. A fresh failed requirement blocks the task. Missing or stale evidence cannot establish readiness. |

For example, a legacy summary can report a missing tool count without naming
the tool. That makes a request for a specific runtime `unknown` until a check
in the intended environment confirms it. A positive answer requires fresh
evidence for every requested capability. Keep the last successful summary on
the reporting machine, outside the catalogs and ownership receipt. Return only
approved facts and reason codes, never raw remote errors, paths or file values.

**Acceptance test:** use five isolated devices: one ready, one with clean
configuration but a missing required runtime, one offline after a successful
read, one inventory-only and one outside the caller's scope. Expect `ready`,
`blocked`, `unknown`, `unknown` and no contact or row, respectively. Repeat
with concurrent callers, measure peer requests and latency, and confirm
recovery when the offline peer returns. Leave enrollment, managed files and
receipts unchanged.

## Implementation roadmap

Keep the 0.4 CLI working throughout. Steps 1–3 deliver the read-only milestone
without a server. Test with isolated homes and simulated peers while hardware
is unavailable. A simulation cannot establish that a real runner can connect.

**Available in 0.5:** the [local adapter](README.md#read-only-mcp-adapter)
inspects its host, reads scoped legacy summaries and checks a reviewed Go
project on the local host. The [placement rules](blood/assess.blood)
require complete, current evidence. A hosted runner read and live readiness
across computers still need an authorized connection.

### 1. Inspect this computer before enrollment

The [local reporter](blood/native/report.blood) returns the execution host's OS,
architecture, Terran version, enrollment state and permitted configuration
counts. A refresh uses one [status classification](blood/native/doctor.blood).
`LocalSummary` passes the same counts to diagnostics so a second plan cannot
describe a different moment. Diagnostic messages stay local.

**Pass when** a fresh home reports no enrollment without creating one, a
broken receipt leaves configuration unknown with a safe reason, and a held
item remains visible even when the rest is clean. Treat unsafe state as an
error, never an invitation to enroll. No peer contacts or setup writes.

### 2. Ask from either agent

Expose only `fleet_status` over local stdio MCP. Start with the local view
and `refresh`. Reject unsupported selections and tasks rather than ignoring
them. Leave [CLI output](blood/render.blood), strict SSH summaries, inventory,
catalogs and receipts unchanged. Keep policy in Blood, outside agent instructions.

**Pass when** local Amp CLI and OpenCode agree on the same evidence and
reasons. An orb-local result describes only the orb. Without an authorized
route, report the home view unavailable. Before investing in Connect, prove
one hosted Amp read via a restricted personal runner using test data.
Consider a native plugin only if routing still takes extra turns.

### 3. Check one task across a permitted fleet

Add explicit roster IDs and optional mappings to [legacy peers](blood/native/fleet.blood).
Resolve visibility and validate the entire request before reading history or
probing. Reuse individual collectors. `FleetStatus` requires a successful local
summary and contacts every listed peer. Legacy names establish a configured
association only. Distinguish missing fields from explicit zeros during decoding.
Store only the latest attempt and last successful measurement for each permitted
check, separately from the receipt.

Start with [one Linux Go test preflight](FLEET_INTELLIGENCE.md#one-concrete-task-defines-the-first-capability-set).
Prove the executor, OS, exact clean checkout and active toolchain together.
Never run agent-supplied commands or install tools during a read.

**Pass when** both agents pass the five-device case above. Repeat with only
legacy summaries: neither a positive nor a negative runtime verdict is justified.
Measure [concurrent reads and recovery](FLEET_INTELLIGENCE.md#proof-required-before-relying-on-recommendations)
and verify zero contacts for inventory-only reads, invalid requests and hidden
targets. A failed local observation must not hide independently authorized peers.

### 4. Share reports when a second computer needs them

Run the [Connect pilot](SERVER.md) with one Laravel Go process, SQLite, a
foreground node and a client. Add separate build and test jobs for the nested
server module. Simulate pairing and disconnects first. Then use two personal
machines over Tailscale, with one client-only runner for hosted Amp.

**Pass when** a second agent sees the original observation time after sleep,
restart clears presence, revocation blocks a late reply and reconnect restores
live checks without duplicating membership. Verify version skew, backup and
[loss recovery](CONNECT.md#disconnect-revoke-and-recover-have-different-consequences)
before unattended use. No SSH fallback on denial. Install a background node
only where checks must work after logout.

### 5. Preview a profile, then sync one skill

First preview the [assignment](DOMAIN.md#profiles-select-desired-items-receipts-establish-actual-ownership)
against each receipt. Unassigned devices must retain today's plan. Review any
removal, restoration or release of ownership. Before enabling writes, reconcile
the [agent guide](README.md#agent-guide) with the unattended and private push
exceptions in the fleet and provisioning skills. Keep explicit approval as
the default. A plan digest detects changes and cannot grant permission.

The current `--target` selects a harness group. Enforce the approved item
scope inside [planning, locked apply and receipt construction](blood/native/apply.blood).
An approved skill must never pull in a second pending skill from that group.
Then try one opt-in release on one machine before adding a sleeping peer.

**Pass when** unrelated files and receipt entries stay unchanged, drift blocks
the selected apply, holds survive and each device verifies its own result.
Exercise a lost acknowledgement, a newer release during sleep and a restart.
No duplicate writes. Roll back via a new approval of prior content.

### 6. Delegate one job only when needed

Use an existing executor for one [time-limited workload](DOMAIN.md#a-workload-is-a-one-time-request-not-persistent-configuration).
Recheck authority and revision at start. Keep hosted work in place unless the
user asks to move it. Add a second provider before claiming portability.

**Pass when** another agent can find the original run and outcome. A lost
reply never starts another job. An offline target never causes substitution
or replay on wake. No general shell, scheduler or job queue is required.
