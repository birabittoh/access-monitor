FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY main.go .

RUN CGO_ENABLED=0 GOOS=linux go build -o access-monitor .

FROM alpine:latest

RUN apk --no-cache add ca-certificates systemd sudo

WORKDIR /root/

COPY --from=builder /app/access-monitor .

# Create a volume for the database
VOLUME /root/data

EXPOSE 8080

CMD ["./access-monitor"]
