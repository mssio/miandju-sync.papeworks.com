# Stage 1: Build the binary
FROM golang:1.26-alpine AS builder
WORKDIR /app
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o miandju-sync .

# Stage 2: Final lightweight image
FROM alpine:3.24
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /app/miandju-sync .
ENTRYPOINT ["./miandju-sync"]
