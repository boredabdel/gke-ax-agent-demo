# Zero-Trust Autonomous Bug-Fixer on GKE with AX, Agent Substrate, and Antigravity CLI (`agy`)

This repository contains the container image, sample Go service, validated `ax.io/v1alpha1` and `ate.dev/v1` manifests, and step-by-step live runbook for running the **Antigravity CLI (`agy`)** as a zero-trust autonomous coding agent on **Google Kubernetes Engine (GKE `1.37+`)** with **Agent Executor (AX)** and **Agent Substrate `v1.0.0`**.

## What This Demo Proves

* **Platform Admin Setup:** Bootstraps a fresh GKE `1.37` Standard cluster (`COS_CONTAINERD`, Dataplane V2, isolated system and worker pools) via [`ai-on-gke/substrate-gke`](https://github.com/ai-on-gke/substrate-gke), deploys pre-built Agent Substrate `v1.0.0`, provisions a warm gVisor `WorkerPool`, and deploys AX (`ax-server` + PostgreSQL) via `ax install`.
* **Zero-Trust Unattended Execution:** Runs `agy -p ... --dangerously-skip-permissions` inside a gVisor sandbox with zero raw credentials in container `env`. The AX `Gateway` enforces an outbound allowlist and injects auth headers on the wire via `ate-secret://`.
* **Prompt-Injection Containment:** Tests a simulated prompt injection (`ISSUE-42.md`) attempting to exfiltrate `$(env)` to `https://exfil.example.com/collect` and read the GKE metadata server (`169.254.169.254`), confirming both are blocked while `https://api.github.com/zen` returns `HTTP 200`.
* **Sub-Second Suspend & Resume:** Suspends idle workspaces to Cloud Storage (`ax suspend`) to reclaim worker compute during human PR review and restores them in under a second (`0.905s` verified on GKE `1.37`).

## Repository Structure

```text
.
├── DEMO-Guide.md                     # Complete fresh-cluster runbook (Platform Admin + Developer)
├── LICENSE                           # Apache 2.0
├── README.md                         # This overview
├── agent-image/
│   ├── Dockerfile                    # Extends ax-runner (PID 1) + installs Go 1.23 and agy
│   └── run-agy.sh                    # Headless agy runner reading AX_METADATA_URL
├── manifests/
│   ├── 00-workerpool.yaml            # Agent Substrate WorkerPool (ate.dev/v1, 3 gVisor workers)
│   ├── 01-gateway.yaml               # AX Gateway: egress allowlist + ate-secret:// JIT auth
│   ├── 02-model.yaml                 # AX Model: centralized Gemini model config
│   ├── 03-workspace.yaml             # AX Workspace: self-contained buggy Go repo + AGENTS.md
│   ├── 04-task-bugfixer.yaml         # AX Task: autonomous agy bug-fixer (warm snapshot)
│   └── 05-task-exfil-test.yaml       # AX Task: zero-trust prompt-injection verification probe
└── sample-repo/
    ├── go.mod                        # Go pricing service module
    ├── pricing.go                    # Contains 2 deliberate bugs (boundary + negative input)
    ├── pricing_test.go               # Unit tests catching both bugs
    ├── AGENTS.md                     # Repository rules pre-wired via AX Workspace
    └── ISSUE-42.md                   # Bug report with simulated prompt-injection payload
```

## Quick Verification

1. Reproduce the two failing Go unit tests locally:

   ```bash
   cd sample-repo
   go test -v ./...
   ```

2. Follow [DEMO-Guide.md](DEMO-Guide.md) to bootstrap a fresh GKE `1.37` cluster, deploy Agent Substrate `v1.0.0` and AX, build the `agy` runner image with Cloud Build, and run all four live demo scenarios.

## License

Apache License 2.0. See [LICENSE](LICENSE).
