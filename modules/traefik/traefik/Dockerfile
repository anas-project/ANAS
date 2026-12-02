ARG DOCKER_HUB_REGISTRY=docker.io
FROM ${DOCKER_HUB_REGISTRY}/library/traefik:v3.7.10

# Validate renewed certificate/private-key pairs before publishing them.
RUN apk add --no-cache openssl
COPY --chmod=0755 anas-entrypoint.sh /usr/local/bin/anas-entrypoint
COPY --chmod=0755 anas-cert-watch.sh /usr/local/bin/anas-cert-watch.sh

ENTRYPOINT ["/usr/local/bin/anas-entrypoint"]
