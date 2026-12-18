# Fleet intelligence

**Recommend a machine only when one permitted execution environment can
meet every requirement now.** Otherwise, explain the smallest missing check
or decision. The agent understands the question. Terran decides which claims
the evidence supports. Neither a recommendation nor a status read starts work.

This is a design for the [read-only milestone](ARCHITECTURE.md#first-milestone-the-same-read-only-answer-in-amp-and-opencode).
It uses the [domain model](DOMAIN.md) and preserves the [current CLI](README.md#status).
The [0.5 adapter](README.md#read-only-mcp-adapter) implements local
checks and scoped configuration summaries. Examples with multiple native
observers describe the intended connected fleet, not live results.

## Start with the question the user actually asked

| Question | What Terran should do | What the answer means |
| --- | --- | --- |
| “What machines do I have?” | Read the visible roster locally or from the gateway. No device probes. | Declared hardware, enrollment and configured routes. No claims about availability. |
| “What changed since I last checked?” | Refresh permitted summaries and compare each with its previous measurement on this reporter. | Show newly observed differences and gaps, not a complete event history. |
| “Is the laptop set up like the workstation?” | Compare the requested configuration facts independently. | Two clean summaries do not prove identical profiles, installed versions or holds. Say what cannot be compared. |
| “Which machine can test this revision?” | Resolve the task, check each eligible environment and explain the choice. | A preflight for the stated requirements, never a promise the tests pass. |
| “Can the laptop run this?” | Restrict the read to that device. | No search for alternatives unless the user broadens the request. |

Ordinary cloud work stays where it started. A fleet question, a named device
or a project requirement for particular hardware can prompt a check. An agent
must not move a project to a personal computer simply because one is idle.

## One request produces one explainable report

Use one read-only operation, `fleet_status`, shared by Amp and OpenCode. The
following names describe the proposed contract, independent of MCP transport.
No new commands, destination formats or changes to the legacy SSH payload.

| Input | Meaning |
| --- | --- |
| `device_ids` | Optional set of stable roster IDs. Omitted means visible active machines; empty means none. Resolve conversational aliases against visible inventory first. |
| `refresh` | Default `false` reads inventory and permitted dated history only. `true` requests current observations. No client can mark cached data fresh. |
| `requirements` | Optional list of named, typed conditions. An empty list adds no checks. Requirements alone assess only those conditions, without choosing an executor. |
| `task` | Optional named activity with project ID and exact revision. It adds mandatory checks from a trusted task definition and requests a placement recommendation. |

With `refresh: true`, collect permitted configuration summaries when no task
or requirements are supplied. Otherwise collect only facts needed for the
assessment and its policy checks. With `refresh: false`, any requested fit is
`unknown` and a task returns `none` with `refresh_required`.

For example, a user in a cloud thread asks, “Where could I run the Linux
checks for this commit?” The agent resolves the commit in the source workspace
and passes the following intent. The project ID refers to a private mapping,
not a repository URL or a path.

```json
{
  "refresh": true,
  "task": {
    "activity": "go.test.linux",
    "project_id": "example",
    "revision": "1234567890abcdef1234567890abcdef12345678"
  }
}
```

The agent must distinguish “this commit” from “my current changes”. If edits
in the source workspace are part of the request, a commit alone cannot describe
them. Report `source_not_representable` and ask whether to assess the committed
revision. Never stage, push, copy or discard edits to make the check possible.

The reporter derives the caller, fleet, policy, available providers and time
from trusted context. Resolve the task against a reviewed project definition
for that revision. A missing definition yields `task_unresolved`, not a guess
from a repository name. User requirements can tighten the definition, never
remove its checks. Report the effective requirements and their origins.
Do not accept commands, paths, hostnames, provider credentials or policy
overrides. Reject malformed or conflicting inputs, unsupported conditions,
invalid policy and unknown or invisible selections before contacting any peer.

## One concrete task defines the first capability set

Start with one reviewed Linux Go test preflight. This example assumes a project
that requires a stable Go toolchain at least 1.24.0. The project owner defines
the minimum. A different task might require an exact toolchain or a database;
do not silently weaken it to this example.

| Required fact | Pass | Conclusive failure | Insufficient evidence |
| --- | --- | --- | --- |
| `executor.available` | The bound executor confirms it can accept this activity in this context. | The provider confirms this executor is stopped or unavailable for this activity. | A timeout, a registered runner name or successful SSH. |
| `environment.os` | The execution environment reports `linux`. | It reports another OS. | The roster describes the host OS only. |
| `checkout.matches` | The mapped project has the exact full revision and a clean source tree. | Confirmed missing checkout, different revision or local edits. | Only a branch name, catalog revision or inaccessible directory. |
| `go.active` | The active stable toolchain in that checkout satisfies the minimum. | A known older version or confirmed absence in the matching environment. | A shim, an installed version list, a different checkout, or a tool that would need activation. |

Compare Go versions by numeric components, so 1.9 is older than 1.24. Do not
guess at development builds. Each capability has one value type, comparison
rule, allowed source and safe failure reasons. A known capability unsupported
on one peer yields `unknown` there; an unknown capability name invalidates the
request. An explicit negative observation is different from a failed attempt.

**Minimum new evidence source:** a trusted read-only observer in the intended
execution environment. It must identify its binding and enrollment, resolve
the approved project locally, and return typed facts from one check of the
same checkout. If the checkout changes during collection, discard its dependent
facts. Never run project scripts, install tools, fetch source, launch work or
activate a version manager to answer a read. If an observer cannot establish
the active version under those constraints, report the gap. Prove this locally
before depending on a remote provider. A provider without that observation
contract can supply inventory or summary data only.

Later tasks can add available memory, free disk, accelerator runtime and usable
device memory only when a real project needs them. Installed RAM is not free
RAM. A GPU model is not proof of a working driver or available VRAM. Power
source and owner-defined quiet periods usually constrain policy rather than
technical readiness. No process lists or continuous usage tracking are needed.

## Collect the least evidence that can answer the question

1. **Scope the read.** Snapshot the roster and policy. Resolve the selection
   and check visibility, permission to contact each binding and access to each
   fact. Never probe hidden machines, count them or read their cached results.
   A visible inventory-only machine keeps a row. Probe permission and permission
   to execute are different. Skip unrelated checks on prohibited targets.
2. **Plan checks by environment.** A candidate is one machine, enrollment,
   binding and execution context. Map each requirement to a permitted observer.
   Batch checks for the same context. If an observer would also collect facts
   outside its permission, skip it. If none can answer, say so without a call.
3. **Observe.** Record the attempt separately from any measurements. Use
   reporter time for the observation window and a monotonic deadline for
   elapsed time. Only matching evidence gathered for this refresh qualifies.
   A provider's cached reply stays historical even if just downloaded.
4. **Evaluate.** Apply the rules below to each context, then each device.
   Recheck scope before returning or retaining facts. Discard results for
   changed bindings, enrollments or revoked access. If policy can no longer
   be evaluated, withhold the affected report.
5. **Explain.** Return safe reasons, the checks that could change the answer
   and whether a choice was possible. A future dispatcher must independently
   recheck identity, policy, checkout and capacity at start. No read reserves
   resources or authorizes an action.

### What today's Terran can establish

| Source | Safe inference | Limit |
| --- | --- | --- |
| [Private inventory](internal/terran/fleet.go) | A configured association with a legacy peer. | Remote row name and platform come from inventory. No enrollment proof. |
| [Local and SSH summaries](internal/terran/fleet.go) | A successful summary reports Terran version, configuration counts and optional catalog Git state. | An unreachable row's zero counts mean nothing. Missing Git fields are unknown. No fetch, project revision or release verification. |
| [Doctor](internal/terran/status.go) | A catalog tool was discoverable, possibly outside the current shell's search path. | A shim is not an active runtime. The remote summary only counts missing tools. |
| [Local Go preflight](internal/terran/preflight.go) | Checks the approved checkout and native toolchain in the adapter's environment. | A matching local Go installation cannot establish a remote runner's availability or guarantee tests pass. |

Preserve the [fixed SSH and output limits](SECURITY.md). Reuse summary
collection only after scope checks. Calling `FleetStatus` and filtering its
rows is too late: it contacts every listed peer and requires a local summary.
Keep an authorized local failure isolated like any other device failure.
Distinguish an incomplete response from an explicit zero before converting
it to a summary. Never parse human error text to infer why a device is down.

## Technical fit and permission eliminate candidates before preference

Within one environment, apply the [readiness rules](DOMAIN.md#observations-record-evidence-readiness-answers-one-question).
For each requirement, conflicting fresh observations give `unknown`. A
different conclusive failure still blocks that environment. Do not combine
a passing checkout on one runner with a passing toolchain on another.

| Decision | Rule |
| --- | --- |
| Technical fit | No requirements means no assessment. Otherwise a device is `ready` if any visible route passes all checks, `blocked` if there is at least one visible route and all conclusively fail, and `unknown` otherwise. |
| Permission | Evaluate the task on each route separately. `allowed`, `needs_approval`, `denied` and `undetermined` are distinct. A missing policy input such as power state never defaults to allowed. |
| Eligibility | Only a verified, fresh, ready **and** allowed route qualifies. A ready restricted route plus an allowed unverified route is not eligible. |
| Preference | Use the owner's ordered preferences for the activity among eligible routes. Prefer a stationary worker over a mobile one only if configured. Do not use a hidden score, response speed or total RAM. |
| Result | Return one `recommended` route if there is a unique first choice. Otherwise return `tie` with the equal choices, or `none` with reasons. Stable ID order is for display only. No task means no recommendation. |

An explicit device selection is a hard boundary. A tie needs a choice only
if the user wants to proceed. When no route qualifies, surface the smallest
useful next step: request a permitted refresh, clarify the revision, resolve
an approval or check a specific prerequisite. Do not suggest overriding a
denial. Do not install, wake, queue or substitute anything.

### Example report for the same question in both agents

Each report identifies its own format version, observer, evaluation time,
effective task and selection. Return one row per visible selected machine in
stable ID order. Each row carries permitted identity and association strength,
configuration exceptions if collected, and per-route checks with last attempt,
last observation, context, freshness, outcome and safe reason. Return the
chosen machine **and route** separately from the rows. Mark incomplete coverage
even when one candidate qualifies. Do not claim it beats unmeasured machines.

For example, here is the executor check from C's row. `timeout` describes
the attempt. The last measurement is still true **at its original time**.

```json
{
  "capability": "executor.available",
  "attempt": {"at": "2026-12-17T14:05:00Z", "outcome": "timeout"},
  "observation": {"at": "2026-12-17T13:40:00Z", "value": true},
  "fresh": false,
  "result": "unknown",
  "reason": "no_current_observation"
}
```

Use stable reasons for missing evidence (`no_binding`, `unsupported_on_peer`,
`context_changed`), confirmed mismatches (`wrong_revision`, `below_minimum`)
and policy outcomes (`approval_required`, `policy_input_missing`). An absent
observation has no value or timestamp. A skipped probe has no new attempt.

| Machine | Evidence for this refresh | Fit | Execution policy | Result |
| --- | --- | --- | --- | --- |
| A | Bound Linux executor, clean requested revision, Go 1.24.3 | Ready | Allowed | Recommended |
| B | Same checks, Go 1.23.9, clean Terran summary | Blocked | Allowed | Toolchain below minimum |
| C | Executor check timed out at 14:05 UTC. Last positive check at 13:40 UTC | Unknown | Allowed | Check again when reachable |
| D | Inventory entry only | Unknown | Undetermined | No execution binding |

A fifth, hidden machine produces no row, count or contact. A suitable answer
is: “A meets the Linux and Go requirements for this commit. B has an older
compiler. C last passed at 13:40 UTC but didn't answer at 14:05. D has no
executor. I haven't started the tests.” If A and B had supplied only legacy
summaries, neither toolchain conclusion would be supported.

## Keep history useful without building a monitoring service

Start with the native Go reporter on one host. In a connected fleet the
[Laravel Go gateway](ARCHITECTURE.md#a-fleet-read-never-waits-on-a-queue)
is the reporter. It uses the same Go assessment rules, stores bounded history
in its private database and issues live checks without a queue worker. A cloud
agent can delegate one scoped read through an authorized client. If the gateway
cannot be reached, say the shared view is unavailable. An explicitly requested
local observation is a separate, partial view.

- Keep the latest attempt and latest valid observation per authorized scope,
  machine, enrollment, binding generation, observer, capability and context.
  Compare the previous measurement before replacing it. Match the project and
  revision for task evidence. Report first observation, changed value or lost
  visibility separately. A failed read never creates a configuration change.
- Retain only approved, bounded facts in private local state outside receipts
  and catalogs. Keep one latest task context per project and route for the
  pilot. Replacing it loses historical comparison, never correctness. Drop
  inaccessible history on revocation. No paths, raw errors, command output,
  environment values or file contents enter the agent report or history.
- Merge updates atomically by reporter-issued attempt order, not peer clocks
  or completion order. A late reply cannot overwrite a newer attempt. If
  history is unavailable, label the gap; a fresh successful check still counts.
- Use four concurrent remote calls per reporter process, a shared ten-second
  deadline for SSH and Git probes and no automatic retries. Local filesystem
  reads and history writes can take longer. Discard measurements that arrive
  after the deadline. Respect shorter caller deadlines and provider backoff.
  Mark unstarted checks separately from timeouts. Share identical in-flight
  checks only within the same authorized context. Independent stdio processes
  do not share in-flight work. Cancel shared work only when no reader remains.

## Proof required before relying on recommendations

1. Run the example in both clients against the same isolated fixtures and
   clock. Compare structured decisions, reasons and timestamps. Repeat with
   legacy summaries only, then with a verified local observer. Demonstrate
   the real read path before claiming support for a remote executor.
2. Give one route the right revision and another the right runtime. Neither
   qualifies. Repeat with passing checks split from permission, a reinstalled
   machine, changed checkout, a tied preference and a named offline device.
3. Test a history-only read, empty selection, invalid task, hidden target and
   revoked permission. Expect zero prohibited contacts and no cached disclosure.
   Verify that private paths and peer error text never reach either client.
4. With one local and four remote summaries, compare one reader with five
   simultaneous readers. With all checks overlapping, expect four remote
   calls for identical reads in one process, up to twenty across five separate
   processes. Measure calls, peak concurrency, history writes, API and database
   requests, median and tail latency. Repeat with disjoint permissions.
5. Simulate provider throttling, a hung peer, cancellation, late completion
   and recovery. Confirm no retry storm, no refreshed timestamp on failure,
   and no changes to enrollment, receipts, managed files or project trees.
