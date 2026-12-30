# Terran Connect

**Join a computer once. Ask about it from any approved agent.** An owner can
start a private fleet on a personal laptop without access to another machine.
Adding the next computer requires one approval, not a new SSH relationship
with every existing member.

This is a proposed design, not a setup guide. The first Connect pilot adds
private pairing and a shared view of [fleet status](FLEET_INTELLIGENCE.md).
Pairing changes Connect membership only. It does not [enroll a catalog](README.md#enroll),
install a background service, apply a profile, start work or grant shell access.
The [local CLI](README.md#command-reference) remains usable without Connect.

## The laptop in front of you is enough to start

> **Owner, in a local agent:** Make this my first personal fleet computer.
>
> **Agent:** I can create a private fleet here. This laptop will keep the
> roster. Other devices can reach it only while it's awake and connected.
> Nothing will change in your development environment. Create the fleet?

Creating a shared fleet requires the optional Laravel Go `terran-server`.
If it is absent, offer to install it separately or stay standalone. After
local confirmation the server creates an owner record, fleet ID and private
roster in its own SQLite database. It can run locally on demand. Exposing it
on a private network, running after logout and sharing facts about its host
each require an explicit choice. Local inspection needs none of these.

An existing Terran enrollment is not a Connect fleet. A person with several
enrolled machines can start Connect on a new laptop, then link each existing
installation when it is available. No machine becomes the gateway because it
was enrolled first.

| Starting point | Correct experience |
| --- | --- |
| First personal computer, no network | Create a local fleet explicitly. Defer private sharing until connected. No existing Command Center needs to approve. |
| An existing fleet, new laptop | Open the owner's invitation, sign in to the private network if needed and request membership. Never create a second fleet because discovery timed out. |
| Computer listed but not set up | Keep it as inventory only. The owner chooses that entry when approving the actual installation. |
| Agent running in a cloud workspace | Offer a local setup handoff. The browser's laptop and the agent's execution host are different. Never register the cloud workspace as the laptop. |
| Existing fleet but no reachable approver | Show a pending request or the recovery path. Network sign-in cannot replace owner approval. |

## One gateway keeps the roster; each computer controls its own participation

The **gateway** is the network-facing part of the [Laravel Go server](ARCHITECTURE.md#clients-and-server-share-rules-never-a-writable-filesystem).
It hosts the authoritative roster, access decisions and dated evidence.
**Connect** is the protocol shared by that gateway and native Blood clients
and nodes. The server owns the fleet database. The native daemon runs as
the managed user and never connects directly to the database. Both use the
same assessment rules. No additional broker or per-device server is required.

| Participant | May do with an explicit grant | Does not acquire |
| --- | --- | --- |
| Owner | Approve a particular device and scope, revoke access, move the gateway | An implicit login to a member's OS or agent accounts |
| Client | List visible machines and request permitted checks | Permission to publish this computer, admit devices or execute work |
| Node | Initiate a connection and report allowed facts about itself | A directory of other machines or the right to contact them |
| Gateway | Route typed requests, enforce visibility and retain permitted results | Authority to expand a node's local policy or attest to a disconnected machine's current state |
| Cloud agent | Read an explicitly limited view for its authorized user and context | Permanent device membership, owner approval or access to the home network at large |

A laptop can be both client and node. A client needs no daemon. A node needs
a running process for unattended live checks; a foreground connection is enough
for the pilot. A phone can host an approval UI later without becoming a node.
Shared fleet access works while the gateway is up. The gateway is trusted with
the reports it sees. Compromising it could expose those reports or misrepresent
them. Protect the gateway as an owner device. Only owner controls can change
membership. The first agent-facing operations are read-only.

### Identity survives a rename, not a loss of trust

Keep these records separate from the existing strict inventory, catalog,
enrollment and receipt schemas. Never synchronize credentials through Git.

| Record | Identity and lifetime |
| --- | --- |
| Owner | A local owner established during fleet creation. A future hosted account may map a verified issuer and subject to it. Never use an email or display name as authority. |
| Fleet | Stable fleet ID, one active gateway identity and a generation that changes on handoff or recovery. |
| Machine | Stable [roster ID](DOMAIN.md#a-fleet-names-machines-independently-of-how-agents-reach-them). It can exist with no connection or local catalog. |
| Installation | A device-local key identity for this OS user and installation. A node binds to one machine; an agent-only client needs no machine entry. |
| Membership | Fleet, installation, optional machine, approved grants, revision and active or revoked state. Separate client and reporting grants. |
| Connection | Temporary authenticated channel for one current membership and gateway generation. Reconnecting changes the channel, not the membership. |
| Enrollment | Optional local `command_center_id` and explicitly associated catalog context. Use the ID for correlation only. |

[Existing enrollment](blood/native/enroll.blood) preserves the Command Center ID
on rename and can preserve it on catalog replacement. Neither the ID nor a
matching hostname proves possession of a Connect identity. Replacing the
catalog context invalidates dependent checks and approvals. A new installation
requires fresh pairing even if the owner restores an old enrollment file.

## Pairing has one human decision and two independent checks

Use the installed Tailscale client for the private pilot. Its sign-in gets a
computer onto the private network. Terran separately decides whether that
installation belongs to this fleet. No Terran-hosted account is required.

1. **Find the gateway.** An owner shares a link or QR containing the private
   gateway address, fleet ID and expected gateway identity. It conveys no
   authority. Verify the destination against the trusted invitation. Once
   paired, remember the fleet locally and discover its permitted members from
   the roster. Never scan the network or auto-import the entire tailnet.
2. **Request access locally.** Show the fleet and requested participation on
   the joining computer. Create its private key there using standard platform
   facilities. Send proof of key possession, a request ID, proposed label and
   requested grants. No roster disclosure to pending devices.
3. **Confirm the match.** Show the same short comparison code on both sides,
   bound to the gateway, request and installation key. The owner checks it in
   a trusted local approval surface and confirms what this device can read or
   report. For a reporting node, choose a new or existing roster entry. A
   client alone needs none. The code cannot authorize a request. The agent
   can explain the choice but cannot approve it. Start with approval at the
   gateway itself. Remote approval needs a previously authorized owner client
   with fresh human verification.
4. **Activate once.** Record the approval against the fleet generation, request,
   public key, optional machine and exact scope. The requesting installation proves
   possession again. Atomically consume the approval and activate membership.
   The owner can narrow access; expansion requires another decision on both
   sides. The device receives only its own identity and grants.
5. **Verify the first read.** A client sees only its permitted view. For a new
   reporting node, confirm from an authorized client that exactly one row
   represents the machine. Report separately whether the node connected,
   which checks succeeded and whether a local catalog is enrolled.

Proposed pairing window: ten minutes from request creation, including activation.
Reject, cancel and expire are terminal outcomes. Rate-limit attempts per source
and fleet. Retry a lost response using the same request and key to learn the
committed outcome. Never issue a second membership. Race two approvals or a
revocation against activation under the same authority; revoked access stays
revoked. Never revive a consumed approval after a reinstall or gateway move.

## An agent asks the gateway, not every other machine

For “Which computers do I have?”, the gateway answers from the roster without
contacting any nodes. For “Can my workstation run this revision?”, the client
sends one scoped `fleet_status` request with `refresh: true`. The gateway
limits name resolution to visible machines and checks permission before
reading history or contacting a node. It sends only the named checks, approved
project reference, revision, request ID and deadline over that node's existing
connection. The node checks its own policy and returns typed observations.
It cannot relay the call to a third machine.

The gateway checks membership and authorization again before keeping or
returning the result. It applies the [same readiness rules](FLEET_INTELLIGENCE.md#technical-fit-and-permission-eliminate-candidates-before-preference)
for every harness. A live channel establishes presence only. A stale runtime
check remains stale. No generic forwarding, terminal input or arbitrary command
is part of this protocol.

The native client initiates an authenticated HTTPS request to the gateway.
For a live check, the gateway sends the request down a channel the reporting
node opened. Bind replies to the active installation, fleet generation,
negotiated protocol, request and deadline. Reject mismatches, close old
channels on replacement and require a fresh check after reconnection. Server
workers cannot treat a persisted connection ID as a live route. A future
hosted server must isolate each fleet's channels, records and credentials.

| Connection | Proposed path | Trust boundary |
| --- | --- | --- |
| Local Amp CLI or OpenCode | Short-lived stdio MCP adapter using the local client | Only that client's permitted operations. No owner actions in agent tools. |
| Personal node or remote client | Outbound connection to the private gateway over [Tailscale](https://tailscale.com/docs/reference/connection-types) | Restrict network access to the gateway service. Use standard TLS server verification for pairing and mutual TLS for active installations. Check current membership on each request. |
| Amp cloud pilot | Delegate a scoped read to an authorized personal runner | One reporting host. No permanent registration of an orb and no runner on every machine. |
| Optional direct orb access | [Temporary project-scoped network identity](https://ampcode.com/docs/orbs/customizing#use-tailscale) and an orb-local MCP client | Only the gateway endpoint. Authenticate the workload separately and deny unapproved users, projects and shared contexts. Do not bake identity into snapshots. |
| Future hosted access | Reachable HTTPS MCP endpoint with [OpenCode OAuth](https://opencode.ai/docs/mcp-servers/) or [Amp workload identity](https://ampcode.com/docs/customize/mcp#amp-workload-identity) | A centrally saved Amp MCP server connects from Amp's servers, outside an orb's private network. An owner token alone does not identify who prompted a shared thread. |

For the Amp pilot, give the runner a dedicated OS account with a client-only
membership. Keep owner credentials and gateway state out of that account.
Ordinary work stays in the orb. Only the fleet question goes to the runner.
The runner can do anything its account permits, even outside MCP. If the
agent cannot establish an authorized route, report that limitation rather
than returning an empty fleet or substituting checks from the orb.

Treat the gateway as the only network destination required by a new node.
Tailscale handles direct connections and encrypted relay fallback. Keep an
optional embedded [tsnet](https://tailscale.com/docs/features/tsnet) adapter
outside the dependency-free core if separate network setup becomes a barrier.
Defer a hosted directory until account-only discovery on a fresh device is
worth operating a service. In private mode a new device needs the gateway
locator once. Signing into Tailscale alone cannot find every Terran fleet.

Existing [SSH summaries](README.md#status) remain an explicitly configured
compatibility path. They do not verify installation identity. Do not silently
fall back to SSH after revocation or a refused Connect check, and do not
distribute login keys to make pairing work.

## Work stays with the provider that owns it

An approved client sees the same roster and permitted activity records across
harnesses. Later, a [workload](DOMAIN.md#a-workload-is-a-one-time-request-not-persistent-configuration)
can reference its provider, target, run ID and last confirmed outcome. A second
agent can find the original run without receiving the first agent's transcript.
Opening a live terminal requires separate provider authorization. If the
provider cannot resume a session, show the last result and explain the limit.
Moving code, processes or conversations to another machine is a separate action.

## Disconnect, revoke and recover have different consequences

| Event | Required behavior |
| --- | --- |
| Laptop sleeps or changes networks | Keep the roster entry. Mark the channel disconnected on close or missed liveness deadline. Reconnect with capped exponential backoff and jitter. Refresh checks before claiming readiness. |
| Gateway unreachable | Report the fleet view unavailable. Local inspection and planning continue. No automatic promotion, new admissions or replay of missed requests. |
| Client signs out | Drop its local client access and private cached view. Show separately whether this computer is still reporting as a node. |
| Owner revokes a device | Persist the denial first, cancel pending approvals, close channels and reject late results and reconnects. Stop disclosing its cached facts. External SSH, runner and network access need separate revocation. |
| Device reinstalled or stolen | Revoke the old installation. Explicitly bind a replacement to the roster entry if appropriate. Never transfer grants, private keys or local ownership records. |
| Gateway moves intentionally | Pair the replacement locally, freeze admissions, transfer the authoritative roster and revocations, then retire the old authority before activating the new generation. Require verified rebinding. Do not copy device private keys. |
| Only gateway lost | Recover inventory from an owner-held backup as untrusted candidates. Establish a new trust boundary and pair again. Never restore an old grant snapshot as live authority. Without a backup, start a new fleet. |

The pilot supports **one writer**. A planned move must stop if the old gateway
cannot be retired. For loss or compromise, remove the old gateway's network
access and disconnect clients from it before rebuilding. A disconnected client
cannot learn about a revocation instantly. Do not promise remote erasure of
already delivered data or cancellation of work running outside Connect.

Record joins, grant changes, denials, revocations and gateway transitions in
private audit history with actor, target, time and outcome. Keep approvals and
device credentials out of chats, diagnostics, catalog content and shared logs.
Use reviewed authentication libraries and OS key storage. Before network rollout,
review key custody, certificate renewal, owner verification, recovery and the
[same-user trust boundary](SECURITY.md). A same-user agent with unrestricted
shell access is not isolated by hiding a tool from MCP.

## Prove the smallest useful fleet first

1. Start locally with no legacy machine online. Verify that an orb cannot
   mistake itself for the user's laptop. Keep local enrollment and receipts
   byte-for-byte unchanged throughout pairing.
2. Pair a second personal computer as a reporting node only. Verify a scoped
   read from both local harnesses. The node cannot list peers. An unrelated
   network member cannot read the roster. No new SSH relationships are needed.
3. Exercise lost acknowledgements, concurrent approvals, code expiry, wrong
   gateway identity, sleep, revocation during a check, and reconnect after a
   gateway restart. Verify no duplicate rows, retained access or stale readiness.
4. Repeat the [concurrent fleet checks](FLEET_INTELLIGENCE.md#proof-required-before-relying-on-recommendations)
   through an authorized runner. Measure connection count, requests, storage
   operations and latency. Test rate limits and recovery before unattended use.
5. Rehearse a gateway move and loss recovery against isolated state. Only then
   consider remote owner approvals, a persistent node or a hosted broker.
