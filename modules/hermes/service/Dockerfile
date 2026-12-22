FROM golang:1.26-alpine AS build
WORKDIR /src
COPY --from=shared go.mod go.sum ./
COPY --from=shared internal ./internal
COPY . ./modules/hermes
RUN CGO_ENABLED=0 go build -trimpath -o /gateway ./modules/hermes/service
FROM scratch
COPY --from=build /gateway /gateway
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 1000:1000
ENTRYPOINT ["/gateway"]
