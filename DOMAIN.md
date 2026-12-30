# Terran domain model

Terran answers three different questions about a machine: **what belongs
there, what has been observed, and what the caller may do now**. None of
those answers implies either of the others. A laptop can match its profile,
have the right compiler and still refuse a build while on battery.

This is a proposed model for the [architecture](ARCHITECTURE.md), not a new
file format or set of commands. The [current CLI](README.md#command-reference),
catalog, enrollment, receipt and SSH contracts stay unchanged. The first
milestone reads fleet evidence only. Later sections define the boundaries
that future changes and jobs must respect.

## A fleet names machines independently of how agents reach them

The **fleet** is one owner's private roster and policy boundary. A harness
such as Amp or OpenCode is a client of that fleet. It does not own the
machines or their history. The first version evaluates one fleet per request.

| Concept | Identity and relationships | Source of truth |
| --- | --- | --- |
| Machine | One stable roster ID per device in the fleet. One display name, optional aliases, declared platform and hardware. | Private roster. Names and hardware descriptions are editable. |
| Command Center | A machine with one active local Terran enrollment for the managed user environment. A machine can exist without one. | The device's [`Enrollment`](blood/native/state.blood), identified by `command_center_id`. |
| Binding | Zero or more named ways to contact a machine. Each links one device to one provider endpoint for specific operations, such as reading a summary or running a job. | Private configuration. A binding references a configured endpoint, never a credential. |
| Caller | The principal whose access applies to this request. The local user for a local adapter; an authenticated principal for a future remote adapter. | The trusted execution context, never a name supplied by the model. |

**Roster identity survives enrollment; authority does not.** For an existing
enrollment, reuse its Command Center ID as the initial roster ID. For a new
inventory-only device, assign a roster ID once. Bind the local enrollment ID
explicitly when it joins, without rewriting either ID. Within a fleet an
active enrollment belongs to only one machine. A device with multiple OS user
environments needs separate entries if managed independently.

| Event | What changes | What must not carry over |
| --- | --- | --- |
| Rename a machine | Change its label or aliases. Resolve names only among visible devices; ask on ambiguity. | A name is never an approval target. History stays on the same ID. |
| Change the runner or SSH binding | Retire the old mapping and explicitly confirm the new one. | Evidence from the old route cannot establish readiness on the new one. |
| Reinstall the same machine with a new enrollment | Keep the roster ID after explicit confirmation. Start a new enrollment history under it. | Prior receipts, holds, approvals and task checks do not apply to the new installation. |
| Replace the hardware | Retire the old entry and create a new ID, even if the display name is reused. | No automatic transfer of bindings or permissions. Previous outcomes still identify the old target. |
| Retire a machine | Exclude it from ordinary selection, new checks, releases and jobs. Preserve permitted history. | Retirement does not erase files, revoke external accounts or prove a running job has stopped. |

An offline machine is still a fleet member. An inventory-only machine can
be visible without a connection. Enrollment, a network route and permission
to use that route are independent decisions.

[Terran Connect](CONNECT.md) binds an approved installation to the fleet.
A client can ask about other machines without offering its own resources.
A reporting node can publish its own observations without seeing its peers.
Neither role implies local catalog enrollment or authority to run workloads.

### Which records follow the user?

In standalone mode, two agents on one host can use the same native reporter.
For a connected fleet the [Laravel Go server](ARCHITECTURE.md#clients-and-server-share-rules-never-a-writable-filesystem)
owns the only authoritative roster. All clients, including those on the
server host, request scoped reports through Connect. An owner can import
reviewed inventory as candidates. Never import implicit grants or merge
independent histories by name. A disconnected copy cannot establish current
fleet policy or confirm a job's outcome. Local inspection and planning still work.

| Question | Authoritative record | What another client needs |
| --- | --- | --- |
| Which devices should receive this change? | The roster and assignments at review time, frozen in the approved release. | Access to that release, not today's membership list. |
| Did this device receive it? | The enrolled device's verification result. | A dated result for the same release and enrollment, or an explicit gap. |
| Can this machine do the work now? | Checks in the intended execution environment. | A permitted refresh. An old success is history. |
| Did my job finish? | The provider's outcome for the recorded run. | The original dispatch record and a confirmed outcome. No record here does not mean no job ran. |

## Policy determines what Terran may check

A **policy decision** concerns a caller, operation, target and context at a
specific time. Reading inventory, contacting a peer, changing configuration
and starting work are distinct operations. A preference ranks allowed choices;
it never grants access. An explicit target restricts the request to that
machine, even if a more convenient one is available.

1. Determine visibility before resolving names, reading cached facts or
   contacting peers. Only fleet reads default to all visible active entries.
   An explicit empty selection means none. Treat an unknown or hidden ID
   alike; never expand an invalid selection to the whole fleet.
2. Intersect caller permissions, fleet rules and target restrictions. A denial
   wins. Missing authority never implies permission. An operation requiring
   approval stays pending until the relevant decision is recorded. Recheck
   current scope at execution, even if a client previously allowed the action.
3. For a visible device without permission to probe, return only permitted
   inventory facts. Do not interpret withheld evidence as a failed check.
   Keep `denied` and `needs approval` distinct from technical readiness.

For example, a workstation may be visible for inventory, excluded from
personal checks and ineligible for builds. No amount of free memory or
positive tool evidence overrides that boundary.

## Observations record evidence; readiness answers one question

| Concept | Meaning | Lifetime |
| --- | --- | --- |
| Capability | A named fact Terran knows how to check, such as a runtime's active version. Declaring it in inventory is a hint. | Definition shared across harnesses. No agent-supplied probe commands. |
| Requirement | A condition on a capability for a particular task, such as an active runtime meeting a minimum version in a checkout. | Part of a request. All requested conditions must hold. |
| Attempt | One observer tried a specific check on one target through one route. Includes start, finish, outcome and a safe reason. | The most recent attempt survives even when it produced no observation. |
| Observation | The check returned a fact, including a confirmed negative such as “runtime absent”. Records the source, context and time. | Keep the most recent successful measurement separately from the last attempt. |
| Assessment | The result for a machine, requirements, execution context and evaluation time, with a reason for each requirement. | Derived for the request. Never store a universal `ready` flag on the machine. |

**A successful measurement can report a failure.** A missing compiler is an
observed fact. A timeout while looking for it is not. Keep observations separate
by machine, enrollment when known, observer, binding, capability and relevant
context. A repository check also depends on the checkout and revision. A login
shell's tool version cannot stand in for the runner's active version.

For the read-only pilot, only a matching measurement from the current refresh
counts as fresh. Older observations provide dated context only. A failed new
attempt does not refresh the old fact's timestamp. Concurrent readers may share
the same in-flight check within the same authorized scope. A late result from
an earlier refresh cannot replace a newer attempt or a newer measurement.

Evaluate supported requirements in this order:

| Evidence for the requested task | Assessment | Example |
| --- | --- | --- |
| No requirements requested | No assessment | A fleet overview reports facts without promising suitability for any job. |
| At least one fresh, conclusive failure | `blocked` | The runtime is absent, even if another check timed out. |
| Otherwise, any missing, stale, conflicting or wrong-context evidence | `unknown` | An SSH timeout says nothing about an independent runner. |
| Every requirement has a fresh, matching positive observation | `ready` | The intended runtime and revision were both checked in the target environment. |

Reject an unsupported requirement before contacting devices. A supported
check that a particular peer cannot perform yields `unknown`. Keep the reason
and observation time visible so another agent can explain the answer. A fresh
assessment is still not an authorization to dispatch.

### The first report is a view, not a new source of truth

The proposed [`fleet_status` operation](FLEET_INTELLIGENCE.md#one-request-produces-one-explainable-report)
takes a selection, refresh choice and optional requirements. A named task
adds required checks and asks for a recommendation. Return a versioned
report with its evaluation time and rows ordered by roster ID.
Each permitted row separates identity and enrollment,
last attempt and last measurement per check, configuration exceptions, and
any assessment. A peer failure affects its own row. Invalid scope or policy
must stop collection before any peer is contacted.

The existing [inventory and summary](blood/native/fleet.blood) are inputs,
not a complete report. Map a private roster entry explicitly to a legacy peer.
Its summary does not prove an enrollment ID, so describe the association as
configured. `clean` permits held items. `tools_missing` is a count, not the
identity of a missing tool. A checkout commit does not establish which release
was applied. Never infer those missing facts from the legacy response.

The reporting machine keeps only permitted observations and attempt metadata
for the pilot. No raw errors, private paths, file contents or receipts cross
the reporting boundary. Clients using different reporters may have different
history. For the same scope, evidence and evaluation time, both must reach the
same conclusion. Shared history requires a common reporter, not shared chat.

## Profiles select desired items; receipts establish actual ownership

The following concepts describe later milestones. They do not activate new
writers in the read-only pilot.

| Concept | Identity and relationships |
| --- | --- |
| Role | A human label for a purpose such as mobile development. It can suggest profiles but grants no permissions. |
| Profile | A named, revisioned selection of existing [item IDs](blood/native/targets.blood). Machines can share profiles and a machine can have several. |
| Assignment | One machine's explicit set of profiles. No assignment preserves current catalog behavior. An assigned empty set selects no items. Preview either transition before changing files. |
| Desired state | The resolved items for one target, given the assignment, platform and exact catalog revisions. Retain which profiles selected each item. |
| Hold | A local exception for one item. The planner skips its contents and reports the exception. A hold neither edits the shared profile nor verifies the installed value. |
| Receipt | The local record of what Terran owns, including the original state needed for recovery. Neither an assignment nor a report establishes ownership. |

Validate the primary catalog and additive overlay first. Profiles cannot
override catalog validation or supply new destinations. Combine selections as
a set: the same item from two profiles appears once. Reject unresolved item
references, contradictory definitions or competing claims on a destination.
Ordering profiles differently cannot change the result. Keep ownership of
shared JSON files at the existing top-level key boundary.

For example, if both `base` and `mobile` select the same skill, removing
`mobile` leaves the skill in place. If it was the last selection, compare
against the receipt and preview `remove`, `restore` or `release` as applicable.
An item outside the scope of a partial operation is untouched, not deleted.
An unavailable overlay or profile is an error, never an empty desired state.

## A release is shared; every apply belongs to one enrollment

| Record | What it binds | What it cannot prove |
| --- | --- | --- |
| Release | Immutable sequence, exact primary and optional overlay revisions, resolved profile revisions, minimum client version, target machine and enrollment pairs, allowed items and actions. | That the signer is authorized or that a device installed it. |
| Approval | Authorized review of that exact release and scope. A later machine joining a profile needs a new approval. | That the local files are still safe to change. |
| Plan | One target's actions against local inputs, holds and receipt. The digest detects changes to the reviewed plan. | Permission to apply here or on another machine. |
| Reconciliation result | One release, machine, enrollment and attempt, with outcome, exceptions and verification time if verified. | Success on any other target or continued health after the check. |

Eligible devices pull the latest approved state for their enrollment. Each
release specifies the full intended selection for each target so a laptop can
skip intermediate versions. Compare sequences within the fleet for that
enrollment. Reject older sequences and different content at the same sequence.

Check local opt-in and current policy before applying. Only scoped creates
and updates can proceed automatically. Drift, collisions, access changes and
ownership decisions stop the selected apply for review. Preserve the
[existing preflight and receipt rules](README.md#collisions-and-drift).

| Target status | Meaning and next step |
| --- | --- |
| `pending` | Awaiting a result, possibly because the device is asleep. This does not prove that no changes occurred. |
| `blocked` | A required check or decision prevents progress. Report the reason and replan after resolution. |
| `failed` | The attempt failed or verification did not pass. Inspect local state before retrying the same approved release. |
| `verified` | The device confirmed all in-scope, unheld items at the recorded time. List holds as exceptions. Never claim a fully held selection was verified. |
| `superseded` | A newer approval replaced an outstanding target. Skip the old release and retain any attempt history. |

A selection with only held items is `blocked` until the user resolves the holds
or approves a different selection. A missed report cannot erase a prior result.
Undo a rollout through a new approval of prior content and fresh local plans.
There is no fleet-wide commit or automatic reversal of external changes.

### Workflow progress is separate from release status

The server stores a target once per fleet, release, machine and enrollment.
The native device records an attempt ID before applying. Reuse that ID to
resend a lost result. Reject conflicting results for the same attempt. Only
an authenticated result from the bound device can establish verification.
Keep late reports as history without reopening a superseded target.

Read progress from target records. If a [Laravel Go workflow](ARCHITECTURE.md#laravel-go-remembers-progress-devices-verify-results)
is needed later, its run ID, retries and wakeups never identify a release,
authorize a write or prove success. Never infer an apply failed because the
server missed a reply.

## A workload is a one-time request, not persistent configuration

A **workload** records the caller's task, requirements, source revision,
explicit target or permitted selection, and the time after which it must not
start. A **run** records one dispatch attempt: resolved target and binding,
provider, provider reference when known, timestamps and outcome. A provider
can be an Amp runner or another supported executor. Its thread or session ID
is a reference, never the workload's identity.

Record the workload and its run before contacting the provider. One dispatcher
owns that workload's history. Concurrent requests to start the same workload
return its existing run. A retry requires a confirmed outcome and a new
decision to run again. Identical wording alone never identifies a workload.

| Event | Rule |
| --- | --- |
| A second harness asks about the job | Look up the workload ID and original run, subject to current visibility. Do not resubmit it. |
| Target unavailable or request expired before dispatch | Do not start or queue it. Ask before substituting another machine. |
| Request expires after dispatch | The executor must check the deadline before starting. Expiry does not cancel work already underway. |
| Provider accepts the job | Record the run reference. Verify the checkout, revision and required capabilities before running. Acceptance alone is not success. |
| Contact lost after submission | Mark the outcome unknown. Reconcile with the provider before retrying. If identity or outcome cannot be established, ask rather than duplicate work. |
| Completion or cancellation | Return the actual target, revision and confirmed result. A cancellation request is not confirmation. A fresh retry gets its own run. |

## Review cases before implementation

Use the [five-device pilot](ARCHITECTURE.md#first-milestone-the-same-read-only-answer-in-amp-and-opencode)
for the read path. These additional cases distinguish the proposed rules:

| Situation | Expected answer in either harness |
| --- | --- |
| A device is renamed between reads | Its history follows its ID. Reusing the old name does not transfer history. |
| A peer timed out after a successful check, then recovered | Preserve the old timestamp during the outage. Use the new observation on recovery. |
| A clean legacy peer reports one missing tool | A named runtime is `unknown` until specifically checked, not automatically `blocked`. |
| A device passes every check but policy bars heavy jobs | Technically `ready`, dispatch denied. No automatic override. |
| A release was approved while a laptop slept, then the laptop was reinstalled | The old enrollment's approval cannot authorize the new installation. |
| A user requests a build in Amp and asks OpenCode for progress | Return the original run if visible. Losing the first agent's reply is not a reason to start another build. |
