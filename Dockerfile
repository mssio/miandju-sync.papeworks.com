# miandju-sync: one-shot CLI, no server process and no listening port.
# Runtime config comes from a mounted .env file passed with --config; nothing
# secret is baked into the image.

# Stage 1: build a static binary
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/miandju-sync .

# Stage 2: minimal runtime, non-root
FROM alpine:3.24
RUN apk --no-cache add ca-certificates \
    && addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app
COPY --from=build /out/miandju-sync /usr/local/bin/miandju-sync
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/miandju-sync"]
