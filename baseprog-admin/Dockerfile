# Multi-stage: build inside a golang image (no Go toolchain needed on the
# host running `docker compose build`), ship only the static binary — no
# config/ dir to copy, this binary reads only NATS_URL/ADMIN_ADDR/
# ADMIN_API_KEYS from env.
FROM golang:1.25-alpine AS build
WORKDIR /src
# Caps the compiler's own parallel worker count — see baseProg's own
# Dockerfile for the incident that motivated this (a handful of
# overlapping builds exhausted a small server's RAM+swap together).
ENV GOFLAGS="-p=1"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /out/admin ./cmd/admin

FROM gcr.io/distroless/static-debian12:nonroot
USER nonroot:nonroot
WORKDIR /app
COPY --from=build /out/admin ./admin
EXPOSE 8091
ENTRYPOINT ["./admin"]
