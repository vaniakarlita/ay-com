FROM golang:1.24-alpine AS builder

WORKDIR /app

ENV GOTOOLCHAIN=auto

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/gateway ./cmd/server

FROM alpine:3.20

WORKDIR /app

RUN adduser -D -u 1000 appuser && mkdir -p /tmp/ay-uploads && chown -R appuser:appuser /tmp/ay-uploads
USER appuser

COPY --from=builder /app/gateway .

EXPOSE 8080

CMD ["./gateway"]
