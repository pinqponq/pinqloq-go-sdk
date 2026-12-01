# Pinqloq (Go)

Pinqloq is a structured logging and log shipping SDK for centralized application logs. It
captures HTTP request/response logs through standard `net/http` middleware and sends manual
application events to the Pinqloq log management platform using in-memory buffering, batching,
and HTTPS delivery. This is the Go counterpart of the [.NET](https://www.nuget.org/packages/pinqloq),
[Node.js](https://www.npmjs.com/package/pinqloq), and [Ruby](https://rubygems.org/gems/pinqloq)
`pinqloq` SDKs — same platform, same wire protocol, idiomatic API on each side.

Because the middleware is plain `func(http.Handler) http.Handler`, it works with any router built
on `net/http.Handler` — chi, gorilla/mux, `http.ServeMux`, or a framework's own `http.Handler`
adapter (e.g. Gin's `gin.WrapH`).

## Features

- Automatic HTTP request/response logging via standard `net/http` middleware
- Correlation id read from the caller's header, falling back to a generated UUID
- Name-based redaction of sensitive fields, headers, and whole endpoints
- Manual structured application events
- Buffered and batched HTTPS delivery, backed by a single background goroutine and a Go channel
- Graceful shutdown flush, `context`-aware

## Requirements

- Go 1.22 or later
- A Pinqloq project and secret key

## Installation

```bash
go get github.com/pinqponq/pinqloq-go-sdk/v2
```

## Quick Start

Store your secret key in an environment variable or a secret manager. Do not hardcode production
credentials.

```go
package main

import (
	"context"
	"net/http"
	"os"

	pinqloq "github.com/pinqponq/pinqloq-go-sdk/v2"
)

func main() {
	pinqloqClient, err := pinqloq.New(pinqloq.Options{
		SecretKey:             os.Getenv("PINQLOQ_SECRET_KEY"),
		APILogsCollectionName: "myapp_api_logs",
	})
	if err != nil {
		panic(err)
	}
	defer pinqloqClient.Shutdown(context.Background())

	mux := http.NewServeMux()
	mux.HandleFunc("/orders", ordersHandler)

	middleware := pinqloqClient.RequestLogging(pinqloq.RequestLoggingOptions{
		ExcludePaths: []string{"/health"},
	})

	http.ListenAndServe(":8080", middleware(mux))
}
```

The middleware captures the HTTP method, path, and status code as searchable metadata. The
request body, response body, request headers, and response headers go to the log detail as
`InputJson`, `OutputJson`, `RequestHeaders`, and `ResponseHeaders`. Bodies are truncated at 32 KB.

## Self-Hosted Server

By default, the SDK sends logs to the Pinqloq cloud. If you use the cloud, you do not need this
setting. If your company runs its own Pinqloq server, set `IngestAddress` to the address of its
ingest server:

```go
ingestAddress := os.Getenv("PINQLOQ_INGEST_ADDRESS")

pinqloqClient, err := pinqloq.New(pinqloq.Options{
	SecretKey:     os.Getenv("PINQLOQ_SECRET_KEY"),
	IngestAddress: &ingestAddress,
})
if err != nil {
	panic(err)
}
```

- `IngestAddress` is a pointer. `nil` means the Pinqloq cloud. An empty address is an error. So if
  the environment variable in this example is missing, the logs do not go to the cloud.
- Use an address without a path, for example `https://logs.example.com`. You can add a port.
- An IP address or a name on your internal network also works, for example `http://10.0.0.5:5010`.
- Use `http` only on an internal network that you trust. With `http`, the secret key and the logs
  are not encrypted on the network. Use `https` everywhere else.
- The Pinqloq cloud address must use `https`.
- If the address is not valid, `New` returns an error. The SDK does not send the logs to the cloud
  instead.

## Manual Logging

Call `Enqueue` directly on the client to send structured application events:

```go
pinqloqClient.Enqueue(pinqloq.LogEntry{
	Event:            "order.created",
	DeviceIdentifier: order.CustomerID,
	LogLevel:         pinqloq.LogLevelInformation,
	LogSourceType:    pinqloq.LogSourceTypeBackend,
	Metadata:         map[string]string{"orderId": order.ID},
}, nil, nil)
```

`pinqloqClient.Logger()` still returns the same `Logger` interface — useful when you want to pass just
the logging capability into a function or struct without handing it the whole client (middleware,
shutdown, and all).

`Event` is required on every entry.

`DeviceIdentifier` is optional and has no global fallback: set it per entry, and an entry that
leaves it unset is stored without one.

## Add Request Metadata

By default the middleware reads the optional `DeviceIdentifier` from the `Device-Identifier`
request header. Override how it is resolved with `ResolveDeviceIdentifier`. The override wins; if
it returns an empty string, the middleware falls back to the `Device-Identifier` header. If
neither resolves a value, the log is stored without a `DeviceIdentifier`.

```go
middleware := pinqloqClient.RequestLogging(pinqloq.RequestLoggingOptions{
	ExcludePaths: []string{"/health"},
	ResolveDeviceIdentifier: func(r *http.Request) string {
		return r.Header.Get("X-User-Id")
	},
	Metadata: map[string]pinqloq.EnricherFunc{
		"userId": func(r *http.Request, statusCode int, headers http.Header) string {
			return r.Header.Get("X-User-Id")
		},
	},
})
```

Use `Metadata` for searchable values such as user and tenant IDs. Use `Detail` for additional
drill-down information. The `event` key (the panel title) defaults to `"{method} {path}"` and can
be overridden via a `Metadata["event"]` enricher.

## Correlation ID

Every log carries a `CorrelationID` that ties together the records of a single request or flow.
The request-logging middleware fills it with no configuration: the caller's `Correlation-Id`
request header when present, otherwise a generated UUID.

```go
pinqloqClient.Enqueue(pinqloq.LogEntry{
	Event:            "order.created",
	DeviceIdentifier: order.CustomerID,
	CorrelationID:    currentCorrelationID,
}, nil, nil)
```

## Redacting Sensitive Values

Request and response bodies and headers may contain credentials, tokens, or personal information.
Unlike the .NET SDK's attribute-based redaction (which relies on C# reflection over typed DTOs —
not available in Go's `interface{}`-based JSON decoding), this SDK redacts by **name**, exactly
like the Node.js and Ruby SDKs:

- `RedactFields` — case-insensitive field/header names masked with `*****REDACTED*****` wherever
  they appear in a captured body or header, at any nesting depth.
- `RedactPaths` — path prefixes (matched the same way as `ExcludePaths`) where every value in
  `InputJson`, `OutputJson`, `RequestHeaders`, and `ResponseHeaders` is masked, keeping the JSON
  structure and header names intact.

```go
middleware := pinqloqClient.RequestLogging(pinqloq.RequestLoggingOptions{
	RedactFields: []string{"ssnLastFour"},
	RedactPaths:  []string{"/payment"},
})
```

A built-in, unconditional floor of common credential names (password, token, `Authorization`,
card numbers, ...) is always masked, even with no configuration — see
[`redaction.go`](redaction.go) for the full list. `pinqloq.NewRedactionPlan` and
`pinqloq.ApplyBodyRedaction`/`pinqloq.SerializeHeaders` are exported for a project running its own
request-logging middleware that wants the same redaction behavior.

## Security and Reliability

Logs are buffered in memory and sent in batches by a single background goroutine. Buffered logs
may be lost if the process is terminated without a graceful shutdown — call `pinqloqClient.Shutdown(ctx)`
on exit, passing a context with a deadline generous enough for the final flush.

Delivery failures are reported through `onFailed` callbacks and, even without callbacks, as
throttled log lines via the standard `log` package — never silently discarded, but also never
blocking. If your secret key is authorized for more than one collection, set
`APILogsCollectionName` (or a per-entry `CollectionName`); otherwise the batch is rejected.

Reading a request body larger than 32 MB is capped (`io.LimitReader`) before restoring it for the
next handler, to bound memory use on an unexpectedly large upload; only the first 32 KB of that
buffer is ever sent to Pinqloq.

## Documentation

- [.NET SDK](https://www.nuget.org/packages/pinqloq), [Node.js SDK](https://www.npmjs.com/package/pinqloq),
  [Ruby SDK](https://rubygems.org/gems/pinqloq) — the other implementations of this platform's
  wire protocol and feature set.
- [Full documentation](https://pinqloq.pinqponq.io/documentation.html)

## pinq-doq submodule

`.pinq-doq/` is a Git submodule that points to `pinqponq/pinqdoq`, a private repository. Clone this repository without `--recurse-submodules`. Without access to `pinqponq/pinqdoq`, `git submodule update` fails for `.pinq-doq/`. Skip that command. The Claude Code rules and skills from the submodule are already committed under `.claude/rules/` and `.claude/skills/`. The project builds and runs without the submodule. Some committed rules and skills still point to files under `.pinq-doq/`, and those files exist only in the submodule.

## License

MIT
