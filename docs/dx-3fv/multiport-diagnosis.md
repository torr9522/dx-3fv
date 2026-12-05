# Multiport diagnosis contract

## Current v1.0.12 policy

Automatic and manual diagnosis reuse the same IPv4 TCP Connect primitive but
are different task types with independent lifecycle and storage.

`AUTO_HEALTH_CHECK` runs on the 60-second scheduler with a 10-second round
deadline, checks enabled TCP-capable routes, uses two-failure/two-success
hysteresis and writes only `business_health`. It dispatches no UDP or
`EchoProbe` command.

`MANUAL_DIAGNOSTIC` is started by a user and appends `ix_route_diagnosis`. It
runs exactly three checks:

1. entry/GZ Node to the persisted IX endpoint;
2. IX Node to the persisted Landing target;
3. entry/GZ Node to the actual business Listener, through the complete GZ/IX
   forwarding path to Landing.

Every leg stores method, latency, status and failure reason. A successful TCP
connection is PASS for TCP path reachability. It does not claim an Exact Nonce
round trip or arbitrary application protocol correctness. Legacy
`payloadEcho` fields are accepted for client compatibility but do not change
the manual policy.

Manual work never updates automatic generation, success/failure streaks,
health status or recovery time. Automatic work never creates or overwrites
manual history. Concurrent tasks must not rebuild Runtime/Listener or change
Lease ownership.

## Historical and UDP evidence

Before v1.0.12, controlled Echo modes used random nonce equality to distinguish
payload evidence from socket creation. Those historical records remain
readable and are not reinterpreted. The underlying `EchoProbe`/`UdpPing`
infrastructure may serve other product paths, but it is not the current
multiport manual acceptance rule.

UDP is outside the current automatic and manual multiport health judgment. If
another test claims UDP PASS, it still requires a real protocol-appropriate
payload response; UDP socket creation, ICMP and TCP results cannot prove it.
