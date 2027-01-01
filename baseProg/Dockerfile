# Downloads are checksum-pinned (ADMIN-20): a changed font or
# resvg binary fails the build instead of silently shipping.
# Multi-stage: build inside a golang image (no Go toolchain needed on the
# host running `docker compose build`), ship only the static binary +
# config/ in the final image.
# Patch-pinned to go.mod (round 2); base-image digest pinning
# stays an explicit open owner operation until digests are read
# from the registry with owner approval, never guessed.
FROM golang:1.25.7-alpine AS build
WORKDIR /src
# Caps the compiler's own parallel worker count (default is GOMAXPROCS,
# i.e. every core) — an incident showed a handful of overlapping builds
# (each spawning several ~1GB `compile` workers) can exhaust a small
# server's RAM+swap together, well past what any per-container runtime
# mem_limit would have caught, since that only governs the run stage.
ENV GOFLAGS="-p=1"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY config ./config
COPY data ./data
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

# Minor-pinned; apk package versions float inside the 3.20 repo
# and digest pinning is the open owner operation above.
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
    && echo "696249a2c74b39ffdef55de4df2809c5b639d3ff80d618d8160a095d2fd49dca  /usr/share/fonts/baseprog/Vazirmatn.ttf" | sha256sum -c - \
    && curl -fsSL -o /usr/share/fonts/baseprog/Inter.ttf \
         "https://github.com/google/fonts/raw/main/ofl/inter/Inter%5Bopsz%2Cwght%5D.ttf" \
    && echo "29160a80ff49ddcab2c97711247e08b1fab27a484a329ce8b813d820dc559031  /usr/share/fonts/baseprog/Inter.ttf" | sha256sum -c - \
    && fc-cache -f \
    && curl -fsSL -o /tmp/resvg.tar.gz \
         "https://github.com/linebender/resvg/releases/download/v0.48.1/resvg-linux-x86_64.tar.gz" \
    && echo "fa8c26495a187e592c501db15bf9e8a9fdc051d4b2b336b39703d5b59f912b9d  /tmp/resvg.tar.gz" | sha256sum -c - \
    && tar xzf /tmp/resvg.tar.gz -C /usr/local/bin \
    && chmod +x /usr/local/bin/resvg \
    && rm /tmp/resvg.tar.gz \
    && apk del .chart-build

WORKDIR /app
COPY --from=build /out/server ./server
COPY config ./config
# Jokes corpus ships in the image at the default path (F2-P1-06).
COPY data/jokes ./data/jokes
EXPOSE 8090 8095
RUN adduser -D -u 10001 app && mkdir -p /app/data/cdn && chown -R 10001:10001 /app
USER 10001:10001
ENTRYPOINT ["./server"]
