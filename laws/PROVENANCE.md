# Provenance register (C-P2-17)

Recorded wave 2, checkpoint 91. Anything not evidenced here is an
explicit open owner item; no licence is guessed.

## resvg
- Version v0.48.1, `resvg-linux-x86_64.tar.gz` from
  github.com/linebender/resvg releases.
- sha256 `fa8c26495a187e592c501db15bf9e8a9fdc051d4b2b336b39703d5b59f912b9d`,
  pinned and verified in `baseProg/Dockerfile`.
- Upstream licence: MPL-2.0 (resvg project). Binary is used
  unmodified as an external renderer.

## Fonts
- Vazirmatn variable TTF from google/fonts `ofl/vazirmatn`,
  sha256 `696249a2c74b39ffdef55de4df2809c5b639d3ff80d618d8160a095d2fd49dca`,
  pinned in `baseProg/Dockerfile`. OFL-1.1 (google/fonts ofl tree).
- Inter variable TTF from google/fonts `ofl/inter`,
  sha256 `29160a80ff49ddcab2c97711247e08b1fab27a484a329ce8b813d820dc559031`,
  pinned in `baseProg/Dockerfile`. OFL-1.1 (google/fonts ofl tree).
- Noto / Noto Arabic: Alpine packages `font-noto`,
  `font-noto-arabic` (alpine:3.20 repo, versions float inside the
  repo; digest pinning is the open owner operation noted in the
  Dockerfile). OFL-1.1 upstream.
- DejaVu: not installed by the current Dockerfile; no provenance
  claim is made for it.

## Chart icons (664 entries, config/chart-icons.yaml)
- URLs are the platform's own immutable CDN links
  (`https://cdn.ir404.site/f/<id>/file`), produced by ingesting each
  source image once through `svc.v1.cdn.fetch-external`; the table
  was moved from MarketRateBot. `cmd/rastericons` converts SVG
  entries to PNG copies in the same CDN store.
- OPEN (owner): the original upstream source and licence of each
  icon category (currency flags, crypto logos, hand-drawn commodity
  icons) is not recorded in this repo. Until the owner supplies the
  source/licence record per category, icon licence provenance stays
  explicitly open; no licence is asserted here.
