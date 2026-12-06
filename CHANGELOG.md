# Changelog

## Unreleased

Nothing yet.

---

## v0.12.0

Closes a token forgery hole in the JWT helpers. **Upgrading needs a check of your JWT secret: see below.** Adds `MinSecretLength` and `ErrInvalidSecret`.

### Security

- **An empty JWT secret let anyone forge a token.** HMAC accepts a zero-length key, and neither bedrock nor golang-jwt rejected one. So `RequireAuth(os.Getenv("JWT_SECRET"))` with the variable unset accepted any token signed with an empty key, and anyone could sign one. `RequireAuth`, `GenerateJWT` and `ValidateJWT` now require a secret of at least **`MinSecretLength`** (32 bytes, the HS256 minimum in RFC 7518 §3.2). `RequireAuth` panics with a shorter one, so the process fails at startup instead of serving. `GenerateJWT` and `ValidateJWT` return an error wrapping the new **`ErrInvalidSecret`**.
- **`ValidateJWT` requires an expiry.** A token with no `exp` claim was valid forever, because golang-jwt checks `exp` only when it is present. It is now rejected. Tokens from `GenerateJWT` always carry one.
- **`ValidateJWT` accepts HS256 only.** HS384 and HS512 tokens signed with the same secret were accepted too. `GenerateJWT` has always signed with HS256.

### Changed

- **`RequireAuth` 401s carry `WWW-Authenticate: Bearer`,** as RFC 6750 requires. The JSON body is unchanged.

### Upgrading

1. **Check your secret is at least 32 bytes in every environment.** A shorter one makes `RequireAuth` panic at startup, which fails the deploy. That is the point: before this release a missing secret left every token forgeable. To make a new one: `openssl rand -base64 48`.
2. **Call `RequireAuth` during startup,** in `Routes()` or before `Run`, not per request, so a bad secret stops the process before it serves anything.
3. **Changing the secret signs everyone out.** Every outstanding token stops validating. Users with a token signed under an empty or short secret need a new one anyway.
4. **Tokens from anywhere other than `GenerateJWT`** must be HS256 and carry `exp`, or they are now rejected.

### Module versions

| module | tag | requires |
|---|---|---|
| `github.com/Jack4Code/bedrock` | `v0.12.0` | — |
| `github.com/Jack4Code/bedrock/grpc` | `grpc/v0.1.0` (unchanged) | `bedrock >= v0.5.0` |

---

## v0.11.0

Raises the minimum Go version to 1.27.4. No API or behaviour change.

### Changed

- **Requires Go 1.27.4.** Both modules' `go` directive moves from 1.27.3 to 1.27.4, so a service upgrading to this release must be on Go 1.27.4 or later. The `grpc` module's change ships with its next tag; `grpc/v0.1.0` still declares 1.25.5.

### Module versions

| module | tag | requires |
|---|---|---|
| `github.com/Jack4Code/bedrock` | `v0.11.0` | — |
| `github.com/Jack4Code/bedrock/grpc` | `grpc/v0.1.0` (unchanged) | `bedrock >= v0.5.0` |

---

## v0.10.0

A panicking scheduled job no longer takes the process down. The exported API only gains `ErrJobPanicked`.

### Fixed

- **A panicking scheduled job no longer crashes the process.** robfig/cron v3 does not recover panics in jobs (v2 did), so a `Job.Handler` that panicked took down the whole service, HTTP routes included. The panic is now recovered and logged at `Error` through `Options.Logger` with its stack trace, and the job keeps its schedule. If the job sets `OnError`, it receives the panic as an error wrapping the new **`ErrJobPanicked`** (check with `errors.Is`); without `OnError`, the panic is logged once, not twice. A panic inside `OnError` is recovered and logged too. This matches how `After` already treats panicking tasks.

### Module versions

| module | tag | requires |
|---|---|---|
| `github.com/Jack4Code/bedrock` | `v0.10.0` | — |
| `github.com/Jack4Code/bedrock/grpc` | `grpc/v0.1.0` (unchanged) | `bedrock >= v0.5.0` |

