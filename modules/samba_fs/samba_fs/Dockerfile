ARG DOCKER_HUB_REGISTRY=docker.io
FROM --platform=$BUILDPLATFORM ${DOCKER_HUB_REGISTRY}/library/golang:1.26-alpine AS file_access_build
WORKDIR /src
COPY --from=shared go.mod go.sum ./
COPY --from=shared internal/actionabi ./internal/actionabi
COPY --from=shared internal/fileaccess ./internal/fileaccess
COPY --from=shared internal/runtimequota ./internal/runtimequota
COPY --from=shared internal/securefs ./internal/securefs
COPY --from=shared modules/samba_fs/fileaccess ./modules/samba_fs/fileaccess
ARG TARGETOS
ARG TARGETARCH
ARG GO_MODULE_PROXY=https://proxy.golang.org,direct
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOPROXY="$GO_MODULE_PROXY" go build -mod=readonly -buildvcs=false -trimpath -ldflags="-s -w" -o /out/anas-samba-file-access ./modules/samba_fs/fileaccess/cmd

FROM ${DOCKER_HUB_REGISTRY}/library/ubuntu:resolute AS samba_runtime
LABEL maintainer="Hailong"

ENV DEBIAN_FRONTEND noninteractive
ARG SAMBA_PACKAGE_VERSION=2:4.23.6+dfsg-1ubuntu2.2

ARG CHINESE_BUILD_SPEEDUP
ARG APT_MIRROR_URL
RUN bootstrap_mirror=""; \
  if [ "$CHINESE_BUILD_SPEEDUP" = "true" ] && [ -n "$APT_MIRROR_URL" ]; then \
    bootstrap_mirror="$APT_MIRROR_URL"; \
    case "$bootstrap_mirror" in https://*) bootstrap_mirror="http://${bootstrap_mirror#https://}";; esac; \
  fi; \
  if [ -n "$bootstrap_mirror" ]; then \
    for source in /etc/apt/sources.list /etc/apt/sources.list.d/*.sources; do \
      if [ -f "$source" ]; then \
        sed -i \
          -e "s|http://archive.ubuntu.com|${bootstrap_mirror%/}|g" \
          -e "s|http://security.ubuntu.com|${bootstrap_mirror%/}|g" \
          -e "s|http://ports.ubuntu.com|${bootstrap_mirror%/}|g" \
          "$source"; \
      fi; \
    done; \
  fi; \
  apt-get update; \
  apt-get install -y --no-install-recommends ca-certificates; \
  rm -rf /var/lib/apt/lists/*; \
  if [ -n "$bootstrap_mirror" ] && [ "$bootstrap_mirror" != "${APT_MIRROR_URL%/}" ]; then \
    sed -i "s|${bootstrap_mirror%/}|${APT_MIRROR_URL%/}|g" /etc/apt/sources.list /etc/apt/sources.list.d/*.sources 2>/dev/null || true; \
  fi

RUN if [ "$CHINESE_BUILD_SPEEDUP" = "true" ] && [ -n "$APT_MIRROR_URL" ] ; then \
  for source in /etc/apt/sources.list /etc/apt/sources.list.d/*.sources; do \
    if [ -f "$source" ]; then \
      sed -i \
        -e "s|http://archive.ubuntu.com|${APT_MIRROR_URL%/}|g" \
        -e "s|http://security.ubuntu.com|${APT_MIRROR_URL%/}|g" \
        -e "s|http://ports.ubuntu.com|${APT_MIRROR_URL%/}|g" \
        "$source"; \
    fi; \
  done; \
  fi
RUN apt-get update \
  && apt-get install -y \
  avahi-daemon \
  samba=${SAMBA_PACKAGE_VERSION} \
  samba-vfs-modules=${SAMBA_PACKAGE_VERSION} \
  smbclient=${SAMBA_PACKAGE_VERSION} \
  winbind=${SAMBA_PACKAGE_VERSION} \
  libpam-winbind=${SAMBA_PACKAGE_VERSION} \
  libnss-winbind=${SAMBA_PACKAGE_VERSION} \
  krb5-kdc \
  krb5-user \
  bind9-host \
  libpam-krb5 \
  ldb-tools \
  gettext \
  iproute2 \
  wsdd2 \
  acl \
  runit \
  tini \
  tzdata \
  util-linux \
  && apt-get clean \
  && rm -rf \
  /tmp/* \
  /var/lib/apt/lists/* \
  /var/tmp/* \
  /var/log/* \
  && sed -i 's/#enable-dbus=.*/enable-dbus=no/g' /etc/avahi/avahi-daemon.conf \
  && rm -vf /etc/avahi/services/*

FROM samba_runtime AS native_build
# Build-only dependencies. No compiler, source tree or new daemon is copied
# into the serving image. The source digest belongs to the pinned Ubuntu
# Samba 4.23.6 source descriptor, not a mutable upstream branch.
RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc make pkgconf python3-dev libgnutls28-dev libpopt-dev libacl1-dev \
    libldap-dev libjansson-dev libarchive-dev liblmdb-dev libparse-yapp-perl \
    bison flex zlib1g-dev libcmocka-dev libkrb5-dev ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
COPY native /native
ARG SAMBA_SOURCE_URL=https://ports.ubuntu.com/pool/main/s/samba/samba_4.23.6+dfsg.orig.tar.xz
RUN mkdir -p /build /out && cd /build \
    && curl --fail --location --retry 3 -o samba.tar.xz \
       "$SAMBA_SOURCE_URL" \
    && echo '5bdfd84a100c16b28e81afa3226cbc4df6c33687ddbb606999a60b7aa4e0703f  samba.tar.xz' | sha256sum -c - \
    && python3 -c "import tarfile; tarfile.open('samba.tar.xz').extractall(filter='data')" \
    && bash /native/build.sh /build/samba-4.23.6 /out/anas_home.so

FROM samba_runtime
# Apply the runtime NSS configuration only after the build dependencies and
# pinned source have been fetched using the base image's resolver.
COPY root/ /
COPY --from=file_access_build --chmod=0755 /out/anas-samba-file-access /usr/local/bin/anas-samba-file-access
COPY --from=native_build --chmod=0644 /out/anas_home.so /tmp/anas_home.so
RUN chmod 0755 \
      /usr/bin/with-contenv \
      /etc/cont-init.d/*.sh \
      /etc/services.d/*/run \
      /usr/local/bin/*.sh \
    && modules_dir="$(smbd -b | sed -n 's/^[[:space:]]*MODULESDIR: //p')" \
    && test -n "$modules_dir" && test -d "$modules_dir/vfs" \
    && install -m 0644 /tmp/anas_home.so "$modules_dir/vfs/anas_home.so" \
    && rm /tmp/anas_home.so

EXPOSE 139 445

ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/anas-entrypoint.sh"]
