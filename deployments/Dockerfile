FROM golang:1.27.3-alpine AS development

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

CMD ["go", "tool", "gowatch"]

FROM development AS builder

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/syncnest-server ./cmd

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S syncnest \
    && adduser -S -G syncnest syncnest

COPY --from=builder /out/syncnest-server /usr/local/bin/syncnest-server

USER syncnest
EXPOSE 8080 8081

ENTRYPOINT ["/usr/local/bin/syncnest-server"]
