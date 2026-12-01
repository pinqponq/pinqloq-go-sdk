# Changelog

All notable changes to the `pinqloq` Go module are documented here. This module follows
[Semantic Versioning](https://semver.org). Its version numbers are independent of the .NET
NuGet package, the npm package, and the RubyGems gem — all four ship on separate cadences for
the same platform, and mirror each other's feature set rather than their version numbers.

## Unreleased

**Added:**

- `Options.IngestAddress` sets the address of the server that receives the logs. Set it if your
  company runs its own Pinqloq server. Leave it `nil` to use the Pinqloq cloud, so cloud users do
  not need to change anything.
  - The address must use `http` or `https` and must not have a path. The Pinqloq cloud address must
    use `https`.
  - Use `http` only on an internal network that you trust. With `http`, the secret key and the logs
    are not encrypted on the network.
  - If the address is not valid, `New` returns an error. This includes a pointer to an empty string.
    The SDK does not send the logs to the cloud instead.

## 2.0.1 — 2026-09-18

**Changed:**

- `DeviceIdentifier` is now optional.
  - The request-logging middleware no longer rejects a request with HTTP 400 when no
    `DeviceIdentifier` resolves. The log is sent without one.
  - `Enqueue` / `EnqueueMany` no longer return an error when an entry has no `DeviceIdentifier`.
  - A blank `DeviceIdentifier` is now omitted from the wire payload instead of being sent as an
    empty string. The ingest API accepts logs without one and stores `null`.

**Changed (breaking):**

- `Options.DeviceIdentifier` removed ([pinqponq/pinqloq-dashboard#57](https://github.com/pinqponq/pinqloq-dashboard/issues/57)).
  With the field optional, a global fallback for it had nothing left to guarantee.
  `DeviceIdentifier` is now set per entry on a manual `Enqueue`, and resolved per request by
  `ResolveDeviceIdentifier` then the `Device-Identifier` header — nothing after that. A request
  that resolves neither is still logged, without a `DeviceIdentifier`. Remove the field from your
  `pinqloq.Options{...}` literal; the compiler reports it as an unknown field. If you relied on it
  to guarantee a value, set `ResolveDeviceIdentifier` instead.

## 2.0.0 — 2026-09-12

**Changed (breaking):**

- `Client.Middleware(RequestLoggingOptions)` renamed to `Client.RequestLogging(RequestLoggingOptions)`.
  Same signature and behavior — only the name changed, to match the concept's name in the .NET
  (`UsePinqloqRequestLogging`), Node.js (`client.requestLogging`), and Ruby
  (`Pinqloq::Rack::RequestLogging`) SDKs.
- Module path is now `github.com/pinqponq/pinqloq-go-sdk/v2`, per Go's semantic import
  versioning rules for a v2+ module. Update both the `go get` target and the import path.

## 1.1.0 — 2026-09-11

**Added:**

- `Client.Enqueue` / `Client.EnqueueMany` — shortcuts for `Client.Logger().Enqueue` /
  `Client.Logger().EnqueueMany`, so manual logging no longer needs the extra `.Logger()` call.
  `Client.Logger()` is unchanged and still useful when a function or struct should only receive
  the logging capability, not the whole client.

## 1.0.0 — 2026-09-08

**Added:**

- Initial release: feature parity with the .NET, Node.js, and Ruby SDKs' core surface, including
  the `Path` fixed field ([pinqponq/pinqloq#108](https://github.com/pinqponq/pinqloq/issues/108))
  from day one.
- `pinqloq.New(Options)` — buffered, batched manual structured logging (`Logger.Enqueue` /
  `Logger.EnqueueMany`), delivered to the same `/bulk` ingest endpoint the other SDKs use. The
  queue is a Go channel and the dispatcher a single background goroutine, batching on size or a
  `FlushInterval` timer.
- `Client.Middleware(RequestLoggingOptions)` — standard `func(http.Handler) http.Handler`
  middleware, compatible with any router built on `net/http.Handler` (chi, gorilla/mux,
  `http.ServeMux`, ...): captures method/path/status/duration, request/response bodies (32KB cap)
  and headers, resolves `DeviceIdentifier` (resolver → `Device-Identifier` header → global
  fallback, HTTP 400 if none resolve) and `CorrelationID` (`Correlation-Id` header → generated
  UUID).
- Redaction: a built-in, unconditional credential-name floor (password, token, Authorization,
  ...) plus `RedactFields` (name-based, any nesting depth) and `RedactPaths` (whole-body/header
  masking). Fails closed on a sensitive body that can't be parsed as JSON, matching the other
  three SDKs' behavior.