---

## v0.9.0

Raises the minimum Go version to 1.27.3, and stops `JSON` from trying to write a body for a status that cannot carry one. No API change.

### Changed

- **Requires Go 1.27.3.** Both modules' `go` directive moves from 1.25.5 to 1.27.3, so a service upgrading to this release must be on Go 1.27.3 or later. The `grpc` module's change ships with its next tag; `grpc/v0.1.0` still declares 1.25.5.

### Fixed

- **`JSON(http.StatusNoContent, nil)` no longer errors.** `JSONResponse.Write` encoded `Data` whatever the status, so a 204 got a `null` body that net/http refuses; `serveRoute` then called `http.Error` after the 204 was already sent, and net/http logged a superfluous `WriteHeader` on every such response. Clients always saw a clean 204, which is why it went unnoticed. For a status that cannot carry a body (1xx, 204, 304), `Write` now sends the headers and status only: no body, no `Content-Type`, and any `Data` is ignored. Go 1.27's `httptest.ResponseRecorder` refuses the body too, so before this fix, handler tests that wrote one of these responses failed there.

### Module versions

| module | tag | requires |
|---|---|---|
| `github.com/Jack4Code/bedrock` | `v0.9.0` | — |
| `github.com/Jack4Code/bedrock/grpc` | `grpc/v0.1.0` (unchanged) | `bedrock >= v0.5.0` |

---

## v0.8.0

Adds `bedrock.After`. Additive and backwards compatible: a service that never calls it behaves exactly as on v0.7.0, and there is no upgrade checklist.

### Added

- **`bedrock.After(ctx, fn)`** — runs `fn` once the handler has returned and its response has been written, so the caller is not kept waiting for work its answer does not depend on. **It is best-effort:** the work runs in-process after the caller was told the request succeeded, so a crash or a shutdown deadline loses it silently. Use it for work whose loss is tolerable, or as the fast path in front of something durable. [AFTER.md](AFTER.md) has the full semantics and the webhook pattern (persist, `202 Accepted`, process in `After`, sweep with a job) that makes it safe for work that must happen.

  What bedrock adds over a bare `go func()`: the task's context keeps the request's values without its cancellation; shutdown drains tasks after the servers and **before `OnStop`**, so a database pool `OnStop` closes is still open while they finish; panics are recovered and logged; and concurrency is capped, with tasks past the cap dropped and logged rather than queued.

  Four deliberate boundaries, each covered by a test: tasks still run if the client disconnected, since the handler did its part; tasks are discarded if the handler panics; `After` returns `ErrAfterUnavailable` outside a bedrock request or once the handler has returned, rather than accepting a task it will never run; and the drain is bounded by the server phase of `ShutdownTimeout`, after which still-running tasks are cancelled and abandoned.

- **`Options.AfterLimit`** — how many requests' `After` tasks may run at once. Zero means `DefaultAfterLimit` (100). No effect on a service that never calls `After`.

### Unchanged

`Route`, `Handler`, `Response`, middleware, and every existing `Options` field. The exported API only gains `After`, `ErrAfterUnavailable`, `DefaultAfterLimit` and `Options.AfterLimit`. Per request, the handler now receives a child of the request context carrying an empty task list; it has the same values, deadline and cancellation as before.

### Module versions

| module | tag | requires |
|---|---|---|
| `github.com/Jack4Code/bedrock` | `v0.8.0` | — |
| `github.com/Jack4Code/bedrock/grpc` | `grpc/v0.1.0` (unchanged) | `bedrock >= v0.5.0` |

---

## v0.7.0

Logs requests whose connection closed before the handler finished, and puts deadlines on reading request headers and on idle keep-alive connections. No API change; the visible differences are one new log line, one skipped write, and stalled or idle connections being dropped, all described below.

### Changed

