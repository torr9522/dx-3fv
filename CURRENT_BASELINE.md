# DX-3FV Current Baseline

- **Current Official Stable Release**: `v2.0.3` (on `main`; supersedes `v2.0.2` with landing host role, single-binary Agent `landing` lightweight mode, 6-pair own-host TCP bidirectional speedtest, `1280×720`/`1366×768` host table responsive layout, `DX3FV-0280`–`DX3FV-0286` hardening, and updated context-free skill tree & knowledge base)
- **Active Unreleased Stability Candidate (Local Dev Only)**: branch `fix/v2.0.4-round24-stability`, tested internal build `dev-20261224-2603461` (product commit `260346176af4f9908623da6da1cb0c83d178c47f`) — unifies IX NAT/discrete/speedtest/SSH port governance (`DX3FV-R23-01`–`07`), fixes business monitor offline-node attribution (`DX3FV-R23-08`), and hardens Panel-side WebSocket heartbeat with monotonic clock + `WriteControl` + bounded 3s singleflight Ping preflight (`DX3FV-R23-09`). Schema remains `21`, `go-gost/` is untouched, and `v2.0.4` is **NOT** released yet.
- **Previous Official Stable Releases**: `v2.0.2` (`56dd2a90b7439a3136be25a0fe2efac51a6a4403`), `v2.0.1` (`65cf7c3627be15b190b150e16b37e14272657dd4`), `v2.0.0`, `v1.0.12` (`3b2ff6a69ccc872a5f456f882b90e297988184a3`, pre-v2 `main` archived at `ef31d0c9ea62bdca277f2ecff3b487554958b044` via `archive/pre-v2.0.0-remote-20261222`)
- **Historical Pre-release**: `v2.0.0-rc.1` (archived; no further RC/prereleases will ever be created)
- **Versioning Policy**: Direct official releases only (no RC/Beta/Alpha/Preview/Prerelease). Strict decimal patch progression: `v2.0.0` -> `v2.0.1` -> `v2.0.2` -> `v2.0.3` -> ... -> `v2.0.9` -> `v2.1.0` (never `v2.0.10`; never overwrite published tags or releases; never force push). Pure documentation revisions may land as standalone docs commits without cutting a product release.
- **Database Schema**: `21` (`flavor=round14b-speedtest-only`, unchanged since `v2.0.0`)
- **Panel / Agent Compatibility**: `Panel v2.0.3` is 100% compatible with existing `Agent v2.0.1` / `v2.0.2` (`normal` entry & IX nodes do NOT need to be upgraded or restarted when upgrading Panel to `v2.0.3`). New `landing` nodes require `Agent v2.0.3` (`AGENT_MODE=landing`).
- **Product Positioning**: Personal-use IPv4 forwarding management panel (native Go 1.26.11 + SQLite WAL + React/Node 22.23.4 + GOST v3 + Caddy on Debian 12 amd64)
- **Permanent Exclusions**: Server replacement / permanent takeover / auto host migration (abandoned), external third-party speedtest / public speedtest nodes (cancelled), UDP speedtest (not planned), Guangzhou business forwarding TLS (forbidden), unnecessary background daemons
- **Context-Free Handover Entrypoint**: [docs/development/START-HERE.md](./docs/development/START-HERE.md)
- **Complete Engineering Skill Tree**: [docs/development/SKILL-TREE.md](./docs/development/SKILL-TREE.md) & [docs/architecture/skill-tree.md](./docs/architecture/skill-tree.md)
- **Self-Contained Knowledge Base**: [docs/dx-3fv/KNOWLEDGE-BASE.md](./docs/dx-3fv/KNOWLEDGE-BASE.md)
- **Development Timeline**: [docs/history/development-timeline.md](./docs/history/development-timeline.md)
- **Historical Pitfalls & Decisions**: [docs/history/pitfalls-and-decisions.md](./docs/history/pitfalls-and-decisions.md)
- **Historical Issues Index**: [docs/issues/README.md](./docs/issues/README.md) & [docs/issues/DX3FV-0280-to-0286-v2.0.3-ledger.md](./docs/issues/DX3FV-0280-to-0286-v2.0.3-ledger.md)
- **Round 23–24 Stability Ledger**: [docs/issues/DX3FV-R23-to-R24-stability-ledger.md](./docs/issues/DX3FV-R23-to-R24-stability-ledger.md)
