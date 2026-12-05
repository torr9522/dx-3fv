# Port Resource Model

## Identity and policy

Port ownership is scoped by immutable Node ID, internal listener port and
protocol, never by display name or public IP alone. Two Nodes behind the same
public address remain different owners with separate pools, resources, leases,
runtime observations and Agent identities.

For current automatic entry allocation, an empty input requests a random
available port in `10000-65535`. An explicitly supplied available port is
validated against the Node policy and may be below `10000`; the automatic lower
bound does not redefine manual validity. SSH, system listeners, administrator
reservations and observed conflicts are always unavailable.

TCP and UDP are separate resource dimensions. A TCP+UDP request reserves both
for the same numeric port atomically or reserves neither.

## Direct and NAT-backed pools

A direct Node policy describes eligible internal listener ports. Eligibility
does not prove availability: allocation also checks persistent ownership,
original FLVX Forward/Tunnel ownership, exclusions, runtime observations and
the actual Agent bind result.

A NAT-backed IX pool contains only provider mappings that an administrator has
declared and verified. `IXPortResource` stores public address/port separately
from the internal address/listener port and protocol capability. DX-3FV never
creates or changes Provider NAT and never invents an undeclared mapping.

The current logical production topology contains GZ1, Frontsea IX1, GZ2, QIX
and Blind-box IX. Real endpoints, ranges and mappings are private deployment
assets and are intentionally absent from this public document. Frontsea IX2 is
a retired historical test fixture; historical regression evidence involving it
does not make it a current production Node or pool.

## Allocation invariants

- `IXPortResource` represents declared capacity; `IXPortLease` and its Owner
  represent durable allocation; observations represent runtime evidence.
- Manual and automatic allocation use the same transaction and lifecycle.
- Database uniqueness constraints, not only an in-process mutex, arbitrate
  concurrent ownership.
- Delete marks a lease pending release. Reuse is allowed only after all owned
  listeners are observed absent.
- Agent or Panel restart preserves ownership and resumes reconciliation.
- A manual bind conflict is returned to the caller. Automatic allocation may
  record the conflict and try another eligible candidate.
- Invalid, ambiguous, unverified or exhausted resources fail explicitly and
  are never silently replaced with another mapping.

Pool declarations and exclusions must be restored from the private deployment
backup. They must not be reconstructed from examples in public documentation.
