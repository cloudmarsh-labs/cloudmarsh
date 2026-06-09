# syntax=docker/dockerfile:1.7

ARG GO_BUILDER_IMAGE=golang:1.24-alpine
ARG RUNTIME_BASE_IMAGE=alpine:3.20

FROM ${GO_BUILDER_IMAGE} AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/lakehouse-platform ./cmd/server

FROM ${RUNTIME_BASE_IMAGE}

COPY --from=builder /etc/ssl/certs /etc/ssl/certs

WORKDIR /app

COPY --from=builder /out/lakehouse-platform /app/lakehouse-platform

EXPOSE 8080

ENTRYPOINT ["/app/lakehouse-platform"]
CMD ["serve"]
