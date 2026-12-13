# miandju-sync: one-shot CLI, no server process and no listening port.
# Runtime config comes from a mounted .env file passed with --config; nothing
# secret is baked into the image.

# Stage 1: build a static binary.
# The compiler runs on the build host's native platform ($BUILDPLATFORM) and
# cross-compiles for the target (--platform, e.g. linux/amd64), so building
# amd64 on an Apple Silicon Mac doesn't run Go under QEMU emulation.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY main.go ./
COPY internal ./internal
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/miandju-sync .

# Stage 2: minimal runtime, non-root
FROM alpine:3.24
RUN apk --no-cache add ca-certificates \
    && addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app
COPY --from=build /out/miandju-sync /usr/local/bin/miandju-sync
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/miandju-sync"]
