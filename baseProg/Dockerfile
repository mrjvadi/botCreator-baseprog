# Multi-stage: build inside a golang image (no Go toolchain needed on the
# host running `docker compose build`), ship only the static binary +
# config/ in the final image.
FROM golang:1.25-alpine AS build
WORKDIR /src
# Caps the compiler's own parallel worker count (default is GOMAXPROCS,
# i.e. every core) — an incident showed a handful of overlapping builds
# (each spawning several ~1GB `compile` workers) can exhaust a small
# server's RAM+swap together, well past what any per-container runtime
# mem_limit would have caught, since that only governs the run stage.
ENV GOFLAGS="-p=2"
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20

# Base runtime, unchanged.
RUN apk add --no-cache ca-certificates tzdata

# The chart service (internal/services/chart) rasterizes its SVGs with
# resvg, which needs three things this image didn't have:
#
#   - resvg itself. Its published release binary is glibc-linked, so it
#     needs gcompat AND libgcc on musl — gcompat alone gets as far as
#     failing on _Unwind_Resume. Verified rendering a real PNG here; that
#     is why this image stays alpine rather than following MarketRateBot's
#     own container onto debian for the same feature.
#   - Fonts. Without them every label rasterizes as empty boxes. Noto
#     covers Latin and Arabic script (Persian symbol labels), and
#     Vazirmatn/Inter are fetched because alpine has no package for either
#     and they are what the cards are designed in.
#   - fontconfig, so resvg can find any of the above.
#
# curl is installed and removed inside the same layer: it exists only to
# fetch the three files, and leaving it behind would put an HTTP client in
# a runtime image that has no use for one.
RUN apk add --no-cache --virtual .chart-build curl tar \
    && apk add --no-cache gcompat libgcc fontconfig font-noto font-noto-arabic \
    && mkdir -p /usr/share/fonts/baseprog \
    && curl -fsSL -o /usr/share/fonts/baseprog/Vazirmatn.ttf \
         "https://github.com/google/fonts/raw/main/ofl/vazirmatn/Vazirmatn%5Bwght%5D.ttf" \
    && curl -fsSL -o /usr/share/fonts/baseprog/Inter.ttf \
         "https://github.com/google/fonts/raw/main/ofl/inter/Inter%5Bopsz%2Cwght%5D.ttf" \
    && fc-cache -f \
    && curl -fsSL -o /tmp/resvg.tar.gz \
         "https://github.com/linebender/resvg/releases/download/v0.48.1/resvg-linux-x86_64.tar.gz" \
    && tar xzf /tmp/resvg.tar.gz -C /usr/local/bin \
    && chmod +x /usr/local/bin/resvg \
    && rm /tmp/resvg.tar.gz \
    && apk del .chart-build

WORKDIR /app
COPY --from=build /out/server ./server
COPY config ./config
EXPOSE 8090 8095
RUN adduser -D -u 10001 app && mkdir -p /app/data/cdn && chown -R 10001:10001 /app
USER 10001:10001
ENTRYPOINT ["./server"]
