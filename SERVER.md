# Terran Server

**One private Laravel Go process and one SQLite file.** The first useful
test is simple: ask Amp on one laptop whether another laptop can test a
commit, put that laptop to sleep, then ask OpenCode what Terran last saw.
Both agents should agree about what was checked and when.

This is a proposal. Build the [local report](ARCHITECTURE.md#first-milestone-the-same-read-only-answer-in-amp-and-opencode)
first. Add the server when two clients need the same roster and history.
Keep the standalone CLI independent. A client that only asks questions needs
no background service. A reporting device can run in the foreground for the trial.

## One owner runs one gateway

Run `terran-server` under its own unprivileged account on a trusted host.
Keep the database on local disk. The owner explicitly creates the fleet and
enables private access through Tailscale. No public endpoint or Terran account.
If the host sleeps, say the shared view is unavailable. Local work continues.

Use the [separate server module](ARCHITECTURE.md#the-dependency-points-from-the-server-to-the-core).
Laravel Go handles [HTTP routes](https://github.com/laravel/go-framework/blob/v0.4.0/docs/structure.md),
migrations and [SQLite transactions](https://github.com/laravel/go-framework/blob/v0.4.0/docs/database.md#transactions).
The shared native Blood rules decide visibility and readiness. Start with handlers
for pairing, reports and node connections. No separate services or dashboard.

## The agent gets one tool: `fleet_status`

Local Amp and OpenCode use the native MCP adapter. Hosted Amp can delegate
one read through a restricted client-only runner. Neither agent approves
devices. The private HTTPS interface underneath the adapter has three jobs:

| Job | Contract |
| --- | --- |
| Join | Follow [Connect pairing](CONNECT.md#pairing-has-one-human-decision-and-two-independent-checks). Only the owner confirms the key and scope locally. Consume the approval and record membership in one transaction. Retrying a lost reply returns the same decision. |
| Read | `POST /api/v1/fleet/status` accepts the [existing proposed report inputs](FLEET_INTELLIGENCE.md#one-request-produces-one-explainable-report). Without a refresh, answer entirely from SQLite. |
| Check | A reporting node opens `GET /api/v1/node/events` and sends results to `POST /api/v1/node/replies`. Use [server-sent events](https://github.com/laravel/go-framework/blob/v0.4.0/docs/responses.md#event-streams) for named checks. No inbound port on the laptop and no shell commands. |

Use mutual TLS for paired installations. Check current permissions before
contacting a device and again before saving or disclosing results. Trust no
caller identity from the model. Revoke in storage first, then close the stream
and discard late replies. Do not fall back to SSH when Connect refuses a read.

## Store only what must survive a restart

| Location | Contents |
| --- | --- |
| SQLite | Fleet identity, stable machine IDs, pairing decisions, installation grants and revocations, a short audit trail and the latest permitted evidence. Keep last attempt and last successful measurement separate. |
| Gateway memory | Active connections, deadlines and in-flight checks. A restart clears presence. Reconnect without replaying old checks. |
| Each device | Private key, local permissions, checkout paths, catalogs, holds, receipts and recovery files. None belong in the fleet database. |

For a live refresh, read the permitted targets together, release the database
transaction, then ask only those nodes. Match each reply to its installation,
connection, request and deadline. Save results in attempt order. A timeout
leaves the previous measurement dated and current readiness `unknown`.
An invalid selection contacts nobody. A missing database stops the server
instead of creating an empty fleet.

## Stop when the two-laptop read works

Pair once, compare both agents, disconnect the reporting laptop, restart the
gateway and revoke access during a check. Verify that no duplicate machine,
stale readiness or unauthorized results appear. Run the [concurrent read cases](FLEET_INTELLIGENCE.md#proof-required-before-relying-on-recommendations)
against real SQLite and streams before relying on it.

No queue, worker or scheduler for this version. Even a future approved update
can start with a device pulling its latest eligible release on reconnect.
Add a workflow only if the server needs to advance a task while nobody is
connected. A one-off job must never replay when a laptop wakes.
