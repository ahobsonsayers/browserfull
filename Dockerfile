# Pinned versions, bumped nightly by .github/workflows/update.yaml
ARG AGENT_BROWSER_VERSION=0.43.0
ARG FORTRESS_VERSION=153.0.8010.36

FROM node:24-slim AS agent-browser
ARG AGENT_BROWSER_VERSION
RUN npm install -g --allow-scripts=agent-browser agent-browser@$AGENT_BROWSER_VERSION

# Fortress: intermediate stage. Extra layers do not reach the final image.
FROM debian:bookworm-slim AS fortress
ARG FORTRESS_VERSION
ARG TARGETARCH

# Tools to unpack and strip the release.
RUN apt-get update && \
    apt-get install -y --no-install-recommends binutils ca-certificates curl && \
    rm -rf /var/lib/apt/lists/*

# Download the release for the target architecture and unpack it.
RUN set -eux; \
    case "$TARGETARCH" in \
      amd64) arch=x64 ;; \
      arm64) arch=arm64 ;; \
      *) echo "unsupported architecture: $TARGETARCH"; exit 1 ;; \
    esac; \
    base="https://github.com/tiliondev/fortress/releases/download/v${FORTRESS_VERSION}"; \
    major="${FORTRESS_VERSION%%.*}"; \
    asset="fortress-v${major}-linux-${arch}.tar.gz"; \
    mkdir -p /opt/tilion; \
    curl -fsSL "$base/$asset" | tar -xz -C /opt/tilion --strip-components=1

# Drop debug symbols. The binary still runs the same.
RUN strip --strip-unneeded /opt/tilion/chrome

# Keep only the two UI locales we serve.
RUN find /opt/tilion/locales -type f -name '*.pak' ! -name 'en-US.pak' ! -name 'en-GB.pak' -delete

# Licence texts are not in the release tarball.
RUN set -eux; \
    for f in LICENSE NOTICE LICENSE-BSD-LEGACY; do \
      curl -fsSL --create-dirs -o "/opt/tilion/licenses/$f" \
        "https://raw.githubusercontent.com/tiliondev/fortress/v${FORTRESS_VERSION}/$f"; \
    done

# Builder Image
FROM golang:1.27 AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -v -o ./bin/browserfull ./cmd/browserfull

# Distribution Image
FROM debian:stable-slim

ENV HOME=/browserfull
ENV XDG_CACHE_HOME=/browserfull/.cache
ENV DISPLAY=:99

# --test-type drops the infobar --no-sandbox raises in a headed window
ENV AGENT_BROWSER_ARGS=--test-type

ENV BROWSERFULL_ALLOWED_ORIGINS=*
ENV BROWSERFULL_BROWSER_EXECUTABLE_PATH=/opt/tilion/tilion
ENV BROWSERFULL_DATA_DIR=/data

# Fortress runtime libraries, mirroring their packaging/Dockerfile. curl is needed by
# the launcher to derive the persona timezone from the egress IP.
RUN apt-get update && \
    apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    fontconfig \
    libasound2 \
    libatk-bridge2.0-0 \
    libatk1.0-0 \
    libcairo2 \
    libcups2 \
    libdrm2 \
    libgbm1 \
    libglib2.0-0 \
    libnspr4 \
    libnss3 \
    libpango-1.0-0 \
    libvulkan1 \
    libxcomposite1 \
    libxdamage1 \
    libxfixes3 \
    libxkbcommon0 \
    libxrandr2 \
    libxshmfence1 \
    mesa-vulkan-drivers \
    python3 \
    tini \
    xvfb && \
    rm -rf /var/lib/apt/lists/*

# User and directory setup
RUN useradd browser --uid 1000 --home-dir "$HOME" && \
    mkdir -p "$HOME/.cache" "$BROWSERFULL_DATA_DIR" "$BROWSERFULL_DATA_DIR/extensions" && \
    chown -R browser:browser "$HOME" "$BROWSERFULL_DATA_DIR"

# Install agent-browser
COPY --from=agent-browser --chown=browser:browser \
     /usr/local/bin/agent-browser /usr/local/bin/agent-browser

# Install Fortress (launcher, fonts and licence texts)
COPY --from=fortress --chown=browser:browser /opt/tilion/ /opt/tilion/

# Install browserfull
COPY --from=builder --chown=browser:browser /app/bin/browserfull /usr/local/bin/browserfull
COPY --chown=browser:browser scripts/entrypoint.sh /usr/local/bin/entrypoint.sh

USER browser
WORKDIR "$BROWSERFULL_DATA_DIR"

EXPOSE 8080

ENTRYPOINT ["tini", "--", "/usr/local/bin/entrypoint.sh"]
CMD ["/usr/local/bin/browserfull"]
