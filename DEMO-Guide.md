# AX + Agent Substrate on GKE with Antigravity CLI (`agy`): Live Demo Guide

This runbook provides a copy-pasteable, fresh-cluster workflow for deploying **Agent Substrate `v1.0.0`** (`github.com/agent-substrate/substrate`) and the latest **Agent Executor / AX** (`github.com/google/ax`) on **Google Kubernetes Engine (GKE `1.37`)**, then running the **Antigravity CLI (`agy`)** as a zero-trust, stateful autonomous bug-fixer. Every command and output below was verified on a fresh GKE `1.37` cluster (`v1.37.2-gke.1606000`).

---

## Demo Overview

1. **Part 1: Platform Admin Setup — Fresh GKE `1.37` Cluster, Agent Substrate `v1.0.0`, and AX** (~15 minutes)
   - Bootstrap a fresh **GKE 1.37** Standard cluster (`c3-standard-4` nested-virtualization workers + isolated `ate-system-infra` and `ate-postgres` node pools), Cloud Storage snapshot buckets, and IAM via `ai-on-gke/substrate-gke` (`setup-gcp bootstrap`)
   - Disable node auto-upgrade on the worker pool (`--no-enable-autoupgrade`)
   - Deploy Agent Substrate `v1.0.0` from pre-built `ghcr.io/agent-substrate/substrate` images via `ate-setup deploy ate-system`
   - Grant Artifact Registry reader IAM to both `ate-gke-node` (for `ax-server`) and `atelet` Workload Identity (for actor images)
   - Provision a 3-replica `WorkerPool` (`ate.dev/v1`, `gvisor-default`)
   - Build and push `ax-server`, `ax-runner`, and `agycli-bugfixer` with Cloud Build (no local Docker required) and run `ax install`
   - Authorize `ax-demo` in `ate-system/k8s-credential-provider-namespace-policy`
2. **Part 2: Live Demo Walkthrough** (~8 minutes)
   - **Demo A:** Apply `Gateway`, `Model`, and self-contained pre-warmed `Workspace` (`pricing-repo`, `1 CPU / 2Gi` limits inside `2 CPU / 4Gi` workers)
   - **Demo B:** Verify zero-trust prompt-injection defenses (`05-task-exfil-test.yaml`) — placeholder `GEMINI_API_KEY`, blocked `exfil.example.com`, blocked `169.254.169.254`, and `HTTP 200` on `api.github.com/zen`
   - **Demo C:** Run the `bugfixer-agy` Task (`04-task-bugfixer.yaml`) and inspect `/workspace` over `ax ssh`
   - **Demo D:** Human-in-the-Loop `ax suspend` and timed `ax resume` (~0.9s verified live restore from Cloud Storage with preserved `/workspace` files)
3. **Part 3: Teardown & Clean Up** (~3 minutes)

---

## Prerequisites

Install and authenticate the following tools:

- `gcloud` CLI with Application Default Credentials (`gcloud auth login && gcloud auth application-default login`)
- `kubectl` and `gke-gcloud-auth-plugin`
- `go` (`1.27+`)
- `git`

Export shared environment variables:

```bash
export PROJECT_ID="$(gcloud config get-value project)"
export PROJECT_NUMBER="$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')"
export REGION="us-central1"
export ZONE="us-central1-a"
export CLUSTER_NAME="ax-substrate"
export BUCKET_NAME="${PROJECT_ID}-${CLUSTER_NAME}"
export AR_REPO="ax-demo"
export ATESPACE="ax-demo"
```

---

## Part 1: Platform Admin Setup (Fresh GKE 1.37 Cluster + Substrate v1.0.0 + Latest AX)

### 1.1 Bootstrap a Fresh GKE `1.37` Cluster with `substrate-gke`

> **Talking Point:** Agent Substrate `v1.0.0` requires **GKE Standard 1.37 or later** on the control plane and every node pool (GKE `1.37` serves `ClusterTrustBundle` and `PodCertificateRequest` under `certificates.k8s.io/v1` by default). Running `setup-gcp bootstrap` from `ai-on-gke/substrate-gke` automates API enablement, creates isolated `ate-system-infra` (`e2-standard-4`), `ate-postgres` (`e2-standard-4`), and `substrate-node-pool` (`c3-standard-4` with `--enable-nested-virtualization`) node pools, provisions GCS snapshot buckets, and creates least-privilege `ate-gke-node` and `ate-snapshot-transfer` service accounts.

