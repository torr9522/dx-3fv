# DX-3FV Current Baseline

> New maintainers and new GPT/Codex sessions must read this file before making
> changes. It describes the current public baseline; historical Issue and
> Release documents remain authoritative for their own point in time.

## 1. Project identity

- Product: DX-3FV, a native traffic-forwarding Panel and Agent system derived
  from the frozen FLVX `3.0.1-rc16` baseline.
- Frozen FLVX commit: `f357b30500ef99a6cf45d18f0c8a1e1881826b57`.
- Frozen FLVX tree: `025c47c85613f4eba341c1e1c5fbd1a1676ca43a`.
- Public repository: <https://github.com/torr9522/dx-3fv>.
- Current stable product release: `v1.0.12` (annotated tag).
- Current Schema: `15`.
- Product commit: `3b2ff6a69ccc872a5f456f882b90e297988184a3`.
- Installer publication commit: `cd42cf16de50a16b600558a30996cd90456d4eaa`.
- Release: <https://github.com/torr9522/dx-3fv/releases/tag/v1.0.12>.

The public history is a sanitized publication history. Use
`docs/history/publication-mapping.md` and `docs/history/source-provenance.md`
when comparing it with the frozen development ancestry.

## 2. Current product architecture

DX-3FV has three forwarding domains with a shared presentation system:

1. **Single-port** uses the original `Forward` model with `TunnelID=0`. An
   entry Node listener forwards directly to one Landing target.
2. **Tunnel** uses real FLVX `Tunnel`/`ChainTunnel`/Relay records. Multiple
   Forward records may share one real Tunnel, but every Forward remains an
   independent business.
3. **Multiport** models `GZ -> IX -> Landing` with `IXPathProfile`, `IXRoute`,
   `IXPortPool`, `IXPortResource`, `IXPortLease`, observations and Runtime rows.

The three pages reuse the common group container, toolbar, business list,
business row, status and action components. Their models, APIs, CRUD,
Runtime, Lease, traffic accounting and diagnosis remain independent. UI reuse
must never become a generic merged business table or a shared mutation path.

The logical current deployment topology has five Node roles: GZ1, Frontsea
IX1, GZ2, QIX and Blind-box IX. Frontsea IX2 is a retired historical test
fixture, not a member of the current five-node topology. Public documentation
does not contain real endpoints, Provider mappings, Landing addresses or
credentials.

## 3. Design constraints

1. Preserve the frozen FLVX Forward, Tunnel and Node compatibility boundary.
2. Never create a synthetic Tunnel to represent a multiport path.
3. Single-port grouping identity is the stable entry Node ID, not its name.
4. Tunnel grouping uses the real Tunnel ID and persisted Node path.
5. Multiport grouping uses the persisted PathProfile Node relationship.
6. Automatic entry allocation randomly selects an available port in
   `10000-65535`.
7. An explicit available manual port may be below `10000` when the Node policy
   permits it; the automatic lower bound does not redefine manual validity.
8. Port ownership is enforced through Resource, Lease and Owner identity.
9. Desired and Observed Runtime state are different facts.
10. Reconciler and reconnect hooks converge persisted state to Agent/GOST
    Runtime; an HTTP/database success alone is not Runtime success.
11. A per-business traffic reset affects only that Forward or IXRoute.
12. The dashboard reset changes the displayed accumulated totals for all three
    business domains in the current Panel, without clearing quota, billing or
    historical accounting.
13. IPv4-only is the DX-3FV default for listeners, dialing and diagnosis.
14. Provider NAT is external state and is never modified by DX-3FV.
15. UDP PASS requires protocol-appropriate response evidence. Never claim UDP
    zero loss or infer UDP success from ICMP, socket creation or TCP Connect.

## 4. Automatic health

`AUTO_HEALTH_CHECK` runs every 60 seconds for every enabled, TCP-capable
business. Each round has a 10-second deadline and checks the configured full
TCP path. Two consecutive failures enter timeout; after timeout, two
consecutive successes restore healthy. Automatic health sends no UDP or Echo
probe and does not append manual diagnosis history. UDP-only businesses are
outside TCP judgment rather than being reported healthy.

## 5. Manual diagnosis

In `v1.0.12`, `MANUAL_DIAGNOSTIC` runs three independent TCP Connect checks:

1. GZ entry Node to IX endpoint.
2. IX Node to Landing `IP:Port`.
3. The actual business entry listener through GZ and IX to Landing.

