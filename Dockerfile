# syntax=docker/dockerfile:1
#
# One Debian slim image for linux/amd64 and linux/arm64. The Go binary is
# cross-compiled on the build machine; only the small package step of the
# final stage runs under emulation for the other architecture.

FROM --platform=$BUILDPLATFORM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/dogear ./cmd/dogear

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS base
# Debian security fixes released since the base image was built, and CA
# certificates for Let's Encrypt and the Cloudflare API.
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get -y install --no-install-recommends ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/dogear /usr/local/bin/dogear
ENV DOGEAR_DATA_DIR=/data \
    DOGEAR_LISTEN=:8443
EXPOSE 8443
ENTRYPOINT ["/usr/local/bin/dogear"]

# Home Assistant wants its own architecture names in a label.
FROM base AS final-amd64
LABEL io.hass.arch="amd64"

FROM base AS final-arm64
LABEL io.hass.arch="aarch64"

FROM final-${TARGETARCH}
ARG VERSION=dev
LABEL io.hass.type="app" \
      io.hass.name="Dogear" \
      io.hass.version="${VERSION}" \
      org.opencontainers.image.title="Dogear" \
      org.opencontainers.image.description="Save recipes by sharing a link. Home network only." \
      org.opencontainers.image.source="https://github.com/TZdybel/dogear" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}"
