#!/usr/bin/env python3
"""Central TinyASR worker for baseprog stt (LAW-BASEPROG-STT-03/05).

This script runs only on the platform server, inside the central
stt service. The TinyASR Python binding is GPL-3.0-or-later: neither
the binding nor the fa model is vendored in this repository or ever
shipped inside a customer container or a distributable bundle. The
operator installs the binding and places the model file on the
platform server; the Go service verifies the model SHA256 before
spawning this worker and passes the path in STT_MODEL_PATH.

Protocol: one JSON object per line on stdin
{"audio_path": ..., "format": ..., "language": "fa"} and one JSON
object per line on stdout {"text": ...} or {"error": "..."}.
The first stdout line is {"ready": true}, printed only after the
model is loaded. threads=1 is fixed: parallelism is separate worker
processes, never internal threads (measured: more threads only add
CPU and RAM). The voice file is owned and deleted by the Go
service; this worker never copies, caches, or logs audio or text.
"""

import json
import os
import sys


def main() -> int:
    # Single-threaded by law, whatever the environment says.
    for var in ("OMP_NUM_THREADS", "OPENBLAS_NUM_THREADS", "MKL_NUM_THREADS"):
        os.environ[var] = "1"
    model_path = os.environ.get("STT_MODEL_PATH", "")
    if not model_path or not os.path.isfile(model_path):
        print(json.dumps({"error": "model file not present"}), flush=True)
        return 1
    try:
        import tinyasr
    except Exception:
        print(json.dumps({"error": "tinyasr binding not installed"}), flush=True)
        return 1
    try:
        model = tinyasr.Model("fa", offline=True, threads=1)
    except Exception:
        print(json.dumps({"error": "model load failed"}), flush=True)
        return 1
    print(json.dumps({"ready": True}), flush=True)
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
            path = req["audio_path"]
            language = req.get("language") or "fa"
            if language != "fa":
                raise ValueError("unsupported language")
            text = model.transcribe(path, language="fa").text
            print(json.dumps({"text": text}, ensure_ascii=False), flush=True)
        except Exception:
            # Never echo audio paths, audio, or transcript in errors.
            print(json.dumps({"error": "transcribe failed"}), flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
