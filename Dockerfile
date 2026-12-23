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

# yt-dlp reads TikTok and Instagram posts. "go run ./tools/ytdlp" updates the
# version and both checksums. The unpacked build starts faster than the single
# file, which unpacks itself at every start.
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS ytdlp
ARG TARGETARCH
ARG YTDLP_VERSION=2026.12.12
ARG YTDLP_SHA256_AMD64=37490532c844b62736f0625b355ef7af7f9006ffc7a7fcb51a4a0edd07294367
ARG YTDLP_SHA256_ARM64=e8d0d7891d24b558aa8d99bcd159b0bc9673c07c85c3fb3ba492df8ebae08d16
RUN apt-get update \
 && apt-get -y install --no-install-recommends ca-certificates curl unzip \
 && case "$TARGETARCH" in \
      amd64) name=yt-dlp_linux; sum=$YTDLP_SHA256_AMD64 ;; \
      arm64) name=yt-dlp_linux_aarch64; sum=$YTDLP_SHA256_ARM64 ;; \
      *) echo "no yt-dlp for $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --retry 3 -o /tmp/yt-dlp.zip "https://github.com/yt-dlp/yt-dlp/releases/download/$YTDLP_VERSION/$name.zip" \
 && echo "$sum  /tmp/yt-dlp.zip" | sha256sum -c - \
 && mkdir /out && unzip -q /tmp/yt-dlp.zip -d /out/yt-dlp \
 && mv "/out/yt-dlp/$name" /out/yt-dlp/yt-dlp \
 && echo "$YTDLP_VERSION" > /out/yt-dlp/VERSION \
 && chmod -R a+rX /out/yt-dlp && chmod a+x /out/yt-dlp/yt-dlp

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS base
# Debian security fixes released since the base image was built, and CA
# certificates for Let's Encrypt and the APIs of the DNS services.
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get -y install --no-install-recommends ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=ytdlp /out/yt-dlp /opt/yt-dlp
RUN ln -s /opt/yt-dlp/yt-dlp /usr/local/bin/yt-dlp
COPY --from=build /out/dogear /usr/local/bin/dogear
# yt-dlp brings its own licences: /opt/yt-dlp/_internal/THIRD_PARTY_LICENSES.txt
COPY LICENSE THIRD_PARTY_LICENSES.txt /usr/share/doc/dogear/
# For certificates from outside: yt-dlp runs as another user and can't get in,
# even if the files are readable for everyone.
RUN mkdir -m 0700 /private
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
