FROM golang:1.24-alpine AS builder

WORKDIR /app

ENV GOTOOLCHAIN=auto

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/notification-service ./cmd/server

FROM alpine:3.20

WORKDIR /app

RUN adduser -D -u 1000 appuser
USER appuser

COPY --from=builder /app/notification-service .

EXPOSE 8084 50054

CMD ["./notification-service"]
