# One Dockerfile for every Go service. Build from the repository root:
#
#   docker build -f infrastructure/Dockerfile --build-arg SERVICE=catalog -t bloomy-catalog .
#
# In compose (services/<name>/compose.yaml):
#
#   build:
#     context: ../..
#     dockerfile: infrastructure/Dockerfile
#     args:
#       SERVICE: catalog
#       # EXTRA_PACKAGES: ""            # extra apk packages, none needed now
#
# The service is built from services/<SERVICE> inside the go.work workspace
# together with pkg.

ARG GO_VERSION=1.26
FROM golang:${GO_VERSION}-alpine AS build
ARG SERVICE
WORKDIR /src
COPY go.work* ./
COPY pkg ./pkg
COPY services ./services
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    test -n "${SERVICE}" && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/service ./services/${SERVICE}

FROM alpine:3.21
ARG EXTRA_PACKAGES=""
# wget (busybox) is used by the compose healthcheck; tzdata for STORE_TZ.
RUN apk add --no-cache ca-certificates tzdata ${EXTRA_PACKAGES}
COPY --from=build /out/service /usr/local/bin/service
USER nobody
EXPOSE 8080 8081
ENTRYPOINT ["service"]
