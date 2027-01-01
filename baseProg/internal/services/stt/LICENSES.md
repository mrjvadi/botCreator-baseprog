# stt component licenses and deployment boundary

LAW-BASEPROG-STT-03 and LAW-BASEPROG-STT-09. This file records what
is known and what is still unverified. It is not legal advice, and
no distribution is allowed until every component is verified and
the owner decides.

| Component | Known | Where it may live |
|---|---|---|
| TinyASR Python binding | GPL-3.0-or-later (recorded in the stt court) | Platform server only, inside the central stt service. Never in a customer container, a delivered image, or a distributable bundle. Not vendored in this repository. |
| TinyASR engine (Rust) | Previously announced as Apache; not yet verified per component | Platform server only until verified. |
| Model `fa` (`fa-v2.tzf`, about 38 MB with VAD) | License not yet verified per component; SHA256 prefix `aaec798b` from the local catalog, full hash not yet recorded | Platform server only. The Go service requires the full pinned SHA256, the model version, and the worker command from config, and fails closed with `model_unavailable` otherwise. No download happens in code. |
| VAD component (about 1.9 MB) | License not yet verified | Platform server only. |
| `worker/tinyasr_worker.py` | This project's own script; imports the binding where the operator installed it | Central service only. It carries neither the binding nor the model. |
| Fake engine | This project's own simulator, labeled `fake-simulator` | Local tests only; refused in production. |

Open deployment facts, stated plainly:

- The binding API measured locally is
  `tinyasr.Model("fa", offline=True, threads=1)` and
  `model.transcribe(path, language="fa").text`, loading the model by
  name from the binding's offline cache. The hash-verified model
  file from config must therefore be the file the binding resolves
  as `fa` on the platform server; proving that identity on the real
  server is part of deployment acceptance (STT-11), not assumed
  here.
- Model disk use (about 38 MB) is far below the 2000000000 byte
  per-service disk cap; the service rejects a model file above the
  cap before any worker starts.
- Worker RAM measured locally is about 110 to 130 MB per worker at
  threads=1; worker count equals the real core count and stays
  inside the container cap of 2 CPU cores and 4 GB RAM.
- Quota granting, pricing, the CreatorBot traffic relay and ack
  with dedup on report_id, real
  Persian acceptance tests on the platform server, and inspector
  approval are still open. Voice search is not sold or promised
  until they close.
