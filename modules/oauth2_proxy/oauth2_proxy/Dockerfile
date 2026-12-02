ARG GO_BUILDER_REGISTRY=docker.io
ARG ANAS_IMAGE_REGISTRY=ghcr.io/anas-project

FROM --platform=$BUILDPLATFORM ${GO_BUILDER_REGISTRY}/library/golang:1.26-alpine AS builder
ARG TARGETOS
ARG TARGETARCH
ARG GO_MODULE_PROXY=https://proxy.golang.org,direct
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOPROXY="$GO_MODULE_PROXY" \
    go build -trimpath -ldflags='-s -w' -o /out/anas-oauth2-proxy-bootstrap .

FROM ${ANAS_IMAGE_REGISTRY}/anas-mirror-oauth2-proxy:7.15.3
COPY --from=builder /out/anas-oauth2-proxy-bootstrap /bin/anas-oauth2-proxy-bootstrap
# Prepare the bind-mounted private directory, then permanently drop to the
# upstream distroless UID before discovery, listeners or the child process.
USER root
ENTRYPOINT ["/bin/anas-oauth2-proxy-bootstrap"]
