ARG LLNG_DOCKER_HUB_REGISTRY=docker.io
FROM ${LLNG_DOCKER_HUB_REGISTRY}/library/debian:trixie-slim@sha256:f6b08b09a05725f9431502d3b5714f5c4576e82c1a84fa1debe0c24a7e0c3ec4

ENV SSODOMAIN=example.com LOGLEVEL=info DEBIAN_FRONTEND=noninteractive

# The official runtime image only publishes amd64. Reuse its pinned entrypoint
# and defaults, with the same official architecture-independent 2.23.4 packages.
# Native libraries come from Debian for the selected target architecture.
COPY upstream/lemonldap.dpkg.cfg /etc/dpkg/dpkg.cfg.d/lemonldap
COPY --chmod=0755 upstream/docker-entrypoint.sh /docker-entrypoint.sh
COPY upstream/LICENSE /usr/share/doc/anas-llng-upstream/LICENSE
ARG LLNG_PACKAGE_BASE_URL=https://lemonldap-ng.org/deb

LABEL maintainer="Hailong"

ARG CHINESE_BUILD_SPEEDUP=false
ARG APT_MIRROR_URL

ADD --checksum=sha256:670ec91c37ea17a414230e3094907c6c081cf61e500abff8f0919d2a178d943b ${LLNG_PACKAGE_BASE_URL}/pool/main/l/lemonldap-ng/lemonldap-ng_2.23.4-1_all.deb /tmp/llng-packages/lemonldap-ng_2.23.4-1_all.deb
ADD --checksum=sha256:4c7b31609e3c11fea3e50c78ba7106b208ce7dae13b745f680bf88a6586ed010 ${LLNG_PACKAGE_BASE_URL}/pool/main/l/lemonldap-ng/lemonldap-ng-doc_2.23.4-1_all.deb /tmp/llng-packages/lemonldap-ng-doc_2.23.4-1_all.deb
ADD --checksum=sha256:85101b81d0af0ecf754a395711a4bc4f059a8a93342af0f29449eb21ed8306dc ${LLNG_PACKAGE_BASE_URL}/pool/main/l/lemonldap-ng/lemonldap-ng-fastcgi-server_2.23.4-1_all.deb /tmp/llng-packages/lemonldap-ng-fastcgi-server_2.23.4-1_all.deb
ADD --checksum=sha256:03ac8a3aa0e37da79eb6c351861d008f38edaa1fcbdfcd7a7bd5239bf0f97e8b ${LLNG_PACKAGE_BASE_URL}/pool/main/l/lemonldap-ng/lemonldap-ng-handler_2.23.4-1_all.deb /tmp/llng-packages/lemonldap-ng-handler_2.23.4-1_all.deb
ADD --checksum=sha256:4ef84b63e8e0775d4fb7da26e9475938e146378137a9378e0f6b4f2b7e968fa9 ${LLNG_PACKAGE_BASE_URL}/pool/main/l/lemonldap-ng/liblemonldap-ng-common-perl_2.23.4-1_all.deb /tmp/llng-packages/liblemonldap-ng-common-perl_2.23.4-1_all.deb
ADD --checksum=sha256:1a238cc0a97374e5eba076f2826e05ef88190737af48e6dfc70bb881963a8bbc ${LLNG_PACKAGE_BASE_URL}/pool/main/l/lemonldap-ng/liblemonldap-ng-handler-perl_2.23.4-1_all.deb /tmp/llng-packages/liblemonldap-ng-handler-perl_2.23.4-1_all.deb
ADD --checksum=sha256:34345940ab405ec8aa8df4cb0753975c9996c826a53e4bbd20d73e08482c2134 ${LLNG_PACKAGE_BASE_URL}/pool/main/l/lemonldap-ng/liblemonldap-ng-manager-perl_2.23.4-1_all.deb /tmp/llng-packages/liblemonldap-ng-manager-perl_2.23.4-1_all.deb
ADD --checksum=sha256:58c6630d594f8e08ee02d304b61911e9feafee0315409131f393fad46e6d9434 ${LLNG_PACKAGE_BASE_URL}/pool/main/l/lemonldap-ng/liblemonldap-ng-portal-perl_2.23.4-1_all.deb /tmp/llng-packages/liblemonldap-ng-portal-perl_2.23.4-1_all.deb

# Debian slim initially has no TLS CA bundle. Bootstrap Debian's signed
# ca-certificates package over HTTP, then restore a requested HTTPS mirror.
RUN set -eu; \
  bootstrap_mirror=""; \
  if [ "$CHINESE_BUILD_SPEEDUP" = "true" ] && [ -n "$APT_MIRROR_URL" ]; then \
    case "$APT_MIRROR_URL" in \
      https://*) bootstrap_mirror="http://${APT_MIRROR_URL#https://}" ;; \
      *) bootstrap_mirror="$APT_MIRROR_URL" ;; \
    esac; \
    for source in /etc/apt/sources.list /etc/apt/sources.list.d/debian.sources; do \
      if [ -f "$source" ]; then \
        sed -i -e "s|http://deb.debian.org|${bootstrap_mirror%/}|g" \
          -e "s|http://security.debian.org|${bootstrap_mirror%/}|g" "$source"; \
      fi; \
    done; \
  fi; \
  apt-get -o APT::Update::Error-Mode=any update; \
  apt-get install -y --no-install-recommends ca-certificates; \
  if [ -n "$bootstrap_mirror" ] && [ "$bootstrap_mirror" != "$APT_MIRROR_URL" ]; then \
    sed -i "s|${bootstrap_mirror%/}|${APT_MIRROR_URL%/}|g" /etc/apt/sources.list.d/debian.sources; \
  fi

