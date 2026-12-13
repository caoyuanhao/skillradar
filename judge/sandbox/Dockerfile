# Sandbox image: language toolchains plus sandbox-runner as the entrypoint.
# Build context is judge/:  docker build -f sandbox/Dockerfile -t skillradar/judge-sandbox:1 .
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/sandbox-runner ./cmd/sandbox-runner

FROM debian:trixie-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends python3 g++ openjdk-25-jdk-headless \
 && rm -rf /var/lib/apt/lists/* \
 # Class data sharing archive so each JVM start maps it instead of rebuilding.
 && java -Xshare:dump >/dev/null 2>&1 || true
COPY --from=build /out/sandbox-runner /usr/local/bin/sandbox-runner
# The judge starts containers with --user 65534 and a tmpfs at /box; these
# defaults only matter if someone runs the image by hand.
USER 65534:65534
WORKDIR /box
ENTRYPOINT ["/usr/local/bin/sandbox-runner"]