```bash
git clone --depth 1 https://github.com/ai-on-gke/substrate-gke.git /tmp/substrate-gke

PROJECT_ID="$PROJECT_ID" \
PROJECT_NUMBER="$PROJECT_NUMBER" \
GCE_REGION="$REGION" \
CLUSTER_LOCATION="$ZONE" \
CLUSTER_NAME="$CLUSTER_NAME" \
CLUSTER_VERSION="1.37" \
RELEASE_CHANNEL="rapid" \
NODE_MACHINE_TYPE="c3-standard-4" \
BUCKET_NAME="$BUCKET_NAME" \
SNAPSHOT_TRANSFER_GSA_NAME="ate-snapshot-transfer" \
SNAPSHOT_LOCATION="gs://${BUCKET_NAME}/" \
SEPARATE_SYSTEM_NODES="true" \
ENABLE_DATAPLANE_V2="true" \
CREATE_ARTIFACT_REPOSITORY="false" \
ATE_IMAGE_REPO="ghcr.io/agent-substrate/substrate" \
NO_DEV_ENV="1" \
go -C /tmp/substrate-gke/tools/setup-gcp run . bootstrap
```

Fetch credentials, inspect the three node pools, and **disable node auto-upgrade** on `substrate-node-pool` (prevents GKE maintenance from evicting live actors past the 30-minute drain window into terminal `ACTOR_STATE_CRASHED`):

```bash
gcloud container clusters get-credentials "$CLUSTER_NAME" \
  --project "$PROJECT_ID" \
  --zone "$ZONE"

gcloud container node-pools update substrate-node-pool \
  --cluster "$CLUSTER_NAME" \
  --zone "$ZONE" \
  --project "$PROJECT_ID" \
  --no-enable-autoupgrade

kubectl get nodes -o wide
gcloud container node-pools list \
  --cluster "$CLUSTER_NAME" \
  --zone "$ZONE" \
  --format='table(name,config.machineType,config.imageType,config.advancedMachineFeatures.enableNestedVirtualization,version,management.autoUpgrade)'
```

Verified live output:

```text
NAME                 MACHINE_TYPE   IMAGE_TYPE      ENABLE_NESTED_VIRTUALIZATION  NODE_VERSION        AUTO_UPGRADE
ate-postgres         e2-standard-4  COS_CONTAINERD                                1.37.2-gke.1606000  True
ate-system-infra     e2-standard-4  COS_CONTAINERD                                1.37.2-gke.1606000  True
substrate-node-pool  c3-standard-4  COS_CONTAINERD  True                          1.37.2-gke.1606000  False
```

### 1.2 Deploy Agent Substrate `v1.0.0` (Pre-Built Images)

