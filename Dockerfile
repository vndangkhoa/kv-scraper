FROM --platform=linux/amd64 golang:1.25-alpine AS builder
WORKDIR /app
COPY . .
RUN go test -v ./... && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o kv-scraper ./cmd/server/main.go

FROM --platform=linux/amd64 alpine:3.20
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /app/kv-scraper /app/kv-scraper
RUN mkdir -p /app/data
ENV PORT=8090
ENV DATA_DIR=/app/data
EXPOSE 8090
CMD ["/app/kv-scraper"]
