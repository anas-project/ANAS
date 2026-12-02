ARG DOCKER_HUB_REGISTRY=docker.io
ARG GHCR_REGISTRY=ghcr.io
FROM --platform=$BUILDPLATFORM ${DOCKER_HUB_REGISTRY}/library/golang:1.26-alpine AS build
WORKDIR /src
ARG VERSITYGW_SOURCE_URL=https://codeload.github.com/versity/versitygw/tar.gz/refs/tags/v1.7.0
ADD --checksum=sha256:7e63315ced171ced2dc32482e8c2916121bdf77a63c0ef3e3124d6b5e1b2201a ${VERSITYGW_SOURCE_URL} /tmp/source.tar.gz
RUN tar -xzf /tmp/source.tar.gz --strip-components=1 && rm /tmp/source.tar.gz
COPY patches/0001-admin-secret-environment.patch /tmp/admin-secret-environment.patch
RUN apk add --no-cache patch && patch --fuzz=0 -p1 < /tmp/admin-secret-environment.patch
ARG GO_MODULE_PROXY=https://proxy.golang.org,direct
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOPROXY="$GO_MODULE_PROXY" go test ./cmd/versitygw -run '^TestAnasAdminSecretEnvironment$' -count=1 && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOPROXY="$GO_MODULE_PROXY" \
      go build -trimpath -ldflags='-s -w -X main.Version=1.7.0' -o /out/versitygw ./cmd/versitygw

FROM ${GHCR_REGISTRY}/versity/versitygw:v1.7.0

RUN apk add --no-cache su-exec
COPY --from=build /out/versitygw /usr/local/bin/versitygw

COPY anas-entrypoint.sh /usr/local/bin/anas-entrypoint.sh
RUN chmod 0755 /usr/local/bin/anas-entrypoint.sh

ENTRYPOINT ["/usr/local/bin/anas-entrypoint.sh"]
