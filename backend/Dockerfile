ARG GO_BUILDER_IMAGE=golang:1.24-alpine
ARG RUNTIME_BASE_IMAGE=alpine:3.20
ARG GOPROXY=https://goproxy.cn,direct

FROM --platform=$BUILDPLATFORM ${GO_BUILDER_IMAGE} AS builder
ARG GOPROXY
ARG TARGETOS
ARG TARGETARCH
ENV GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -o /out/lakehouse-platform ./cmd/server

FROM builder AS test

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=secret,id=postgres_dsn,env=BACKFILL_SENSOR_TEST_POSTGRES_DSN \
    go test ./...

FROM ${RUNTIME_BASE_IMAGE}

COPY --from=builder /etc/ssl/certs /etc/ssl/certs

WORKDIR /app

COPY --from=builder /out/lakehouse-platform /app/lakehouse-platform

EXPOSE 8080

ENTRYPOINT ["/app/lakehouse-platform"]
CMD ["serve"]