- **A handler that returns after its connection closed is now logged** at `Warn`: `connection closed before response was written`, with `method`, `path`, `remote_addr` and `elapsed`. The peer that closed it may be a proxy or load balancer timing out rather than the end client; `remote_addr` tells the two apart. net/http cancels the request context when the client goes away, but it cannot stop a handler that never checks it — the handler runs to completion and its response goes into a dead connection with no trace on the server side. That matters most for long-running endpoints whose caller has a timeout and retries (webhook senders, mostly): the caller records a failure for work that was actually done, and the retry does it again. The log line is how a service finds out.

  The context only gets cancelled once the request body has been read to EOF; until then net/http is not watching the connection. A handler that wants to stop early, rather than just be logged, should drain the body and then select on `ctx.Done()`.

- **No `500` fallback for a disconnected client.** When `Response.Write` fails and the request context is already cancelled, bedrock no longer calls `http.Error`, since there is no one to receive it. `Response.Write` is still called, so a custom `Response` that releases resources in `Write` is unaffected.

- **Request headers must arrive within 10 seconds.** bedrock's HTTP servers (the app router and the health server) now set `ReadHeaderTimeout`. Until now a client could open a connection, send a partial request line and stall, holding a connection and a goroutine forever; enough of them exhaust the process's file descriptors (Slowloris). The clock starts when the connection is accepted (for later requests on a keep-alive connection, at their first byte) and stops once the headers are read, so a connection that sends nothing at all is dropped too, but request bodies and handler run time are not limited and no request context can be cancelled by it. No legitimate client takes 10 seconds to send its headers, but the value is fixed: a service whose clients genuinely need longer would need it made configurable first.

- **Idle keep-alive connections are closed after 2 minutes.** bedrock's HTTP servers now set `IdleTimeout`. With neither it nor `ReadTimeout` set, a client could make one request and then hold the connection open indefinitely. It applies only between requests on a connection, never while one is being read or handled, so long-running handlers are unaffected and no request context can be cancelled by it. Clients that reuse connections simply reconnect after a quiet spell. Fixed, like the header timeout.

### Module versions

| module | tag | requires |
|---|---|---|
| `github.com/Jack4Code/bedrock` | `v0.7.0` | — |
| `github.com/Jack4Code/bedrock/grpc` | `grpc/v0.1.0` (unchanged) | `bedrock >= v0.5.0` |

The gRPC module needs nothing from this release, so its `require` stays where it is and it does not need retagging. See [RELEASING.md](RELEASING.md).

---

## v0.6.0

Adds global middleware. Additive and backwards compatible: nothing changes for a service that does not set the new field, and there is no upgrade checklist.

### Added

- **`Options.Middleware`** — middleware applied to every application route this process registers, without each `Route` having to list it. It runs outside per-route middleware: globals first, in the order given, then the route's own, then the handler. A route that declares no `Middleware` of its own still gets them.

  It exists for checks that must not be forgettable. The motivating case is an edge token — a secret header injected by a reverse proxy and validated by the backend, so a request that reached the process without transiting the proxy is dropped. Applied per route, such a check is missing from the next route somebody adds, which is precisely the failure it defends against. **Bedrock ships the hook only**; the check itself belongs in the service.

  Four boundaries, each deliberate and each covered by a test:

  | | |
  |---|---|
  | health endpoints | **excluded** — `/health`, `/ready` and `/live` are registered as raw handlers and never enter the chain, so a global that rejects unauthenticated requests cannot fail liveness probes. An orchestrator whose probes fail restarts the task indefinitely, which would make adding an edge token check an outage rather than a control. |
  | loopback subrouter | **included** — `HostConfig.TrustLoopback` matches on the client-supplied `Host` header, so a global that did not apply there could be stepped around by any remote caller sending `Host: localhost`. |
  | `OPTIONS` preflight | **bypassed** — preflight is answered by a separate raw handler, because a browser cannot attach credentials to a preflight and gating it breaks CORS for legitimate clients. The consequence is that `OPTIONS` returns 200 for any registered path regardless of what the global would decide, so it can be used to enumerate which paths exist. That is the accepted trade, not an oversight. |
  | CORS | **stays outermost** — globals run inside it, so a rejected request still carries CORS headers and a browser sees the status rather than an opaque network error. |

  There is no env var override, unlike `Serve` and `RunJobs`: middleware is code, not configuration.

