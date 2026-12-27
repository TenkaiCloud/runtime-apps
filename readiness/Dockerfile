ARG BUILDPLATFORM
ARG RUNTIME=alpine@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod ./
COPY readiness/ ./readiness/
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH GOPROXY=off go build -trimpath -ldflags="-s -w" -o /readiness ./readiness

# Inherit the real HEALTHCHECK and working directory for the image probe scenario.
FROM ${RUNTIME}
COPY --from=build /readiness /usr/local/bin/readiness
# A rollout must replace the manifest, not just point another tag at it.
ARG REVISION=original
LABEL test.revision=$REVISION
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/readiness"]