It records per-stage latency, status and failure location. It does not require
Exact Nonce Payload, TCP Echo, UDP Echo or application-layer response
semantics. TCP Connect PASS proves that the configured TCP connection can be
established; it does not prove arbitrary application payload correctness.

Manual history and automatic health use separate persistence and state
machines. Manual work must not update automatic generation, success/failure
streaks or health status; automatic work must not overwrite manual history.
Legacy Echo commands remain available to other historical/product paths but
are not the `v1.0.12` multiport manual acceptance policy.

## 6. Agent and GOST

- Agent authenticates its Panel WebSocket with the Node-specific Secret.
- Commands and responses correlate with `requestId`; mutation commands are
  serialized and timeouts do not imply Runtime success.
- Agent manages embedded GOST Service, Chain, Listener, Limiter and Runtime
  registries and preserves recoverable configuration across restart.
- Traffic is persisted to a local `0600` outbox before upload. A stable report
  ID and Panel `flow_upload_receipt` transaction make retries idempotent.
- Reconnect hooks and Panel reconcilers restore desired Runtime after Agent or
  Panel interruption.
- Panel and Agent versions are not assumed compatible from their version
  strings alone. Audit protocol, config and Runtime changes before a rollout;
  retain the old binary/config/systemd combination for rollback.

## 7. Runtime environment

The verified release target is Debian 12 amd64 with native binaries, systemd,
Caddy and SQLite. Docker is not part of the formal deployment. Panel defaults
to IPv4 loopback; Agent, GOST listeners, Runtime targets and health/diagnosis
commands use IPv4.

DX-3FV-specific IPv4-only policy is distinct from disabling IPv6 across a
shared host. Do not change host-wide IPv6, shared Caddy or unrelated services
without a separate dependency audit and explicit authorization.

## 8. Development and release rules

- One independent problem gets one Issue ledger entry and one focused commit.
- Read the related historical Issues and architecture decisions before editing.
- Verify current functions, models, APIs and versions from source; never edit
  from an old chat summary alone.
- Research official documentation and mature upstream behavior first. Prefer
  the frozen FLVX/GOST capability already present over a parallel subsystem.
- Use unique annotated tags, never move or overwrite an existing tag.
- Product behavior changes increment the formal version by `0.0.1` under the
  project rule. Stable product releases do not use RC as the normal next step.
- Build and publish only through the documented native workflow. A server-side
  hand patch cannot replace a source fix and formal artifact.
- Push only `torr9522/dx-3fv`; never force push or operate another repository.

## 9. Required validation

- Full `go-backend`, `go-gost` and `go-gost/x` test suites.
- Frontend frozen install, build and lint.
- API/Agent Contract tests, SQLite/Schema migration tests, and Runtime,
  Lease/Owner lifecycle tests for affected behavior.
- Native install, upgrade and rollback exercises for release changes.
- Real Chromium at 1440px desktop and 390px mobile for user workflows.
- Real data-plane evidence for claims about forwarding. Mock/API success cannot
  be presented as real Runtime or network success.
- `git diff --check`, documentation links and Secret scanning before push.

Scale the suite to the change. Documentation-only work must still verify links,
version/Schema consistency, no product-source diff and a clean Secret scan.

## 10. Current limitations and evidence boundaries

- Historical UDP session races were fixed and regression-tested, but public
  networks, Provider NAT and Landing behavior remain external. There is no
  zero-loss or unlimited-capacity SLA.
- `v1.0.12` multiport manual diagnosis is deliberately TCP Connect-only; UDP
  and application payload semantics are not failures merely because this task
  does not test them.
- PostgreSQL large-scale operation, non-amd64 platforms and active-active
  multi-Panel deployment need separate acceptance. WebAuthn challenge state is
  process-local.
- A historical `UNVERIFIED` result records the evidence available at that time;
  it is not automatically a current `FAIL`. Fixed historical bugs remain in
  their original Issue/Release records and must not be restated as open bugs.

See `docs/release/known-issues.md` for the maintained evidence boundary.

## 11. Reading order for a new session

1. `CURRENT_BASELINE.md`
2. `README.md`
3. `AGENTS.md`
4. `docs/architecture/skill-tree.md`
5. `docs/architecture/overview.md`
6. `docs/architecture/module-dependencies.md`
7. `docs/database/schema.md`
8. `docs/agent/protocol.md`
9. `docs/history/development-timeline.md`
10. `docs/history/release-history.md`
11. `docs/issues/README.md`
12. The Issues, tests, operations and release documents related to the task.

A new session does not need to read every Issue. Before changing a feature, it
must read the related Issue history and architecture decisions, then confirm
all relevant behavior against current source.
