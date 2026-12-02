ARG DOCKER_HUB_REGISTRY=docker.io
FROM --platform=$BUILDPLATFORM ${DOCKER_HUB_REGISTRY}/library/golang:1.26-alpine AS build
WORKDIR /src
COPY --from=shared go.mod go.sum ./
COPY --from=shared modules/mail/access ./modules/mail/access
COPY --from=shared internal/appcatalog ./internal/appcatalog
COPY --from=shared internal/apptheme ./internal/apptheme
COPY ledger ./modules/bookkeeping/ledger
COPY service ./modules/bookkeeping/service
ARG TARGETOS
ARG TARGETARCH
ARG GO_MODULE_PROXY=https://proxy.golang.org,direct
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOPROXY="$GO_MODULE_PROXY" go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/anas-bookkeeping ./modules/bookkeeping/service
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build --chmod=0755 /out/anas-bookkeeping /anas-bookkeeping
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/anas-bookkeeping"]
CMD ["/run/anas/bookkeeping/config.json"]
