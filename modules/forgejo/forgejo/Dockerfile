ARG FORGEJO_VERSION=17.0.1
# Official source release (vendored Go modules, prebuilt frontend and bindata),
# pinned by the SHA-256 Forgejo publishes next to it.
ARG FORGEJO_SOURCE_SHA256=d6b32ac77e71af0737f30613d985a0dc335b694b8b989d609a0cc88972f2fd4d
# Optional mirror of the exact same tarball; the checksum still applies.
ARG FORGEJO_SOURCE_URL=
ARG FORGEJO_REGISTRY=codeberg.org
ARG GO_BUILDER_REGISTRY=docker.io

FROM --platform=$BUILDPLATFORM ${GO_BUILDER_REGISTRY}/library/golang:1.26.10-alpine AS helper
WORKDIR /src
COPY entrypoint.go actions_account.go ./
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /anas-forgejo-entrypoint ./entrypoint.go ./actions_account.go

# Upstream Forgejo has no OIDC Back-Channel Logout receiver. Rebuild the same
# release with the ANAS receiver (oidclogout/ plus one source patch); the
# runtime image, paths and user stay upstream's.
FROM --platform=$BUILDPLATFORM ${GO_BUILDER_REGISTRY}/library/golang:1.26.10-alpine AS forgejo
ARG FORGEJO_VERSION
ARG FORGEJO_SOURCE_SHA256
ARG FORGEJO_SOURCE_URL
RUN apk add --no-cache patch
WORKDIR /src
RUN url="${FORGEJO_SOURCE_URL:-https://codeberg.org/forgejo/forgejo/releases/download/v${FORGEJO_VERSION}/forgejo-src-${FORGEJO_VERSION}.tar.gz}" && \
    wget -q -O /tmp/forgejo-src.tar.gz "$url" && \
    echo "${FORGEJO_SOURCE_SHA256}  /tmp/forgejo-src.tar.gz" | sha256sum -c - && \
    tar -xzf /tmp/forgejo-src.tar.gz --strip-components=1 && \
    rm /tmp/forgejo-src.tar.gz
COPY oidclogout/ modules/oidclogout/
COPY patches/0001-oidc-backchannel-logout.patch /tmp/0001-oidc-backchannel-logout.patch
RUN patch -p1 < /tmp/0001-oidc-backchannel-logout.patch
ARG TARGETOS
ARG TARGETARCH
# PostgreSQL only, so no CGO/SQLite. Version strings match the official build.
RUN CGO_ENABLED=0 go test -mod=vendor -count=1 ./modules/oidclogout/ && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=vendor -trimpath \
      -tags 'bindata timetzdata netgo osusergo' \
      -ldflags "-s -w -X 'main.Version=${FORGEJO_VERSION}+gitea-1.22.0' -X 'main.ForgejoVersion=${FORGEJO_VERSION}+gitea-1.22.0' -X 'main.ReleaseVersion=${FORGEJO_VERSION}' -X 'main.Tags=bindata timetzdata'" \
      -o /forgejo .

FROM ${FORGEJO_REGISTRY}/forgejo/forgejo:${FORGEJO_VERSION}-rootless
COPY --from=helper /anas-forgejo-entrypoint /usr/local/bin/anas-forgejo-entrypoint
COPY --from=forgejo --chown=root:root /forgejo /app/gitea/gitea

# A new bind mount is root-owned. The wrapper prepares the persistent root and
# permanently drops to Forgejo's upstream uid/gid before invoking its entrypoint.
USER root
ENTRYPOINT ["/usr/local/bin/anas-forgejo-entrypoint"]
CMD ["/usr/local/bin/forgejo", "web"]
