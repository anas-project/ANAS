ARG DOCKER_HUB_REGISTRY=docker.io
ARG FLUTTER_IMAGE=ghcr.io/cirruslabs/flutter:3.41.6
FROM --platform=$BUILDPLATFORM alpine/git:2.49.1 AS source
WORKDIR /src
RUN git init && git remote add origin https://github.com/GopeedLab/gopeed.git && git fetch --depth=1 origin refs/tags/v2.0.0-beta.4 && git checkout --detach FETCH_HEAD && test "$(git rev-parse HEAD)" = ebfd113360cc72a0713dc660d26182ba79e0ac3d
COPY engine/patches /patches
RUN git apply --check /patches/0001-unix-web-listener.patch && git apply /patches/0001-unix-web-listener.patch
RUN git apply --check /patches/0003-explicit-completed-seed-stop.patch && git apply /patches/0003-explicit-completed-seed-stop.patch
RUN git apply --check /patches/0007-speed-limits.patch && git apply /patches/0007-speed-limits.patch
RUN git apply --check /patches/0008-persist-seed-stop.patch && git apply /patches/0008-persist-seed-stop.patch
RUN git apply --check /patches/0009-check-download-directory.patch && git apply /patches/0009-check-download-directory.patch
RUN git apply --check /patches/0010-torrent-storage-options.patch && git apply /patches/0010-torrent-storage-options.patch
# Pub mirrors every ref by default. Fetch only the upstream lockfile commit
# for this large dependency, keeping the package paths and lockfile intact.
RUN revision=d579215760e1c1e58a4ff7601a6055b5e6adf8e8 && \
    grep -Fq "resolved-ref: $revision" ui/flutter/pubspec.lock && \
    git init --bare /inappwebview.git && \
    git -C /inappwebview.git fetch --depth=1 https://github.com/GopeedLab/flutter_inappwebview.git "$revision:refs/heads/main" && \
    git -C /inappwebview.git symbolic-ref HEAD refs/heads/main && \
    test "$(git -C /inappwebview.git rev-parse HEAD)" = "$revision"
FROM --platform=$BUILDPLATFORM ${FLUTTER_IMAGE} AS ui
COPY --from=source /src /src
COPY --from=source /inappwebview.git /inappwebview.git
RUN git config --global url.file:///inappwebview.git.insteadOf https://github.com/GopeedLab/flutter_inappwebview.git
WORKDIR /src/ui/flutter
RUN flutter pub get && flutter build web --no-web-resources-cdn && dart ../../.github/workflows/scripts/flutter_local_font.dart
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS engine_build
COPY --from=source /src /src
COPY --from=ui /src/ui/flutter/build/web /src/cmd/web/dist
WORKDIR /src
ARG TARGETOS
ARG TARGETARCH
ARG GO_MODULE_PROXY=https://proxy.golang.org,direct
RUN --mount=type=cache,id=gopeed-engine-modules,target=/go/pkg/mod,sharing=locked CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOPROXY="$GO_MODULE_PROXY" go build -mod=readonly -tags nosqlite,web -trimpath -ldflags="-s -w -X github.com/GopeedLab/gopeed/pkg/base.Version=2.0.0-beta.4" -o /out/gopeed ./cmd/web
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
