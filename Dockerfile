ARG AGENT_BROWSER_VERSION=0.43.0
ARG FORTRESS_VERSION=153.0.8010.36

# agent-browser image
FROM node:24-slim AS agent-browser

ARG AGENT_BROWSER_VERSION

RUN npm install -g \
        --allow-scripts=agent-browser \
        agent-browser@$AGENT_BROWSER_VERSION

# Fortress image
FROM debian:bookworm-slim AS fortress

ARG FORTRESS_VERSION

# Tools to unpack and strip the release.
RUN apt-get update && \
    apt-get install -y --no-install-recommends \
        binutils \
        ca-certificates \
        curl

# Download fortress
RUN ARCH=$(dpkg --print-architecture | sed 's|amd64|x64|') && \
    ASSET_BASE_URL="https://github.com/tiliondev/fortress/releases/download/v$FORTRESS_VERSION" && \
    ASSET_NAME="fortress-v${FORTRESS_VERSION%%.*}-linux-$ARCH.tar.gz" && \
    mkdir -p /opt/tilion && \
    curl -fsSL "$ASSET_BASE_URL/$ASSET_NAME" | \
        tar -xz -C /opt/tilion --strip-components=1

# Drop debug symbols
RUN strip --strip-unneeded /opt/tilion/chrome

# Keep only the UI locale we serve.
RUN find /opt/tilion/locales \
        -type f \
        -name '*.pak' \
        ! -name 'en-US.pak' \
        -delete

# Add licenses
RUN FILE_BASE_URL="https://raw.githubusercontent.com/tiliondev/fortress/v$FORTRESS_VERSION" && \
    curl -fsSL --create-dirs --output-dir /opt/tilion/licenses --remote-name-all \
        "$FILE_BASE_URL/LICENSE" \
        "$FILE_BASE_URL/NOTICE" \
        "$FILE_BASE_URL/LICENSE-BSD-LEGACY"

# Application builder image
FROM golang:1.27 AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -v -o ./bin/browserfull ./cmd/browserfull

# Distribution image
FROM debian:stable-slim

ENV HOME=/browserfull
ENV XDG_CACHE_HOME=/browserfull/.cache
ENV DISPLAY=:99

# --test-type drops the infobar --no-sandbox raises in a headed window
ENV AGENT_BROWSER_ARGS=--test-type

ENV BROWSERFULL_ALLOWED_ORIGINS=*
ENV BROWSERFULL_BROWSER_EXECUTABLE_PATH=/opt/tilion/tilion
ENV BROWSERFULL_DATA_DIR=/data

# Install system dependencies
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
    mkdir -p \
        "$HOME/.cache" \
        "$BROWSERFULL_DATA_DIR" \
        "$BROWSERFULL_DATA_DIR/extensions" && \
    chown -R browser:browser \
        "$HOME" \
        "$BROWSERFULL_DATA_DIR"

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
