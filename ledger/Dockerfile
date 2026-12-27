ARG BUILDPLATFORM
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download github.com/lib/pq
COPY ledger/ ./ledger/
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH GOPROXY=off go build -trimpath -ldflags="-s -w" -o /ledger ./ledger

# Keep cat for independent inspection of the mounted note, including root-owned copies.
FROM alpine@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
COPY --from=build /ledger /usr/local/bin/ledger
# Rollback checks compare resolved image references, so two tags on one manifest won't work.
ARG REVISION=A
LABEL org.opencontainers.image.version=$REVISION
EXPOSE 8080
ENTRYPOINT ["ledger"]
