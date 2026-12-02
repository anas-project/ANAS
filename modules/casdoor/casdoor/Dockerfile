ARG DOCKER_HUB_REGISTRY=docker.io
FROM --platform=$BUILDPLATFORM ${DOCKER_HUB_REGISTRY}/library/golang:1.25.8-alpine AS casdoor-server
ARG CHINESE_BUILD_SPEEDUP=false
ARG BUILD_GITHUB_DOWNLOAD_PROXY_PREFIX
ARG CASDOOR_SOURCE_URL=https://github.com/casdoor/casdoor/archive/1ee6deb8d8f1c64ffb54847fc0e4780b91c34c6e.tar.gz
ARG CASDOOR_SOURCE_SHA256=365d61c7e8cae30a6b1a135204c74145c9ce6c692068d3fc044404703c0f9460
WORKDIR /src/casdoor
RUN apk add --no-cache ca-certificates curl patch tar && \
    source_url="$CASDOOR_SOURCE_URL" && \
    if [ "$CHINESE_BUILD_SPEEDUP" = "true" ] && [ -n "$BUILD_GITHUB_DOWNLOAD_PROXY_PREFIX" ]; then \
      source_url="${BUILD_GITHUB_DOWNLOAD_PROXY_PREFIX%/}/${source_url#https://}"; \
    fi && \
    curl -fL --retry 3 "$source_url" -o /tmp/casdoor.tar.gz && \
    echo "$CASDOOR_SOURCE_SHA256  /tmp/casdoor.tar.gz" | sha256sum -c - && \
    tar -xzf /tmp/casdoor.tar.gz --strip-components=1 && \
    rm /tmp/casdoor.tar.gz
COPY patches/0001-saml-directory-attributes.patch /tmp/0001-saml-directory-attributes.patch
COPY patches/0002-oidc-session-logout.patch /tmp/0002-oidc-session-logout.patch
COPY patches/0003-oidc-logout-delivery-logging.patch /tmp/0003-oidc-logout-delivery-logging.patch
COPY patches/0004-postgres-token-user-filter.patch /tmp/0004-postgres-token-user-filter.patch
COPY patches/0005-directory-subject.patch /tmp/0005-directory-subject.patch
COPY patches/0006-directory-revocation.patch /tmp/0006-directory-revocation.patch
COPY patches/0007-trusted-role-policy-revocation.patch /tmp/0007-trusted-role-policy-revocation.patch
COPY patches/0008-oidc-authentication-time.patch /tmp/0008-oidc-authentication-time.patch
COPY patches/0009-ldap-user-sync-serialization.patch /tmp/0009-ldap-user-sync-serialization.patch
COPY patches/0010-oidc-silent-authorization.patch /tmp/0010-oidc-silent-authorization.patch
COPY patches/0011-ldap-password-state.patch /tmp/0011-ldap-password-state.patch
COPY patches/0012-directory-revocation-retries.patch /tmp/0012-directory-revocation-retries.patch
COPY patches/0013-portal-entry.patch /tmp/0013-portal-entry.patch
COPY patches/0014-portal-navigation-and-cards.patch /tmp/0014-portal-navigation-and-cards.patch
ARG GOMAXPROCS=2
ARG GOMEMLIMIT=768MiB
ARG GOFLAGS=-p=1
ARG GOPROXY_URL
RUN patch -p1 < /tmp/0001-saml-directory-attributes.patch && \
    patch -p1 < /tmp/0002-oidc-session-logout.patch && \
    patch -p1 < /tmp/0003-oidc-logout-delivery-logging.patch && \
    patch -p1 < /tmp/0004-postgres-token-user-filter.patch && \
    patch -p1 < /tmp/0005-directory-subject.patch && \
    patch -p1 < /tmp/0006-directory-revocation.patch && \
    patch -p1 < /tmp/0007-trusted-role-policy-revocation.patch && \
    patch -p1 < /tmp/0008-oidc-authentication-time.patch && \
    patch -p1 < /tmp/0009-ldap-user-sync-serialization.patch && \
    patch -p1 < /tmp/0010-oidc-silent-authorization.patch && \
    patch -p1 < /tmp/0011-ldap-password-state.patch && \
    patch -p1 < /tmp/0012-directory-revocation-retries.patch && \
    patch -p1 < /tmp/0013-portal-entry.patch && \
    patch -p1 < /tmp/0014-portal-navigation-and-cards.patch && \
    if [ -n "$GOPROXY_URL" ]; then go env -w GOPROXY="$GOPROXY_URL"; fi && \
    go mod download
# Run every pinned regression before introducing target-specific ARGs. Both
# target architectures share these native tests; the target binary is separate.
RUN --mount=type=cache,id=anas-casdoor-go-build,target=/root/.cache/go-build,sharing=locked \
    CGO_ENABLED=0 go test -json -trimpath ./object ./routers ./controllers \
      -run 'TestAnasAuthenticationTime|TestAnasLdapUserSync|TestAnasLdapPasswordState|TestAnasRevocationDeletedUserAndLegacySubject|TestAnasSilentAuthorization|TestAnasPortalEntry|TestAnasPortalNavigationHTML|^TestAnasApplicationCards$|^TestAnasDirectoryPasswordResponse$' -count=1
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,id=anas-casdoor-go-build,target=/root/.cache/go-build,sharing=locked \
    CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -ldflags='-s -w' -o /out/server .

FROM --platform=$BUILDPLATFORM ${DOCKER_HUB_REGISTRY}/library/golang:1.25.8-alpine AS helper
ARG GOMAXPROCS=2
ARG GOMEMLIMIT=768MiB
ARG GOFLAGS=-p=1
ARG GOPROXY_URL
WORKDIR /src
COPY helper/go.mod helper/go.sum ./
RUN if [ -n "$GOPROXY_URL" ]; then go env -w GOPROXY="$GOPROXY_URL"; fi && \
    go mod download
COPY helper/*.go ./
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,id=anas-casdoor-go-build,target=/root/.cache/go-build,sharing=locked \
    CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -ldflags='-s -w' -o /out/casdoor-helper .

FROM ${DOCKER_HUB_REGISTRY}/casbin/casdoor:3.143.0
USER root
COPY --chmod=0755 --from=casdoor-server /out/server /server
COPY --chmod=0755 --from=helper /out/casdoor-helper /opt/anas/bin/casdoor-helper
COPY --chmod=0755 entrypoint.sh /opt/anas/bin/casdoor-entrypoint
ENTRYPOINT ["/opt/anas/bin/casdoor-entrypoint"]
CMD ["/server"]
