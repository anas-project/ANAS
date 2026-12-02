ARG DOCKER_HUB_REGISTRY=docker.io
FROM --platform=$BUILDPLATFORM ${DOCKER_HUB_REGISTRY}/library/golang:1.26-alpine AS build
WORKDIR /src
COPY --from=shared go.mod go.sum ./
COPY --from=shared internal/directorymail ./internal/directorymail
COPY --from=shared internal/iamoidc ./internal/iamoidc
COPY --from=shared internal/configschema ./internal/configschema
COPY --from=shared internal/appcatalog ./internal/appcatalog
COPY --from=shared internal/apptheme ./internal/apptheme
COPY --from=shared internal/localization ./internal/localization
COPY store ./modules/mail/store
COPY access ./modules/mail/access
COPY identity ./modules/mail/identity
COPY dms ./modules/mail/dms
COPY smtpconfig ./modules/mail/smtpconfig
COPY --from=shared internal/actionabi ./internal/actionabi
COPY --from=shared internal/application ./internal/application
COPY --from=shared internal/buildinfo ./internal/buildinfo
COPY --from=shared internal/computeclient ./internal/computeclient
COPY --from=shared internal/computeimage ./internal/computeimage
COPY --from=shared internal/computeingress ./internal/computeingress
COPY --from=shared internal/computenet ./internal/computenet
COPY --from=shared internal/deployment ./internal/deployment
COPY --from=shared internal/dotenv ./internal/dotenv
COPY --from=shared internal/fileaccess ./internal/fileaccess
COPY --from=shared internal/privatefiles ./internal/privatefiles
COPY --from=shared internal/processgroup ./internal/processgroup
COPY --from=shared internal/runtimequota ./internal/runtimequota
COPY --from=shared internal/securefs ./internal/securefs
COPY sourceproof ./modules/mail/sourceproof
ARG TARGETOS
ARG TARGETARCH
ARG GO_MODULE_PROXY=https://proxy.golang.org,direct
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOPROXY="$GO_MODULE_PROXY" go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/anas-mail-dms ./modules/mail/dms/cmd
FROM ghcr.io/docker-mailserver/docker-mailserver:16.0.1
COPY --from=build --chmod=0755 /out/anas-mail-dms /usr/local/bin/anas-mail-dms
COPY dms/supervisor.conf /etc/supervisor/conf.d/anas-mail.conf
COPY --chmod=0755 dms/entrypoint.sh /usr/local/bin/anas-mail-dms-entrypoint
ENTRYPOINT ["/usr/bin/dumb-init", "--", "/usr/local/bin/anas-mail-dms-entrypoint"]
CMD ["supervisord", "-c", "/etc/supervisor/supervisord.conf"]
