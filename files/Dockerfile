ARG BUILDPLATFORM
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY files/ ./files/
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH GOPROXY=off go build -trimpath -ldflags="-s -w" -o /files ./files
# The rollback command identifies the image from inside the container.
ARG REVISION=A
RUN echo "$REVISION" > /revision

# Deployment commands use shell tools on the same root-owned volume as the writer.
FROM alpine@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
COPY --from=build /files /usr/local/bin/files
COPY --from=build /revision /etc/revision
EXPOSE 8080
ENTRYPOINT ["files"]
