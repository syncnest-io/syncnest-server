FROM golang:1.27.3-alpine AS development

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

CMD ["go", "tool", "gowatch"]

FROM development AS builder

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/syncnest ./cmd

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S syncnest \
    && adduser -S -G syncnest syncnest \
    && mkdir -p /var/lib/syncnest/storage \
    && chown -R syncnest:syncnest /var/lib/syncnest

COPY --from=builder /out/syncnest /usr/local/bin/syncnest

USER syncnest
EXPOSE 8080 8081

ENTRYPOINT ["/usr/local/bin/syncnest"]
