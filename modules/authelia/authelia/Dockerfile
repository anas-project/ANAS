FROM golang:1.27.1-bookworm@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 AS build
WORKDIR /src
ARG AUTHELIA_SOURCE_URL=https://codeload.github.com/authelia/authelia/tar.gz/refs/tags/v4.39.28
ARG AUTHELIA_UI_URL=https://github.com/authelia/authelia/releases/download/v4.39.28/authelia-v4.39.28-public_html.tar.gz
RUN curl -fsSL --retry 3 --retry-all-errors "$AUTHELIA_SOURCE_URL" -o /tmp/source.tar.gz \
    && echo '2bdc11ef2462d1565dd444d1baab3034bfc2dc486e95349a2ba669a890a414a6  /tmp/source.tar.gz' | sha256sum -c - \
    && tar xzf /tmp/source.tar.gz --strip-components=1 \
    && curl -fsSL --retry 3 --retry-all-errors "$AUTHELIA_UI_URL" -o /tmp/ui.tar.gz \
    && echo '2009c5f499f92179c0b4c8a3185a8bc4f3e1666d169818d382242103c09a380f  /tmp/ui.tar.gz' | sha256sum -c - \
    && tar xzf /tmp/ui.tar.gz -C internal/server
COPY public-subject.patch client-claims.patch /tmp/
RUN git apply /tmp/public-subject.patch && git apply /tmp/client-claims.patch
ARG GOPROXY_URL=https://proxy.golang.org,direct
RUN GOPROXY="$GOPROXY_URL" go build -trimpath -tags "netgo osusergo sqlite_omit_load_extension" \
    -ldflags="-s -w -linkmode external -extldflags=-static -X github.com/authelia/authelia/v4/internal/utils.BuildTag=v4.39.28 -X 'github.com/authelia/authelia/v4/internal/utils.BuildState=tagged clean' -X github.com/authelia/authelia/v4/internal/utils.BuildExtra=anas-r1" \
    -o /out/authelia ./cmd/authelia

FROM ghcr.io/authelia/authelia:4.39.28@sha256:bd97cff4fcbf715b5ff1f9ae286afbe6033afce385302520b0368122d43a6f54
COPY --from=build /out/authelia /app/authelia
