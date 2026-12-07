
# syntax=docker/dockerfile:1

# --------------------------------------------------
# Go dependencies
# --------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27.3-alpine3.22 AS go-deps

WORKDIR /src

COPY go.mod go.sum ./

RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    go mod download

# --------------------------------------------------
# Development
# --------------------------------------------------
FROM go-deps AS development

COPY . .

CMD ["go", "tool", "gowatch"]

# --------------------------------------------------
# Web build
# --------------------------------------------------
FROM --platform=$BUILDPLATFORM node:22-alpine3.22 AS web-builder

WORKDIR /src/web

COPY web/package.json web/package-lock.json ./

RUN --mount=type=cache,id=npm-cache,target=/root/.npm \
    npm ci

COPY web/ ./

RUN npm run build

# --------------------------------------------------
# Go build
# --------------------------------------------------
FROM go-deps AS builder

ARG TARGETOS
ARG TARGETARCH

COPY . .

RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    --mount=type=cache,id=gobuild,target=/root/.cache/go-build \
    mkdir -p /out && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build \
    -trimpath \
    -buildvcs=false \
    -ldflags="-s -w" \
    -o /out/syncnest \
    ./cmd

# --------------------------------------------------
# Runtime
# --------------------------------------------------
FROM alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S syncnest \
    && adduser -S -G syncnest syncnest \
    && mkdir -p /var/lib/syncnest/storage \
    && chown -R syncnest:syncnest /var/lib/syncnest

COPY --from=builder /out/syncnest /usr/local/bin/syncnest
COPY --from=web-builder /src/web/dist /usr/share/syncnest/web

ENV SYNCNEST_WEB_STATIC_DIR=/usr/share/syncnest/web

USER syncnest

EXPOSE 8080 8081

ENTRYPOINT ["/usr/local/bin/syncnest"]