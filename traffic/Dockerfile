ARG BUILDPLATFORM
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod ./
COPY traffic/ ./traffic/
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH GOPROXY=off go build -trimpath -ldflags="-s -w" -o /traffic ./traffic

FROM scratch
COPY --from=build /traffic /traffic
USER 65534:65534
ENTRYPOINT ["/traffic"]
