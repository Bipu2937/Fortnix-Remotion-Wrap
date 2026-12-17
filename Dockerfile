# Fortnix Remotion Wrap in one image: Go server, Rust guardrail, Node renderer and Chrome Headless Shell.
# Build: docker build -t fortnix-wrap .
# Run:   docker run -p 8787:8787 -v fnx-data:/data --env-file .env fortnix-wrap

FROM rust:1-bookworm AS cli
WORKDIR /src/cli
COPY cli/ .
RUN cargo build --release

FROM golang:1.22-bookworm AS server
WORKDIR /src/server
COPY server/ .
RUN CGO_ENABLED=0 go build -o /out/fortnix-wrap ./cmd/fortnix-wrap

FROM node:22-bookworm-slim
# Libraries Chrome Headless Shell needs on Debian.
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates fonts-noto-core libnss3 libdbus-1-3 libatk1.0-0 libgbm1 libasound2 libxrandr2 \
      libxkbcommon0 libxfixes3 libxcomposite1 libxdamage1 libatk-bridge2.0-0 libpango-1.0-0 libcairo2 libcups2 \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY renderer/package.json renderer/package-lock.json renderer/
RUN cd renderer && npm ci && npx remotion browser ensure
COPY renderer/ renderer/
COPY --from=cli /src/cli/target/release/fnx /usr/local/bin/fnx
COPY --from=server /out/fortnix-wrap /usr/local/bin/fortnix-wrap
ENV FNX_ADDR=0.0.0.0:8787 \
    FNX_DATA_DIR=/data \
    FNX_BIN=/usr/local/bin/fnx \
    FNX_RENDERER=/app/renderer
VOLUME /data
EXPOSE 8787
# The server refuses nothing without a token, so set FNX_ADMIN_TOKEN in your .env when the port is reachable.
CMD ["fortnix-wrap"]
