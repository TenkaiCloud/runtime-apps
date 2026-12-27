FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY main.go ./
RUN CGO_ENABLED=0 GOPROXY=off go build -trimpath -o /whoami main.go

FROM alpine@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS base
COPY --from=build /whoami /whoami
ENV PORT=8080
EXPOSE 8080
USER 1000:1000
CMD ["/whoami"]

# Selecting worker must not inherit the health check of the default stage.
FROM base AS worker
ENV FIXTURE_STAGE=worker

FROM base AS server
ENV FIXTURE_STAGE=server
HEALTHCHECK --interval=5s --timeout=3s --retries=3 CMD wget -qO- "http://127.0.0.1:$PORT/" || exit 1
