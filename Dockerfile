# Stage 1: Build
FROM golang:alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o sleep-monitor .

# Stage 2: Run
FROM alpine:latest

WORKDIR /app

COPY --from=builder /app/sleep-monitor .
COPY --from=builder /app/index.html .

EXPOSE 8080

CMD ["./sleep-monitor"]
