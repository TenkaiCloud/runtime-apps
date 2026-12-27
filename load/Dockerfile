ARG BUILDPLATFORM
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod ./
COPY load/ ./load/
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH GOPROXY=off go build -trimpath -ldflags="-s -w" -o /load ./load

FROM scratch
COPY --from=build /load /load
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/load"]