### Unchanged

`Route`, per-route middleware semantics, `Chain`, and every other part of the API. A nil or empty `Options.Middleware` — which is every existing service — produces exactly the behaviour of v0.5.0.

### Module versions

| module | tag | requires |
|---|---|---|
| `github.com/Jack4Code/bedrock` | `v0.6.0` | — |
| `github.com/Jack4Code/bedrock/grpc` | `grpc/v0.1.0` (unchanged) | `bedrock >= v0.5.0` |

The gRPC module needs nothing from this release, so its `require` stays where it is and it does not need retagging. See [RELEASING.md](RELEASING.md).

---

## v0.5.0

Adds `github.com/Jack4Code/bedrock/grpc`, a second module that runs gRPC servers under bedrock's lifecycle, and changes how the shutdown budget is spent to make that work.

**Nothing in this release breaks compilation.** Existing services build unchanged. The changes that matter are behavioural, which means `go build` passing is not evidence the upgrade is safe — read "Upgrading from v0.4.0" below.

### Added

- **`bedrock.Server`** — an interface for anything that runs for the process lifetime and needs bedrock to own its startup ordering and drain: a gRPC server, a metrics endpoint, a queue consumer. Supply implementations through `Options.Servers`. Nothing about it is gRPC-specific.
- **`github.com/Jack4Code/bedrock/grpc`** (package `bgrpc`) — a gRPC server implementing `bedrock.Server`, with the `grpc.health.v1` service wired to bedrock's readiness and an opt-in reflection service. A **separate Go module**, so services that speak only HTTP do not carry protobuf in their module graph. See [GRPC.md](GRPC.md).
- **`Options.Health`** — supply your own `*HealthStatus` instead of having bedrock create one, so the gRPC health service and the HTTP `/ready` endpoint report the same state.
- **`Options.ShutdownTimeout`** — bounds the drain, replacing timeouts that were hardcoded per path (30s for a service with routes, 5s for a background one). Defaults to 30s.
- **`Options.OnStopTimeout`** — the slice of `ShutdownTimeout` held back for `OnStop`. Defaults to a fifth of it.
- **`config.BaseConfig.GRPCPort`** and **`GetGRPCPort()`** — reads `NOMAD_PORT_grpc` then `GRPC_PORT` then the `grpc_port` TOML key, exactly as the HTTP, health and metrics ports do.
- A service with no HTTP routes but at least one `Server` is now a normal service. `Routes()` returning `nil` no longer means "background mode" unless there are no servers either.

### Changed

- **Servers drain concurrently rather than sequentially in reverse order.** They are independent listeners; draining them one after another made them share a budget they had no reason to share, so one server that would not drain cut off requests still in flight on every server behind it. **Drain order between `Server`s is now undefined.**
- **Servers get `ShutdownTimeout` minus the `OnStopTimeout` reserve** — 24s rather than 30s at the defaults. This is the one behavioural regression in the release: in-flight requests have 6 fewer seconds to finish before the server is forced closed.
- **`OnStop` now receives a context with a deadline. In v0.4.0 it received `context.Background()`** and could run for as long as it liked, holding a shutdown open indefinitely. It now gets whatever the drain left over, floored at `OnStopTimeout` — roughly the full `ShutdownTimeout` after a clean drain, and the reserve (6s at the defaults) after one that hit the deadline. **This is the change most likely to affect an existing service**; see the upgrade notes.

### Fixed

- **`bedrock/grpc` could not be installed.** Its `go.mod` required the parent at the placeholder pseudo-version `v0.0.0-00010101000000-000000000000` and satisfied it with a `replace ../`. A `replace` is only honoured in the main module, so consumers resolved the unsatisfiable `require` and got `invalid version: unknown revision 000000000000`. The require now names a real published version. `scripts/check_submodule.sh` guards it in CI by building a throwaway consumer outside the tree.
- GRPC.md claimed the health service reporting `NOT_SERVING` during a drain is observable by health probes. Only already-open `Watch` subscribers see it; a unary `Check` on a fresh connection — including the Nomad `type = "grpc"` check the same document recommends — gets connection-refused, because `GracefulStop` closes the listener first. Both are correctly read as "stop sending traffic"; the documentation was simply wrong about the mechanism.

