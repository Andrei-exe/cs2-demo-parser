# API image: compiled in a full Go image, shipped as a static binary in distroless

FROM golang:1.27 AS build
WORKDIR /src

# Dependencies first, so this layer stays cached until go.mod/go.sum change
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY cmd ./cmd
COPY internal ./internal

# demoinfocs is pure Go, so CGO can be off and the binary runs without libc
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Empty dir owned by the nonroot user: a fresh named volume copies this ownership
RUN mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY --from=build --chown=65532:65532 /out/data /data

EXPOSE 3000
# Exec form: the binary is PID 1 and gets SIGTERM directly from `docker stop`
ENTRYPOINT ["/api", "-storage", "/data"]
