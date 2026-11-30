# syntax=docker/dockerfile:1

# --- Build stage: compile a static binary ---
FROM golang:1.27-alpine AS build
WORKDIR /src

# Standard library only, so there is no go.sum; copying go.mod first still
# keeps the module layer cached when only source files change.
COPY go.mod ./
RUN go mod download

COPY . .
# CGO off -> fully static binary that runs on any base image.
# -trimpath and -s -w strip local paths and debug info for a smaller binary.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# --- Runtime stage: minimal image, non-root user ---
# Alpine instead of distroless/scratch: its busybox `wget` lets the compose
# healthcheck probe /healthz without adding code to the service.
FROM alpine:3.22
RUN addgroup -S app && adduser -S -G app -H -s /sbin/nologin app
COPY --from=build /out/server /usr/local/bin/server

USER app
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/server"]