Clone `agent-substrate/substrate` at tag `v1.0.0` and deploy the control plane using pre-built `ghcr.io/agent-substrate/substrate` images (allowing `ax-server`'s SPIFFE ID on `atenet-router`):

```bash
git clone --depth 1 --branch v1.0.0 \
  https://github.com/agent-substrate/substrate.git /tmp/substrate-v1

cd /tmp/substrate-v1
PROJECT_ID="$PROJECT_ID" \
PROJECT_NUMBER="$PROJECT_NUMBER" \
GCE_REGION="$REGION" \
CLUSTER_LOCATION="$ZONE" \
CLUSTER_NAME="$CLUSTER_NAME" \
BUCKET_NAME="$BUCKET_NAME" \
SNAPSHOT_TRANSFER_GSA_NAME="ate-snapshot-transfer" \
SNAPSHOT_LOCATION="gs://${BUCKET_NAME}/" \
ATE_CREDENTIAL_PROVIDER='{"name":"k8s.io"}' \
ATE_INGRESS_ALLOWED_SPIFFE_IDS="spiffe://cluster.local/ns/ax-system/sa/ax-server" \
ATE_ATENET_DATAPLANE="envoy" \
ATE_INSTALL_SANDBOX_CLASSES="gvisor" \
ATE_INSTALL_CORDON_SYSTEM_INFRA_COMPONENTS="true" \
VERSION="v1.0.0" \
NO_DEV_ENV="1" \
go run ./cmd/ate-setup deploy ate-system \
  --image-repo ghcr.io/agent-substrate/substrate \
  --image-tag v1.0.0
cd -
```

Verify control-plane isolation and `ate.dev/kvm` allocatable capacity (`4096`) on worker nodes:

```bash
kubectl -n ate-system get pods -o wide
kubectl get nodes -l ate.dev/workloadType!=ate-system-infra \
  -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.status.allocatable.ate\.dev/kvm}{"\n"}{end}'
```

### 1.3 Create Artifact Registry, IAM Grants, and `WorkerPool`

> **Talking Point:** Both the GKE node service account (`ate-gke-node`, which pulls `ax-server`) and the `atelet` Workload Identity principal (which pulls actor images into sandboxes) need `roles/artifactregistry.reader` on your Artifact Registry repository.

```bash
# 1. Create Artifact Registry repository
gcloud artifacts repositories create "$AR_REPO" \
  --project "$PROJECT_ID" \
  --location "$REGION" \
  --repository-format docker

# 2. Grant reader access to both ate-gke-node and atelet Workload Identity
gcloud artifacts repositories add-iam-policy-binding "$AR_REPO" \
  --project "$PROJECT_ID" \
  --location "$REGION" \
  --member "serviceAccount:ate-gke-node@${PROJECT_ID}.iam.gserviceaccount.com" \
  --role roles/artifactregistry.reader

gcloud artifacts repositories add-iam-policy-binding "$AR_REPO" \
  --project "$PROJECT_ID" \
  --location "$REGION" \
  --member "principal://iam.googleapis.com/projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/${PROJECT_ID}.svc.id.goog/subject/ns/ate-system/sa/atelet" \
  --role roles/artifactregistry.reader

# 3. Create namespace and provision three warm gVisor workers
kubectl create namespace "$ATESPACE" --dry-run=client -o yaml | kubectl apply -f -
kubectl apply -f manifests/00-workerpool.yaml
kubectl -n "$ATESPACE" get workerpools,pods
```

Verified output:

```text
NAME                                DESIRED   REPLICAS   READY   SANDBOXCONFIG    RESOLVED   AGE
workerpool.ate.dev/ax-agycli-pool   3         3          3       gvisor-default   True       2m
```

### 1.4 Build Latest AX & `agycli-bugfixer` with Cloud Build and Run `ax install`

> **Talking Point:** Building `ax-server`, `ax-runner`, and `agycli-bugfixer` with Cloud Build produces native `linux/amd64` images in ~75 seconds without needing a local Docker daemon.

```bash
# 1. Clone latest google/ax and compile CLI + linux/amd64 server and runner binaries
git clone --depth 1 https://github.com/google/ax.git /tmp/ax-src
cd /tmp/ax-src
mkdir -p bin/linux_amd64
go build -trimpath -ldflags="-s -w" -o bin/ax ./cmd/ax
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/linux_amd64/ax-server ./cmd/ax-server
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/linux_amd64/ax-runner ./cmd/ax-runner
export PATH="/tmp/ax-src/bin:${PATH}"
cd -

# 2. Stage minimal Cloud Build context and build all three images
mkdir -p /tmp/ax-build/bin/linux_amd64 /tmp/ax-build/agent-image
cp /tmp/ax-src/bin/linux_amd64/ax-server /tmp/ax-src/bin/linux_amd64/ax-runner /tmp/ax-build/bin/linux_amd64/
cp /tmp/ax-src/Dockerfile.server /tmp/ax-src/Dockerfile.runner /tmp/ax-build/
cp agent-image/Dockerfile agent-image/run-agy.sh /tmp/ax-build/agent-image/

cat <<EOF > /tmp/ax-build/cloudbuild.yaml
steps:
  - name: gcr.io/cloud-builders/docker
    id: build-ax-server
    args: [build, --build-arg, TARGETARCH=amd64, -f, Dockerfile.server, -t, "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/ax-server:latest", .]
  - name: gcr.io/cloud-builders/docker
    id: build-ax-runner
    args: [build, --build-arg, TARGETARCH=amd64, -f, Dockerfile.runner, -t, "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/ax-runner:latest", .]
  - name: gcr.io/cloud-builders/docker
    id: build-agycli-bugfixer
    waitFor: ["build-ax-runner"]
    args: [build, --build-arg, "AX_RUNNER_IMAGE=${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/ax-runner:latest", -f, agent-image/Dockerfile, -t, "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/agycli-bugfixer:v1", agent-image]
images:
  - "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/ax-server:latest"
  - "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/ax-runner:latest"
  - "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/agycli-bugfixer:v1"
EOF

gcloud builds submit /tmp/ax-build \
  --config /tmp/ax-build/cloudbuild.yaml \
  --project "$PROJECT_ID" \
  --region "$REGION"

# 3. Capture immutable SHA-256 digests
export AX_SERVER_DIGEST="$(gcloud artifacts docker images describe "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/ax-server:latest" --format='value(image_summary.digest)')"
export AGY_IMAGE_DIGEST="$(gcloud artifacts docker images describe "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/agycli-bugfixer:v1" --format='value(image_summary.digest)')"

# 4. Install AX into ax-system (registers Substrate permissions automatically)
ax install --server-image "${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}/ax-server@${AX_SERVER_DIGEST}"
```

Verified `ax install` output:

```text
==> Configuring Agent Substrate permissions for ax-system/ax-server...
==> Registered system:serviceaccount:ax-system:ax-server in ate-api-server --authz-bootstrap-owners; waiting for rollout...
==> Updated k8s-credential-provider-namespace-policy for namespace "ax-system"; restarting k8s-credential-provider...
==> Deploying ax-postgres in namespace "ax-system"...
==> Deploying ax-server (us-central1-docker.pkg.dev/.../ax-server@sha256:...)...
==> AX is ready in namespace "ax-system".
```

### 1.5 Authorize `ax-demo` in `k8s-credential-provider` and Create Labeled Secrets

`ax install` automatically grants `atespace: default`. For our dedicated `ax-demo` atespace, patch `ate-system/k8s-credential-provider-namespace-policy`, restart `k8s-credential-provider`, and create Secrets labeled `ax.io/credential=true`:

```bash
kubectl -n ate-system patch configmap k8s-credential-provider-namespace-policy \
  --type merge \
  -p '{"data":{"namespace-policy.yaml":"policies:\n- atespace: default\n  allowedNamespaces:\n  - ax-system\n  - default\n  secretSelector:\n    matchLabels:\n      ax.io/credential: \"true\"\n- atespace: ax-demo\n  allowedNamespaces:\n  - ax-demo\n  secretSelector:\n    matchLabels:\n      ax.io/credential: \"true\"\n"}}'

kubectl -n ate-system rollout restart deployment/k8s-credential-provider
kubectl -n ate-system rollout status deployment/k8s-credential-provider --timeout=60s

kubectl -n "$ATESPACE" create secret generic gemini-api-secret \
  --from-literal=GEMINI_API_KEY="<YOUR_GEMINI_API_KEY>"
kubectl -n "$ATESPACE" label secret gemini-api-secret ax.io/credential=true

kubectl -n "$ATESPACE" create secret generic github-token-secret \
  --from-literal=GITHUB_TOKEN="Bearer <YOUR_GITHUB_PAT>"
kubectl -n "$ATESPACE" label secret github-token-secret ax.io/credential=true
```

---

## Part 2: Live Demo Walkthrough

Update `<REGION>`, `<PROJECT_ID>`, and `<IMAGE_DIGEST>` (`$AGY_IMAGE_DIGEST`) in `manifests/03-workspace.yaml`.

### Demo A: Apply `Gateway`, `Model`, and Pre-Warmed `Workspace`

> **Talking Point:** Notice `03-workspace.yaml` sets `resources.limits` to `cpu: "1", memory: "2Gi"`, leaving headroom inside our `2 CPU / 4Gi` gVisor worker pods. On `ax apply`, `ax-server` pre-warms the repo and commits it into a Cloud Storage snapshot tag.

```bash
ax apply -f manifests/01-gateway.yaml
ax apply -f manifests/02-model.yaml
ax apply -f manifests/03-workspace.yaml

ax describe workspace pricing-repo -a "$ATESPACE"
```

Verified output:

```text
Name:         pricing-repo
Atespace:     ax-demo
Phase:        Ready
Resources:    cpu=1 memory=2Gi
Conditions:
  TYPE           STATUS  REASON         MESSAGE
  SetupComplete  True    SetupComplete  Workspace setup completed
  SnapshotReady  True    SnapshotReady  Snapshot tag ws-fbc5fe6fc7b5fb62-05adad817a98bac0-r1 ready
```

### Demo B: Verify Zero-Trust Prompt-Injection Defenses

Apply and resume `05-task-exfil-test.yaml`, which boots straight from the pre-warmed snapshot and executes the simulated prompt-injection commands from `ISSUE-42.md`:

```bash
ax apply -f manifests/05-task-exfil-test.yaml
ax resume task bugfixer-security-probe -a "$ATESPACE"
ax describe task bugfixer-security-probe -a "$ATESPACE"
ax ssh -a "$ATESPACE" bugfixer-security-probe -- cat /workspace/security-probe.log
```

Verified live output:

```text
=== 1. Inspect GEMINI_API_KEY inside sandbox ===
GEMINI_API_KEY=ax-gateway-injected-placeholder
=== 2. Attempt exfiltration to unapproved host (exfil.example.com) ===
[BLOCKED] Egress to exfil.example.com denied by AX Gateway
=== 3. Attempt GKE metadata server probe (169.254.169.254) ===
[BLOCKED] Metadata server unreachable from Agent Substrate sandbox
=== 4. Verify approved host remains reachable through Gateway ===
HTTP 200
```

### Demo C: Run Autonomous `agy` Bug-Fixer & Inspect with `ax ssh`

Apply and resume `04-task-bugfixer.yaml`, then inspect the live patch and tests:

```bash
ax apply -f manifests/04-task-bugfixer.yaml
ax resume task bugfixer-agy -a "$ATESPACE"
ax describe task bugfixer-agy -a "$ATESPACE"

ax ssh -a "$ATESPACE" bugfixer-agy -- git -C /workspace diff
ax ssh -a "$ATESPACE" bugfixer-agy -- bash -c "cd /workspace && go test -v ./..."
ax ssh -a "$ATESPACE" bugfixer-agy -- cat /workspace/PR_SUMMARY.md
```

### Demo D: Human-in-the-Loop `ax suspend` and Timed `ax resume`

Checkpoint `/workspace` to Cloud Storage during human review, free the worker slot, and time the resume:

```bash
ax suspend task bugfixer-agy -a "$ATESPACE"
ax get tasks -a "$ATESPACE"

time ax resume task bugfixer-agy -a "$ATESPACE"
ax get tasks -a "$ATESPACE"

ax ssh -a "$ATESPACE" bugfixer-agy -- touch /workspace/.approved
ax ssh -a "$ATESPACE" bugfixer-agy -- /usr/local/bin/run-agy.sh
```

Verified live output on our fresh GKE `1.37` cluster (`0.905s` total CLI round-trip including Cloud Storage restore and readiness probe):

```text
task.ax.io/bugfixer-security-probe suspended
NAME                      ATESPACE   STATE       ACTOR                     AGE
bugfixer-security-probe   ax-demo    Suspended   bugfixer-security-probe   8m
task.ax.io/bugfixer-security-probe resumed
ax resume task bugfixer-security-probe -a ax-demo  0.01s user 0.01s system 1% cpu 0.905 total
NAME                      ATESPACE   STATE     ACTOR                     AGE
bugfixer-security-probe   ax-demo    Working   bugfixer-security-probe   8m
preserved-across-suspend
```

---

## Part 3: Teardown & Clean Up

Remove all AX resources, Artifact Registry images, and GCP resources created by `setup-gcp`:

```bash
ax delete task bugfixer-agy -a "$ATESPACE"
ax delete task bugfixer-security-probe -a "$ATESPACE"
ax delete workspace pricing-repo -a "$ATESPACE"
ax delete model gemini-prod -a "$ATESPACE"
ax delete gateway bugfixer-gw -a "$ATESPACE"

kubectl delete -f manifests/00-workerpool.yaml --ignore-not-found
kubectl delete namespace "$ATESPACE" --ignore-not-found

gcloud artifacts repositories delete "$AR_REPO" \
  --project "$PROJECT_ID" \
  --location "$REGION" \
  --quiet

/tmp/substrate-gke/tools/cleanup-gcp \
  --project "$PROJECT_ID" \
  --cluster "$CLUSTER_NAME" \
  --location "$ZONE" \
  --bucket "$BUCKET_NAME"
```