### Module versions

The two modules are versioned and tagged separately, and `bedrock/grpc` depends on `bedrock`:

| module | tag | requires |
|---|---|---|
| `github.com/Jack4Code/bedrock` | `v0.5.0` | — |
| `github.com/Jack4Code/bedrock/grpc` | `grpc/v0.1.0` | `bedrock >= v0.5.0` |

**Adding `bedrock/grpc` to a service still on bedrock v0.4.0 will upgrade it to v0.5.0**, because Go's minimal version selection takes the highest version any module in the graph requires. You get the behavioural changes above whether or not you asked for them, so read this entry before adding the gRPC module rather than after.

See [RELEASING.md](RELEASING.md) for why the tag order matters.

---

## Upgrading from v0.4.0

Nothing here requires a code change. These are checks to run against your own service, in descending order of how likely they are to matter.

**1. How long does your `OnStop` take?**

This is the one that can bite. In v0.4.0 `OnStop` received `context.Background()` — no deadline, no cancellation — so cleanup that took a minute simply took a minute. It is now bounded:

| drain outcome | what `OnStop` gets (defaults) |
|---|---|
| servers drained cleanly | ~30s — the unused remainder of `ShutdownTimeout` |
| servers hit the deadline | 6s — the `OnStopTimeout` reserve |

If your cleanup can exceed those, either raise the budget, or stop passing the context into the slow part:

```go
bedrock.Options{
    ShutdownTimeout: 60 * time.Second,
    OnStopTimeout:   20 * time.Second, // servers get 40s, cleanup always gets >= 20s
}
```

Cleanup that ignores its context entirely still works — bedrock does not kill the goroutine, it only signals — but it delays process exit past `ShutdownTimeout`, which is what the deadline exists to prevent. If your orchestrator's kill timeout is 30s, a 60s `OnStop` gets SIGKILLed regardless of what bedrock does.

**2. Does 24 seconds still drain your longest request?**

The default drain window for in-flight work drops from 30s to 24s. If you have requests that legitimately run longer than that — long-polls, streamed exports, slow upstreams — raise the budget explicitly:

```go
bedrock.Options{
    ShutdownTimeout: 45 * time.Second, // servers get 36s, OnStop gets 9s
}
```

The reserve is carved out of `ShutdownTimeout`, not added to it, so total drain time is still bounded by the one number. `OnStopTimeout` must be shorter than `ShutdownTimeout`; bedrock rejects the configuration at startup rather than at the deploy that discovers it.

**3. Do you pass more than one `Server` in `Options.Servers`?**

If so, check that no `Shutdown` implementation assumes another server is already down or still up. They now run at the same time. A service passing zero or one `Server` — which is every service that has not adopted the gRPC module — is unaffected by this.

**4. Nothing else.**

`App`, `Route`, `Response`, `Handler`, `Visibility`, `HostConfig`, the CORS config and the health endpoints are untouched. `Run`, `RunWithCORS` and `RunWithOptions` keep their signatures.

### Verifying the upgrade in your own service

```bash
go get github.com/Jack4Code/bedrock@v0.5.0
go build ./... && go vet ./... && go test ./...
```

A green build tells you nothing about the drain changes, so exercise the one that matters — start the service, hold a request open past your longest expected duration, send `SIGTERM`, and confirm it exits within `ShutdownTimeout` with the request either completed or cleanly refused:

```
INFO  shutting down
ERROR server forced to shutdown  server=http  err="context deadline exceeded"
INFO  servers stopped
```

If your `OnStop` flushes metrics, deregisters from service discovery, or closes a database, confirm those log lines still appear after a shutdown that hit the deadline — that is the case where cleanup is working against the reserve rather than the full budget.

---

## v0.4.0 and earlier

Predate this changelog. See the git history.
