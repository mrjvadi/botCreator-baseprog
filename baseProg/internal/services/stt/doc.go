// Package stt is the central speech-to-text service of baseprog
// (LAW-BASEPROG-STT-01..12): Persian voice transcription with
// TinyASR model fa, built once centrally for every project.
//
// Boundaries that define this package:
//
//   - License: the TinyASR Python binding is GPL-3.0-or-later, so the
//     binding and the model live only on the platform server inside
//     this central service and never enter a customer container, a
//     delivered image, or a distributable bundle (STT-03). This Go
//     package carries neither: it spawns an operator-configured
//     central worker process (worker/tinyasr_worker.py imports the
//     binding where the operator installed it) and verifies the
//     model file by pinned SHA256 before any worker starts.
//   - Deployment: built locally, not deployed. Without a model path,
//     a full pinned SHA256, a model version, and a worker command
//     the engine is unavailable and every request fails closed with
//     model_unavailable; nothing is downloaded and no transcript is
//     fabricated. The fake engine is an explicit local simulator
//     (model_version "fake-simulator") and is refused in production.
//   - Identity and quota: the only bus edge into this service is
//     music -> svc.v1.stt.transcribe with a signed delegation whose
//     instance is the initiating API key's key_id hash and whose
//     scope is stt.transcribe. Per-instance quota is a seconds
//     balance, separate from byte traffic and from cost, reserved
//     atomically before queueing and transcription and released on
//     service error, timeout, cancellation, or a full queue. Reserve
//     and settle are both max(declared valid duration, trustworthy
//     measured duration from WAV samples, Opus packets, or MP3
//     frames); a forged header or unreadable compressed duration
//     fails closed and settle never returns below the declaration.
//     Workers never exceed the real core count, the queue is at most
//     64, and per-instance concurrency is at most 4; config above a
//     cap is rejected and clamped. The default balance
//     is zero: granting quota is an owner/CreatorBot decision that
//     is still pending, so an ungranted instance fails closed.
//   - Privacy: voice lives only in request memory and in one 0600
//     temp file for the worker, zeroed and deleted on success,
//     error, timeout, and cancellation. Cancellation kills the
//     worker immediately and frees the slot and reservation at once;
//     it never waits out the request timeout. The transcript is returned
//     only in the response of the same request; it is never logged,
//     cached, or stored. Durable records hold quota metadata only.
package stt
