#!/usr/bin/env sh
# Builds the sandbox image and runs the sandbox integration and security
# tests in a Linux container that talks to the host's Docker daemon.
#   judge/scripts/test-sandbox.sh [go test args...]   e.g. -run Security -v
set -eu
cd "$(dirname "$0")/.."
IMAGE="${JUDGE_SANDBOX_IMAGE:-skillradar/judge-sandbox:1}"
docker build -q -f sandbox/Dockerfile -t "$IMAGE" . >/dev/null
# MSYS_NO_PATHCONV keeps Git Bash on Windows from rewriting the paths.
MSYS_NO_PATHCONV=1 docker run --rm \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "$(pwd)":/src -w /src \
  -v skillradar-judge-gomod:/go/pkg/mod \
  -e JUDGE_IT=1 -e JUDGE_SANDBOX_IMAGE="$IMAGE" \
  golang:1.27 go test -count=1 -timeout 15m ./internal/sandbox/ "$@"
