# GamePanel panel and daemon images.
#   docker build --target panel  -t gamepanel-panel  .
#   docker build --target daemon -t gamepanel-daemon .
# The web UI is committed (internal/web/dist), so the build needs only Go.
# Base images are pinned by digest; Dependabot updates the tag and digest together.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
ARG TARGETOS TARGETARCH VERSION=dev COMMIT="" DATE=""
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/ZsombiiHUN/gamepanel/internal/version.Version=${VERSION} -X github.com/ZsombiiHUN/gamepanel/internal/version.Commit=${COMMIT} -X github.com/ZsombiiHUN/gamepanel/internal/version.Date=${DATE}" \
      -o /out/ ./cmd/panel ./cmd/daemon ./cmd/demo
# An empty /data owned by distroless's nonroot user (65532), so a new volume
# starts out writable by the panel.
RUN mkdir -p /out/data && chown 65532:65532 /out/data && chmod 0700 /out/data

# The panel: one static binary and a SQLite file. Runs as a non-root user and
# keeps its database and key file in /data.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS panel
COPY --from=build /out/panel /usr/local/bin/panel
COPY --from=build --chown=65532:65532 /out/data /data
ENV GAMEPANEL_DB=/data/panel.db GAMEPANEL_ADDR=0.0.0.0:8080
VOLUME /data
EXPOSE 8080
USER nonroot:nonroot
# Ready once it serves requests and its database answers (no curl here: the
# panel asks itself).
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 CMD ["/usr/local/bin/panel", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/panel"]

# The public demo (docs/reference/demo.md): simulated servers, nothing kept.
# Not published; deploy/demo/compose.yml builds it.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS demo
COPY --from=build /out/demo /usr/local/bin/demo
COPY --from=build /out/panel /usr/local/bin/panel
ENV GAMEPANEL_ADDR=0.0.0.0:8080
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --start-interval=2s --retries=3 CMD ["/usr/local/bin/panel", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/demo"]

# The daemon drives the host's Docker through its socket, so server folders
# are host paths: mount the data directory at the same path inside and out
# (see compose.yml). iproute2 and util-linux (nsenter) are for network limits;
# iptables (both variants: it uses the one Docker uses) for isolating servers.
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS daemon
RUN apk add --no-cache ca-certificates iproute2 iproute2-tc util-linux-misc tzdata iptables iptables-legacy
COPY --from=build /out/daemon /usr/local/bin/daemon
ENV GAMEPANEL_DATA_DIR=/var/lib/gamepanel-daemon
EXPOSE 2022
ENTRYPOINT ["/usr/local/bin/daemon"]
