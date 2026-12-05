# Security and Environment Boundaries

## Authorization boundary

Development, automated tests and documentation work do not imply permission to
access production. A production operation requires explicit user authorization
that identifies the environment and scope, plus evidence capture and a tested
rollback path. Read-only production access is still production access.

Use isolated development and test systems by default. Example endpoints in
public documentation use reserved names such as `panel.test.example` and
documentation address ranges such as `192.0.2.0/24`; they are not deployment
instructions. Never infer an endpoint, jump path or credential location from a
historical Issue.

## Network operations

- Verify the exact target and SSH host key before an authorized connection.
- Do not scan adjacent ports or hosts. A diagnostic target is one persisted
  business endpoint, not permission to explore a network.
- Provider NAT, DNS, SSH, shared Caddy, host firewall and unrelated services
  are external state. DX-3FV must not mutate them without separate explicit
  authorization.
- DX-3FV defaults to IPv4. On a shared host, this application policy does not
  authorize host-wide IPv6 changes that could affect other services.
- A recovery Panel must remain isolated from production Agents until the
  original Panel has relinquished management and takeover is explicitly
  authorized.

Authenticated Panel diagnostics are product control traffic. They may ask the
configured Agent to test only the persisted stage endpoint for that business.
Current multiport automatic and manual health use three IPv4 TCP Connect
stages. A successful connection is TCP reachability evidence, not arbitrary
application-payload proof. UDP success still requires protocol-appropriate
response evidence whenever a separate workflow claims it.

## Secrets and public artifacts

Credentials and private assets are supplied at runtime through an approved
secret store outside this repository. Never commit or print passwords, Agent
Secrets, JWTs, private keys, database snapshots, proxy URIs, real business
names, production endpoints, NAT mappings, Landing targets or local credential
paths.

Public reports, screenshots, test logs, build artifacts and release archives
must be sanitized and scanned. The private production asset inventory belongs
in the user's controlled backup system, not in this public repository.
