ARG BUILDPLATFORM
ARG RUNTIME=alpine@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod ./
COPY lifecycle/ ./lifecycle/
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH GOPROXY=off go build -trimpath -ldflags="-s -w" -o /lifecycle ./lifecycle

# Keep shell tools for interactive commands and write access to root-owned journal mounts.
FROM ${RUNTIME}
COPY --from=build /lifecycle /usr/local/bin/lifecycle
# Keep the inherited working directory: Kuma runs extra/healthcheck relative to it.
EXPOSE 8080
ENTRYPOINT ["lifecycle"]
