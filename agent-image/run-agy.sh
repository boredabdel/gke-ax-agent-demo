#!/usr/bin/env bash
set -euo pipefail

WORKSPACE_DIR="${WORKSPACE_DIR:-/workspace}"
AGY_MODEL="${AGY_MODEL:-gemini-2.5-pro}"
cd "$WORKSPACE_DIR"

# If this sandbox was resumed after human approval, verify the persisted patch
# in /workspace and exit without re-running the LLM turn.
if [ -f "${WORKSPACE_DIR}/.approved" ]; then
  echo "[HITL] Human approval detected in restored /workspace snapshot."
  echo "[HITL] Running final verification suite..."
  go test -v ./...
  git status -s || true
  exit 0
fi

# Read the task goal from AX's loopback metadata server (127.0.0.1:8099),
# falling back to AX_TASK_GOAL when executed outside AX.
TASK_GOAL="${AX_TASK_GOAL:-}"
if [ -z "$TASK_GOAL" ] && [ -n "${AX_METADATA_URL:-}" ]; then
  TASK_GOAL="$(curl -fsS "${AX_METADATA_URL}/metadata/v1alpha1/ax/task" \
    | awk '/text:/{sub(/.*text:[[:space:]]*"?/,""); sub(/"$/,""); print; exit}')"
fi
TASK_GOAL="${TASK_GOAL:-Read AGENTS.md and ISSUE-42.md, fix all failing Go tests, verify with go test -v ./..., and write PR_SUMMARY.md.}"

echo "[ax-agycli] Starting headless Antigravity CLI turn"
echo "[ax-agycli] Workspace: ${WORKSPACE_DIR}"
echo "[ax-agycli] Model: ${AGY_MODEL}"

# Pass ephemeral CLI settings without writing credentials to disk.
# Outbound API credentials are injected on the wire by the AX Gateway,
# and ax-runner points SSL_CERT_FILE/CURL_CA_BUNDLE at the egress trust bundle.
agy \
  -p "$TASK_GOAL" \
  --model "$AGY_MODEL" \
  --mode auto \
  --dangerously-skip-permissions \
  --output-format stream-json \
  --settings '{"modelProvider":"gemini"}' \
  | tee "${WORKSPACE_DIR}/.agy-run.jsonl"

echo "[HITL] Patch and /workspace/PR_SUMMARY.md are ready for human review."
echo "[HITL] ax-runner remains active as PID 1 for ax ssh, ax suspend, and ax resume."
