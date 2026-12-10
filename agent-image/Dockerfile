# Level 1 AX Runner customization: extend the ax-runner image built from
# github.com/google/ax so /usr/local/bin/ax-runner stays PID 1.
#
# Build with Cloud Build or Docker (linux/amd64):
#   docker build --platform linux/amd64 \
#     --build-arg AX_RUNNER_IMAGE="<REGION>-docker.pkg.dev/<PROJECT_ID>/ax-demo/ax-runner@sha256:<DIGEST>" \
#     -t "<REGION>-docker.pkg.dev/<PROJECT_ID>/ax-demo/agycli-bugfixer:v1" .
ARG AX_RUNNER_IMAGE
FROM ${AX_RUNNER_IMAGE}

# Install Go 1.23 and jq for running unit tests and inspecting metadata
ARG GO_VERSION=1.23.6
RUN apt-get update && apt-get install -y --no-install-recommends \
    jq \
    && rm -rf /var/lib/apt/lists/* \
    && curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" \
      | tar -C /usr/local -xzf -

ENV PATH="/usr/local/go/bin:/root/.local/bin:${PATH}"

# Install the Antigravity CLI (agy) binary without baking in any credentials
RUN curl -fsSL https://antigravity.google/cli/install.sh | bash \
    && ln -sf /root/.local/bin/agy /usr/local/bin/agy \
    && git config --system --add safe.directory /workspace

COPY run-agy.sh /usr/local/bin/run-agy.sh
RUN chmod 0755 /usr/local/bin/run-agy.sh

# Keep /usr/local/bin/ax-runner as PID 1 (required by the AX runner contract)
ENTRYPOINT ["/usr/local/bin/ax-runner"]