# Minimal upstream source patches; see each patch header.
COPY patches/ /tmp/llng-patches/

RUN apt-get -o APT::Update::Error-Mode=any update \
  && apt-get install -y \
    /tmp/llng-packages/*.deb \
    patch \
    nginx cron anacron dumb-init curl ca-certificates \
    liblasso-perl libio-string-perl libconvert-base32-perl libdigest-hmac-perl libyaml-perl vim \
    default-mysql-client \
    gettext-base \
    iputils-ping \
    jq \
    libauthen-webauthn-perl \
    libdbd-pg-perl \
    netcat-openbsd \
    postgresql-client \
  && test "$(dpkg-query -W -f='${Version}' liblemonldap-ng-portal-perl)" = 2.23.4-1 \
  && for p in /tmp/llng-patches/*.patch; do patch -p1 --forward --no-backup-if-mismatch -d /usr/share/perl5 < "$p" || exit 1; done \
  && apt-get purge -y patch \
  && printf '\ndaemon off;\n' >> /etc/nginx/nginx.conf \
  && cp -a /etc/lemonldap-ng /etc/lemonldap-ng-orig \
  && cp -a /var/lib/lemonldap-ng/conf /var/lib/lemonldap-ng/conf-orig \
  && cp -a /var/lib/lemonldap-ng/sessions /var/lib/lemonldap-ng/sessions-orig \
  && cp -a /var/lib/lemonldap-ng/psessions /var/lib/lemonldap-ng/psessions-orig \
  && rm /etc/lemonldap-ng-orig/*-apache2.conf /etc/nginx/sites-enabled/default \
  && mkdir /etc/nginx/sites-enabled-orig \
  && mv /etc/lemonldap-ng-orig/*-nginx.conf /etc/nginx/sites-enabled-orig/ \
  && cp /etc/nginx/sites-enabled-orig/* /etc/nginx/sites-enabled/ \
  && ln -sf /dev/stdout /var/log/nginx/access.log \
  && ln -sf /dev/stderr /var/log/nginx/error.log \
  && rm -rf /var/lib/apt/lists/* /tmp/llng-packages /tmp/llng-patches

COPY --chmod=0755 enable-chinese-language.sh /usr/local/bin/anas-llng-enable-chinese-language
COPY --chmod=0755 configure-password-guidance.sh /usr/local/bin/anas-llng-configure-password-guidance

RUN /usr/local/bin/anas-llng-enable-chinese-language

# Compose mounts tmpfs over the upstream mutable runtime directories. Keep
# their packaged defaults outside those paths; the ANAS entrypoint restores
# them into the empty tmpfs mounts on every start.
RUN mkdir -p \
      /opt/anas/runtime-seed/etc-lemonldap-ng \
      /opt/anas/runtime-seed/etc-nginx-sites-enabled \
  && cp -a /etc/lemonldap-ng/. \
      /opt/anas/runtime-seed/etc-lemonldap-ng/ \
  && cp -a /etc/nginx/sites-enabled/. \
      /opt/anas/runtime-seed/etc-nginx-sites-enabled/

COPY --chmod=0755 anas-entrypoint.sh /usr/local/bin/anas-entrypoint.sh
COPY --chmod=0755 restore-runtime.sh /usr/local/bin/anas-llng-restore-runtime
COPY --chmod=0755 configure-stdin.pl /usr/local/bin/anas-llng-configure-stdin
COPY --chmod=0755 root/root/llng-config.sh /usr/local/bin/anas-configure-clients.sh
COPY --chmod=0644 root/root/lmConf.json /opt/anas/lmConf.json
COPY --chmod=0644 authentication.jq /opt/anas/authentication.jq
COPY theme/ /usr/share/lemonldap-ng/portal/htdocs/static/anas/
COPY --chmod=0644 AnasOIDC.pm /usr/share/perl5/Lemonldap/NG/Portal/Plugins/AnasOIDC.pm
COPY --chmod=0644 AnasDirectory.pm /usr/share/perl5/Lemonldap/NG/Portal/Plugins/AnasDirectory.pm
COPY --chmod=0644 DirectoryJournal.pm DirectoryWatch.pm DirectoryRevoke.pm /opt/anas/
COPY --chmod=0644 PolicyRecipients.pm /usr/share/perl5/Anas/LLNG/PolicyRecipients.pm
COPY --chmod=0755 directory-watch.pl /opt/anas/directory-watch.pl
COPY --chmod=0644 root/root/mysql_init.sql /opt/anas/mysql_init.sql
COPY --chmod=0644 root/root/postgre_init.sql /opt/anas/postgre_init.sql

# Private source bundles may use umask 077. Public runtime code/assets must
# still be readable by the upstream www-data workers and directory watcher.
RUN chmod 0755 /usr/share/perl5/Anas /usr/share/perl5/Anas/LLNG \
  && find /usr/share/lemonldap-ng/portal/htdocs/static/anas -type d -exec chmod 0755 {} + \
  && find /usr/share/lemonldap-ng/portal/htdocs/static/anas -type f -exec chmod 0644 {} +

ENTRYPOINT ["dumb-init", "--", "/usr/local/bin/anas-entrypoint.sh"]
