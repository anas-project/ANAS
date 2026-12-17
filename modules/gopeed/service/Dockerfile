ARG DOCKER_HUB_REGISTRY=docker.io
ARG FLUTTER_IMAGE=ghcr.io/cirruslabs/flutter:3.41.2
FROM --platform=$BUILDPLATFORM alpine/git:2.49.1 AS source
WORKDIR /src
RUN git init && git remote add origin https://github.com/GopeedLab/gopeed.git && git fetch --depth=1 origin a5cd53f94c18ac65add684b1113fa5f0b47cc4da && git checkout --detach FETCH_HEAD && test "$(git rev-parse HEAD)" = a5cd53f94c18ac65add684b1113fa5f0b47cc4da
COPY engine/patches /patches
RUN git apply --check /patches/0001-unix-web-listener.patch && git apply /patches/0001-unix-web-listener.patch
RUN git apply --check /patches/0003-explicit-completed-seed-stop.patch && git apply /patches/0003-explicit-completed-seed-stop.patch
RUN git apply --check /patches/0004-persist-configuration-before-publication.patch && git apply /patches/0004-persist-configuration-before-publication.patch
RUN git apply --check /patches/0005-verified-bt-completion.patch && git apply /patches/0005-verified-bt-completion.patch
FROM --platform=$BUILDPLATFORM ${FLUTTER_IMAGE} AS ui
COPY --from=source /src /src
WORKDIR /src/ui/flutter
RUN flutter pub get && flutter build web --no-web-resources-cdn && dart ../../.github/workflows/scripts/flutter_local_font.dart
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS engine_build
RUN apk add --no-cache patch
COPY --from=source /src /src
COPY --from=ui /src/ui/flutter/build/web /src/cmd/web/dist
COPY engine/patches /patches
WORKDIR /src
ARG TARGETOS
ARG TARGETARCH
ARG GO_MODULE_PROXY=https://proxy.golang.org,direct
RUN GOPROXY="$GO_MODULE_PROXY" sh /patches/prepare-bt-storage.sh
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOPROXY="$GO_MODULE_PROXY" go build -tags nosqlite,web -trimpath -ldflags="-s -w -X github.com/GopeedLab/gopeed/pkg/base.Version=1.9.3" -o /out/gopeed ./cmd/web
FROM --platform=$BUILDPLATFORM ${DOCKER_HUB_REGISTRY}/library/golang:1.26-alpine AS controller_build
WORKDIR /src
COPY --from=shared go.mod go.sum ./
COPY --from=shared internal/actionabi ./internal/actionabi
COPY --from=shared internal/iamoidc ./internal/iamoidc
COPY --from=shared internal/securefs ./internal/securefs
COPY --from=shared internal/runtimeguard ./internal/runtimeguard
COPY --from=shared internal/userinstance ./internal/userinstance
COPY --from=shared internal/fileaccess ./internal/fileaccess
COPY --from=shared cmd/anas-file-access-prepare ./cmd/anas-file-access-prepare
COPY --from=shared cmd/anas-file-access-guard ./cmd/anas-file-access-guard
COPY --from=shared internal/deployment ./internal/deployment
COPY --from=shared internal/privatefiles ./internal/privatefiles
COPY --from=shared internal/runtimequota ./internal/runtimequota
COPY --from=shared internal/appcatalog ./internal/appcatalog
COPY --from=shared internal/apptheme ./internal/apptheme
COPY --from=shared internal/computeimage ./internal/computeimage
COPY --from=shared internal/computeingress ./internal/computeingress
COPY --from=shared internal/computeclient ./internal/computeclient
COPY --from=shared internal/computenet ./internal/computenet
COPY --from=shared internal/configschema ./internal/configschema
COPY --from=shared internal/localization ./internal/localization
COPY . ./modules/gopeed
ARG TARGETOS
ARG TARGETARCH
ARG GO_MODULE_PROXY=https://proxy.golang.org,direct
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOPROXY="$GO_MODULE_PROXY" go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/anas-gopeed ./modules/gopeed/service
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/engine-guard ./modules/gopeed/engine/guard
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/file-access-prepare ./cmd/anas-file-access-prepare
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/file-access-guard ./cmd/anas-file-access-guard
FROM scratch
COPY --from=controller_build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=controller_build /out/anas-gopeed /anas-gopeed
COPY --from=controller_build /out/engine-guard /engine-guard
COPY --from=controller_build /out/file-access-prepare /file-access-prepare
COPY --from=controller_build /out/file-access-guard /file-access-guard
COPY --from=engine_build /out/gopeed /gopeed
COPY --from=source /src/LICENSE /licenses/gopeed/LICENSE
COPY engine/patches /licenses/gopeed/patches
USER 65532:65532
ENV HOME=/state TMPDIR=/tmp
EXPOSE 8080
ENTRYPOINT ["/anas-gopeed"]
CMD ["/run/anas/gopeed/controller/config.json"]
