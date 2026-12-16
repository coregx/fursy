# Changelog

All notable changes to FURSY will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Planned
- ozzo-routing compatibility layer (lowercase `Get`/`Post` methods) — deferred, see ADR-001

## [0.7.1] - 2026-12-16

### Added
- **Timeout middleware** — `middleware.Timeout(d)` and `middleware.TimeoutWithConfig(cfg)` attach a deadline to `c.Request.Context()` and return a 503 RFC 9457 Problem when the handler fails with the deadline error before writing a response (handler-set headers are discarded). Cooperative (no extra goroutine, safe with pooled `Context`); supports `Skipper`, custom `ErrorHandler`, and the `ErrRequestTimeout` cancellation cause

### Changed
- **`golang-jwt/jwt/v5` v5.3.1 → v5.4.0** — dependency update; token validation is stricter: CR/LF in any token segment is rejected (RFC 7515), `MapClaims` treats `exp: 0` as expired instead of missing, an invalid-type `aud` in `MapClaims` returns `ErrInvalidType`, and expiration errors include the elapsed time. Tokens that relied on the old leniency (for example `exp: 0` meaning "no expiry") are now rejected; use a future `exp` value. Omitting `exp` is supported only when `JWTConfig.RequireExpiration` is explicitly false
- **Example 10 (production boilerplate)** — now uses type-safe generic handlers and tag validation, and wires `CORS_ORIGINS` into the CORS middleware ([#33], [#40], contributed by [@hashi-divyansh](https://github.com/hashi-divyansh))

### Fixed
- **Informational `1xx` responses no longer commit the response** — `103 Early Hints` (any 1xx except `101 Switching Protocols`) is forwarded without marking the response written, so a following final status or the error handler's response (for example the `Timeout` middleware's 503) is still sent. The same rule applies to the Logger, CircuitBreaker, Timeout and OpenTelemetry response-writer wrappers
- **Timeout discards in-place header mutations on timeout** — the header snapshot deep-copies value slices, so a handler chain that mutates a header value in place (`c.Response.Header()["X-K"][0] = ...`) no longer changes the restored 503 headers

[#33]: https://github.com/coregx/fursy/pull/33
[#40]: https://github.com/coregx/fursy/pull/40

## [0.7.0] - 2026-10-09

### Breaking
- **Removed package-level generic functions** — `fursy.GET[Req, Res](router, path, handler)` and the six siblings (`POST`, `PUT`, `DELETE`, `PATCH`, `HEAD`, `OPTIONS`) are removed. Migration: `router.POST(path, handler)` (type parameters inferred). These functions were deprecated since v0.5.0 and did not record type metadata for OpenAPI generation.

### Added
- **OpenAPI schemas from type-safe handlers** — `router.GET/POST/...` and `RouteGroup` methods now record `Req`/`Res` types and emit request-body/response schemas ([#20], contributed by [@esmin](https://github.com/esmin))
- **Named component schemas** — inferred types are registered once in `components.schemas` and referenced with `$ref` (removes inline duplication; recursive types terminate)
- **Auto-generated `operationId`** — operations without an explicit id get a deterministic, unique id from method + path (e.g. `getUsersById`); explicit ids are preserved
- **`RouteOptions.SuccessStatus`** — set the inferred success status (e.g. 201/204; 204 emits no body)
- **`RouteOptions.OptionalRequestBody`** — mark the inferred request body as not required
- **Auto-declared path parameters** — `:id` templates are emitted as required `in: path` parameters
- **`RouteGroup.HandleWithOptions`** — OpenAPI metadata for grouped plain handlers
- **New example** — `examples/03-rest-api-with-openapi/` demonstrates generated OpenAPI (schemas + `$ref`, status codes, groups, deprecation)

### Changed
- **Variadic `*RouteOptions`** on generic route methods (source-compatible; existing two-argument calls unchanged)
- **Default 400/500 responses** no longer overwrite user-supplied `RouteOptions.Responses`
- **`Res == Empty` defaults to 204** — handlers with no response body (`Box[Req, Empty]`) now infer `204 No Content` instead of `200 Success` in the generated OpenAPI document. Override with `RouteOptions{SuccessStatus: 200}` if needed.
- **Explicit + inferred responses merge** — `RouteOptions.Responses` entries are merged with the inferred success response, not replaced. A custom `404` no longer drops the inferred `200`.

### Fixed
- **`generateSchema` cycle detection** — recursive/mutually-recursive types no longer recurse infinitely
- **`time.Time`** → `{"type":"string","format":"date-time"}` (was `{"type":"object"}`)
- **Embedded structs** — anonymous fields are promoted into the parent schema (unless they have an explicit JSON tag)
- **`[]byte`** → `{"type":"string","format":"byte"}` (was array of integers); named `[]byte` types handled the same way
- **`json.RawMessage`** → `{}` (unconstrained schema, not base64)
- **`RouteResponse` without `ContentType`** — defaults to `application/json` (2xx) or `application/problem+json` (4xx+) instead of an empty media-type key

[#20]: https://github.com/coregx/fursy/pull/20

## [0.6.3] - 2026-10-08

### Security
- **Global body limit** — `SetMaxBodySize` now applies to ALL handlers, not just generic `Box[Req,Res]`. Plain handlers via `router.Handle()` were previously unlimited — memory DoS vector.

### Added
- **`SetErrorLogger(func(error, *http.Request))`** — hook for unclassified errors before 500 response. Only fires on unexpected errors; Problem/ValidationErrors/DecodeError are handled before this point.
- **Fuzz tests** — `FuzzRadixLookup` and `FuzzRoutePattern` for radix tree edge cases (~3.3M executions, no panics).

### Changed
- **Body limit applies to plain handlers** — `SetMaxBodySize` now enforces the limit on `router.Handle()` handlers too (was generic-only). Existing plain handlers accepting bodies >4MB will get 413. Use `SetMaxBodySize(0)` to disable.

### Fixed
- CORS docs: must be registered **before** auth middleware (JWT, BasicAuth), not just globally.

## [0.6.2] - 2026-10-08

### Security
- **Open redirect via RedirectTrailingSlash** — paths with `\` or `//` rejected before redirect
- **responseWriter: Hijack()** — WebSocket upgrades work through base wrapper (broken since v0.5.2). Full middleware-chain support since plugins/stream → coregx/stream v0.1.6 (#28)

### Fixed
- **Shutdown idempotent** — `sync.Once` prevents double callback execution
- **Form/multipart parse errors → 400** — `ParseForm`/`ParseMultipartForm` errors wrapped in `DecodeError` (was 500)
- **CORS default AllowHeaders** — includes `Content-Type,Accept,Authorization` (JSON POST works out of the box)
- **CircuitBreaker: 4xx Problem not failure** — `fursy.NewProblem(404,...)` no longer trips the breaker
- **CircuitBreaker: RequestWindow sliding** — ring buffer tracks last N requests (was cumulative)
- **OpenAPI: literal colons preserved** — `convertPathToOpenAPI` segment-start check (AIP-136 regression)
- **OpenAPI: path parameters auto-declared** — `:id`/`*path` → required Parameter objects (was invalid OAS 3.1)
- Stale API references removed from README, SECURITY.md, llms.md, plugin READMEs

### Added
- **`Context.RoutePattern()`** — registered route pattern for observability (OTel span names, logging)
- **OTel: `http.route` attribute** on spans; span names use pattern instead of raw URL

### Dependencies
- plugins/examples: fursy pin → v0.6.2 (post-release)

## [0.6.1] - 2026-09-11

### Fixed
- **Literal colon in path segment** — mid-segment colons (e.g., `/documents:commit`) are now treated as literal characters per RFC 3986 Section 3.3. Only colons at segment start (after `/`) trigger wildcard param matching. Enables Google AIP-136 custom methods (`resource:action`) and Microsoft Azure patterns. Fixes #21.

## [0.6.0] - 2026-09-11

### Security
- **CORS preflight echo bypass** — preflight responses now return only filtered allowed headers, not raw `Access-Control-Request-Headers` value
- **Example JWT alg confusion** — production boilerplate validates `*jwt.SigningMethodHMAC` before returning key
- **PanicHandler re-panics `http.ErrAbortHandler`** — matches Recovery() behavior, Go net/http expects propagation

### Added
- **`NewRateLimiter()`** — returns `*RateLimiter` with exported `Handler()` and `Stop()` methods for lifecycle management
- **`RateLimitConfig.NoHeaders`** — opt-out from `X-RateLimit-*` response headers (previously impossible to disable)

### Changed
- **RFC 9457 Problem Details is now the default error response** for all auto-generated errors:
  - Router: 404, 405, 413, 415, 400 (binding/decode), 500
  - Middleware: JWT 401, BasicAuth 401, RateLimit 429, CircuitBreaker 503, Recovery 500
  - Content-Type changed from `text/plain` to `application/problem+json`
- **Form binding type errors** (e.g., `age=abc`) now return 400 Bad Request (was 500 Internal Server Error)
- **`Problem.WithExtension`/`WithExtensions`** — deep-copy map to prevent aliasing between chained calls
- **Shutdown godoc** — fixed order description (drain connections first, then callbacks)

### Fixed
- **CODEOWNERS** — removed references to non-existent `/internal/pool/`, `/handler.go`, `/Makefile`
- **SECURITY.md** — removed non-existent APIs (CSRF, Timeout, BodyLimit, HTTPSRedirect), fixed RateLimit signature, updated supported versions to 0.5.x
- **llms.md** — corrected `encoding/json/v2` → `encoding/json`, fixed stale API examples
- **Plugin READMEs** — replaced `router.Run()` with `http.ListenAndServe()`
- **README.md** — updated performance numbers (256 ns → 53 ns, 0 alloc)

### Dependencies
- plugins/opentelemetry: OTel v1.38.0 → v1.46.0
- plugins/validator: go-playground/validator v10.24.0 → v10.30.4
- plugins/database: modernc.org/sqlite v1.40.1 → v1.58.0
- plugins: fursy v0.5.3 → v0.5.4, stream v0.1.4 → v0.1.5

## [0.5.4] - 2026-09-10

### Changed
- **JWT: expiration required by default** — tokens without `exp` claim now return 401. Opt-out via `RequireExpiration: &false` in JWTConfig
- **HEAD→GET fallback** — HEAD requests automatically serve GET handler when no explicit HEAD route (RFC 9110). Body suppressed by net/http
- **Global middleware on 404/405** — middleware chain now executes for ALL responses including 404/405/OPTIONS. Logger, RateLimit, Secure see all traffic
- **OPTIONS without middleware** — returns 204+Allow even when no middleware registered (was 405)
- **Empty params forbidden** — `/a//b` on route `/a/:id/b` now returns 404 (was 200 with empty param)
- **RateLimit: proper LRU** — `container/list` replaces `insertOrd` slice, `Stop()` for cleanup goroutine, `sync.Mutex` (not `RWMutex`)

### Fixed
- **Radix R1: percent-encoded wildcard markers** — `findChild` no longer descends into wildcard nodes for literal `:` or `*` characters. `/users/%3Aid` → param=`:id` (was empty)
- **Radix R3: conflict messages** — "param/catch-all conflict" instead of misleading "route already exists"
- **Plugin go.mod** — updated to Go 1.27, removed external `replace` path
- **stream v0.1.4** — Hub lifecycle fix + security: same-origin default (CheckOrigin), MaxMessageSize 4MB, WriteTimeout 10s

### Added
- CI: matrix jobs for all plugin modules, example builds, govulncheck
- `RateLimit.Stop()` for cleanup goroutine lifecycle management
- 14 TDD tests covering all changes

## [0.5.2] - 2026-09-10

### Security
- **CORS wildcard+credentials panic** — `CORSWithConfig` panics if `AllowOrigins="*"` + `AllowCredentials=true` (browser security bypass prevention)
- **BasicAuth timing-safe comparison** — `BasicAuthAccounts` uses `subtle.ConstantTimeCompare`
- **JWT: no detail leak** — error handler returns generic "Unauthorized", not internal error details
- **JWT: case-insensitive bearer** — `strings.EqualFold` for auth scheme (RFC 6750)
- **Recovery: re-panic ErrAbortHandler** — Go net/http expects this to propagate

### Fixed
- **Typed decode errors** — `binding.DecodeError` replaces `strings.Contains` anti-pattern. Truncated JSON now returns 400 (was 500)
- **ResponseWriter wrapper** — `written` flag covers ALL write paths (XML, Blob, NoContent, direct Write), not just String/JSON/Problem
- **RateLimit: Burst fix** — `max(1, int(Rate*2))` prevents Burst=0 at low rates
- **RateLimit: O(1) eviction** — insertion-order tracking replaces O(n) map scan
- **RateLimit: cleanup goroutine** — guarded by `sync.Once`, no duplicate goroutines
- **Allow header sorted** — deterministic order (was random from map iteration)
- **Vary: Add not Set** — CORS `Vary: Origin` no longer overwrites existing Vary values
- **CORS preflight documented** — must be global (`router.Use()`), not per-group

### Removed
- All remaining `c.DB()`/`c.SSE()` references from docs and godoc

### Added
- `binding.DecodeError` type for typed error classification
- Differential fuzz test for radix tree (Fable 5.1 contribution)
- Radix edge case tests (empty params, trailing slash, Contains)
- Middleware `Next()` requirement documented in HandlerFunc godoc

## [0.5.1] - 2026-09-10

### Fixed
- **Error pipeline** — `Router.SetErrorHandler()` with default mapping: Problem→status code, ValidationErrors→422, binding errors→400/415, unknown→500 without details. Previously all errors returned plain-text 500
- **Group middleware inheritance** — child groups with explicit middleware now append to parent middleware instead of replacing it. Prevents auth bypass when nesting groups
- **Shutdown order** — `Shutdown()` now drains active connections before calling cleanup callbacks. Previously callbacks (e.g. db.Close) ran while requests were still active
- **CORS preflight** — OPTIONS requests now reach middleware without explicit OPTIONS route. `Vary: Origin` header added on all CORS responses
- **405 Allow header** — 405 Method Not Allowed now includes `Allow` header listing valid methods (RFC 9110)
- **Group routes in OpenAPI** — routes registered via RouteGroup now appear in generated OpenAPI spec
- **Rate limit XFF spoofing** — default KeyFunc now uses `RemoteAddr` instead of trusting `X-Forwarded-For`

### Added
- `Router.SetErrorHandler(ErrorHandler)` — custom error handler
- `Router.SetMaxBodySize(int64)` — request body size limit (default 4MB, mapped to 413)
- `Tree.Contains(path)` — zero-alloc existence check for 405 responses

### Removed
- `Context.DB()` — broken context key, use `database.GetDB(c)` instead
- `Context.SSE()` — stub, use `stream.SSEUpgrade(c, handler)` instead
- `Context.WebSocket()` — stub, use `stream.WebSocketUpgrade(c, handler, opts)` instead
- `ErrStreamNotImported` — no longer needed

### Changed
- `encoding/json/v2` imports replaced with `encoding/json` (Go 1.27 default)

### Security
- Body size limit prevents memory DoS via large request bodies
- Rate limit no longer trusts spoofable proxy headers by default
- Error handler does not leak internal error details to clients
- CORS `Vary: Origin` prevents cache poisoning

## [0.5.0] - 2026-09-10

### Added
- **Go 1.27 Generic Methods on Router** — first Go HTTP router with native generic methods. `router.POST("/users", handler)` with type inference from handler signature. No explicit `[Req, Res]` needed at call site.
- **Generic Methods on RouteGroup** — `group.POST("/users", handler)` with same type inference
- **`Contains()` method on radix Tree** — zero-alloc existence check for 405 responses

### Changed
- **Go 1.27 required** (was 1.25) — needed for generic methods on concrete types
- **Breaking: non-generic verb methods removed** — `router.GET(path, HandlerFunc)` replaced by `router.Handle("GET", path, handler)`. Same for Group.
- **Package-level functions deprecated** — `fursy.POST[Req,Res](router, ...)` still works but deprecated; use `router.POST(path, handler)` instead
- **Dependency bump** — golang.org/x/time v0.15.0 → v0.16.0
- **CI updated** — Go 1.27, removed obsolete `GOEXPERIMENT=jsonv2` (now default in Go 1.27)

### Performance
- **Zero-allocation routing** — caller-provided param buffer from `sync.Pool`:
  - Static: 256 ns → **53 ns** (4.8x faster), 1 alloc → **0 alloc**
  - Parametric: 326 ns → **64 ns** (5.1x faster), 0 alloc
  - Root path: 256 ns → **46 ns** (5.6x faster), 0 alloc
  - Wildcard: 539 ns → **58 ns** (9.3x faster), 0 alloc
  - Deep nesting (4 params): 561 ns → **143 ns** (3.9x faster), 0 alloc

## [0.4.1] - 2026-09-10

### Fixed
- **Idempotent Bind()** — `Box.Bind()` is now idempotent; calling it after the automatic bind (in `adaptGenericHandler`) no longer returns `ErrEmptyRequestBody` for JSON/XML bodies
- **Double-bind in all examples** — removed manual `Bind()` from 11 example handlers across 7 files that would fail on JSON POST requests
- **Documentation consistency** — fixed 32 places across README, llms.md, plugin READMEs, example READMEs, and godoc comments that incorrectly showed manual `Bind()` inside handlers

### Changed
- **GitHub Flow** — switched from Git-Flow to GitHub Flow; `develop` branch removed, all PRs target `main`
- **CONTRIBUTING.md rewritten** — fixed 12 factual errors (wrong directory paths, non-existent packages, outdated API signatures, stale metrics)
- **Dependency bump** — golang-jwt/jwt/v5 v5.3.0 → v5.3.1, golang.org/x/time v0.14.0 → v0.15.0 ([#10](https://github.com/coregx/fursy/pull/10), thanks @hashi-divyansh)

### Removed
- `RELEASE_GUIDE.md` — internal release process, replaced by automated tooling
- `scripts/pre-release-check.sh` — replaced by automated tooling

### Tests
- Added 4 contract tests for `Bind()` idempotency (JSON double-bind, form double-bind, multi-call, auto-bind direct access)

## [0.4.0] - 2026-07-16

### Added
- **Trailing Slash Handling** — configurable via `WithTrailingSlash()` ([#6](https://github.com/coregx/fursy/issues/6))
  - `IgnoreTrailingSlash` (default): `/users` and `/users/` are distinct routes
  - `StripTrailingSlash`: silently serves the handler without redirect
  - `RedirectTrailingSlash`: 301 (GET) or 308 (other methods) redirect to canonical URL
  - Bidirectional: handles both adding and removing trailing slashes
  - Query strings preserved across redirects
  - 405 Method Not Allowed correctly considers alternate paths
  - 100% test coverage on all new functions (16 test functions, 43 test cases, 2 benchmarks)

### Fixed
- **ResponseWriter missing http.Flusher** — all ResponseWriter wrappers now implement `http.Flusher` and `Unwrap()` ([#7](https://github.com/coregx/fursy/issues/7))
  - Logger, CircuitBreaker, OpenTelemetry tracing, and OpenTelemetry metrics wrappers
  - SSE streaming (`text/event-stream`) now works correctly with middleware enabled
  - `Flush()` delegates to underlying ResponseWriter; `Unwrap()` returns the original (Go 1.20+ convention)

### Changed
- **ServeHTTP refactored**: extracted `handleNotFound()`, `tryTrailingSlashLookup()`, `existsInTree()` for reduced cognitive complexity and better maintainability
- **Lint cleanup**: resolved all 48 pre-existing golangci-lint issues (goconst, govet inline)
- **Test Coverage**: 93.8% → **94.6%** (+0.8%)

### Performance
- Exact match with trailing slash enabled: **142 ns/op, 1 alloc/op** (near-zero overhead vs baseline 131 ns)
- Strip trailing slash (fallback path): **240 ns/op, 2 allocs/op** (well under 500ns target)

## [0.3.4] - 2026-03-05

### Changed
- **Test Coverage**: Comprehensive test coverage improvements for awesome-go submission
  - Total coverage: 90.1% → **93.8%** (+3.7%)
  - Core (`fursy`): 93.1% → **94.3%** (+1.2%)
  - Binding (`internal/binding`): 64.4% → **97.7%** (+33.3%)
  - Middleware: 91.7% → **95.6%** (+3.9%)

### Added
- **Binding Tests**: Full coverage for `setField` (all Go types: int8-64, uint8-64, float32/64, bool, string), `mapForm` edge cases (non-pointer, non-struct, unexported fields, missing values), XML/multipart binder error paths
- **Box Tests**: Tests for `Unauthorized()` and `Forbidden()` response methods
- **Generic Router Tests**: Tests for `HEAD[Req,Res]()` and `OPTIONS[Req,Res]()` (new file `router_generic_test.go`)
- **OpenAPI Tests**: Tests for `WriteJSON()` (Content-Type, body validation) and `WriteYAML()` (not-implemented error)
- **CircuitBreaker Tests**: Tests for `CircuitBreaker()` default constructor, `CircuitBreakerWithName()`, `GetState()`, `GetCounts()`, `Reset()`, `FormatState()`
- **Middleware Tests**: Tests for `Logger()` and `Recovery()` default constructors

### Fixed
- **README.md**: Fixed 5 critical API mismatches between documentation and actual code
  - `JWT()` signature: was showing config struct, corrected to `JWT(signingKey)` / `JWTWithConfig(config)`
  - `RateLimit()` signature: was showing config struct, corrected to `RateLimit(rate, burst)` / `RateLimitWithConfig(config)`
  - `CircuitBreaker()` signature: removed non-existent fields (`ResetTimeout`, `FailureRatio`), added helper functions
  - `router.Run()`: replaced with `http.ListenAndServe()` (Run method does not exist)
  - Package godoc: fixed `*fursy.Box` without type params → `*fursy.Context`

### Testing
- All tests passing, 0 linter issues (golangci-lint clean)
- No performance regressions

## [0.3.3] - 2025-11-24

### Fixed
- **Critical Routing Bug**: Fixed panic in routes with `:param` followed by multiple static segments
  - Routes like `/users/:id/activate` + `/users/:id/deactivate` would panic at line 147
  - Root cause: Common prefix check compared `/deactivate` with `:id` and found no match
  - **Solution**: Implemented httprouter's approach of creating empty placeholder child nodes after param nodes
  - Pattern studied from httprouter's `insertChild` (lines 217-270) and `addRoute` (lines 180-184)
  - Changed files:
    - `internal/radix/tree.go` (lines 118-138): Added special case handling for param node children
    - `internal/radix/tree_param_static_test.go` (new file): 6 comprehensive test cases covering all param+static patterns

### Testing
- All 650+ tests passing with race detector (via WSL2 Gentoo)
- **New test cases** (all passing):
  - `TestTree_ParamWithMultipleStaticChildren` - Original bug case (`/users/:id/activate` + `/users/:id/deactivate`)
  - `TestTree_NestedParams` - Nested params (`/users/:user_id/posts/:post_id/comments`)
  - `TestTree_AlternatingParamStatic` - Alternating pattern (`/a/:b/c/:d/e`)
  - `TestTree_ParamWithLongStaticTail` - Long static tails (`/:a/b/c/d/e/f/g`)
  - `TestTree_ConsecutiveParams` - Consecutive params (`/:a/:b/:c/d`)
  - `TestTree_StaticVsParam` - Static priority over params
- **Coverage**: 88.4% internal/radix, 91.7% overall (maintained high quality)
- **Linter**: 0 issues (golangci-lint clean)

### Performance
- No regressions - routing performance maintained:
  - Static routes: 256 ns/op, 1 alloc/op
  - Parametric routes: 326 ns/op, 1 alloc/op

### Technical Details
- **httprouter Pattern**: When param node has static children, create empty placeholder child (path="", priority=1) and bypass common prefix check
- **Direct Assignment**: Use `n.children = []*node{child}` instead of `addChild()` to allow empty path placeholder
- **Zero-allocation Routing**: Placeholder pattern maintains zero-allocation guarantee for route lookup

## [0.3.2] - 2025-11-19

### Fixed
- **Minimal Dependencies Policy**: Removed SQLite from core dependencies
  - Deleted redundant `plugins_integration_test.go` from root (integration tests already in `plugins/database/`)
  - Core now has ONLY 2 external dependencies: `golang-jwt/jwt` (JWT middleware) and `golang.org/x/time` (RateLimit middleware)
  - Removed ~10 transitive dependencies from core module (dustin/go-humanize, google/uuid, modernc.org/sqlite, etc.)
  - SQLite remains available in `plugins/database` for users who need it

### Changed
- **Coverage**: 91.7% (maintained high quality after cleanup)
- **Tests**: All passing with race detector
- **Performance**: No regressions (256 ns/op static, 326 ns/op parametric)

## [0.3.1] - 2025-11-19

### Fixed
- **Build Issues**: Fixed issues in v0.3.0 cached in proxy.golang.org
  - Removed local path replace directive from go.mod (fixes CI failures)
  - Deleted broken `examples/09-rest-api-with-db/main.go` (syntax errors)
  - Applied code formatting with gofmt to all files
  - Cleaned up go.mod dependencies

### Note
v0.3.1 is a patch release fixing deployment issues in v0.3.0. Use v0.3.2 for the cleanest version.

## [0.3.0] - 2025-11-19

### Added

#### Real-Time Communications (plugins/stream)
- **Stream Library Integration**: Official `plugins/stream` for SSE and WebSocket support
  - `SSEHub[T]` middleware for type-safe Server-Sent Events broadcasting
  - `WebSocketHub` middleware for WebSocket connection management
  - Context helpers: `stream.SSEUpgrade()`, `stream.WebSocketUpgrade()`
  - Type-safe helpers: `stream.GetSSEHub[T]()`, `stream.GetWebSocketHub()`
  - Integration with `github.com/coregx/stream` v0.1.0 (314 tests, 84.3% coverage)
  - **83.3% test coverage** (13 tests, 700+ lines)

#### Database Integration (plugins/database)
- **Database Plugin**: Official `plugins/database` for database/sql integration
  - `Middleware()` for injecting database into request context
  - `TxMiddleware()` for automatic transaction management
  - Context helper: `c.DB()` for convenient database access
  - Enhanced helpers: `MustGetDB()`, `GetDBOrError()`, `MustGetTx()`, `GetTxOrError()`
  - dbcontext pattern with 3 approaches (production-ready + prototyping + custom)
  - Repository pattern integration examples
  - Transaction support: `BeginTx()`, `Commit()`, `Rollback()`, `WithTx()`
  - Pure Go SQLite support (modernc.org/sqlite, no CGO)
  - Works with any database/sql driver (PostgreSQL, MySQL, SQLite, SQL Server)
  - **89.7% test coverage** (17 tests including CRUD integration test)

#### Production Boilerplate (examples/10-production-boilerplate)
- **Complete DDD Example**: Domain-Driven Design production reference implementation
  - Domain-Driven Design with Rich Models (User entity with business logic)
  - Clean Architecture: domain/application/infrastructure/interfaces layers
  - Value Objects: Email, Password, Role, Status (enforcing invariants)
  - User management module:
    - Registration with password hashing (bcrypt)
    - JWT authentication (login, token refresh)
    - Profile management (get, update, delete)
    - Role-based authorization (user/admin)
  - Real-time features:
    - Server-Sent Events for notifications
    - WebSocket chat (with join/leave messages)
    - Multi-client broadcasting
  - Database:
    - SQLite with migrations
    - Transaction support
    - Repository pattern
  - Infrastructure:
    - Docker support (Dockerfile + docker-compose.yml)
    - Graceful shutdown (signal handling)
    - Structured logging (log/slog)
    - RFC 9457 error responses
  - Testing:
    - **36 comprehensive tests** (1,766 lines)
    - **60.6% test coverage**
    - Unit tests for all layers
    - Integration tests for API endpoints
  - **Complete README** (14.8KB, API documentation, setup instructions)

#### Examples
- **SSE Notifications**: `examples/07-sse-notifications` - Real-time server push
  - Multi-client notification hub
  - POST endpoint to broadcast notifications
  - Complete working example
- **WebSocket Chat**: `examples/08-websocket-chat` - Bidirectional communication
  - Real-time chat server with broadcasting
  - HTML/CSS/JS web client included
  - Join/leave notifications
  - Username support
- **Database CRUD**: `examples/09-rest-api-with-db` - Database integration
  - Complete REST API with SQLite
  - CRUD operations (Create, Read, Update, Delete)
  - Transaction examples
  - Error handling with RFC 9457
- **Examples Navigation**: `examples/README.md` with learning path
  - 10 total examples (from basic to production)
  - Progressive learning path (Beginner → Intermediate → Advanced)
  - Quick navigation table
  - Common patterns reference

#### Context Methods
- **Plugin Integration Methods** in Context:
  - `c.DB()` - Access database connection (requires plugins/database)
  - `c.SSE()` stub method - Returns ErrStreamNotImported if plugin not used
  - `c.WebSocket()` stub method - Returns ErrStreamNotImported if plugin not used
  - New error: `ErrStreamNotImported` for clear error messages
  - **4 integration tests** in `context_integration_test.go`

### Changed
- **Coverage**: Increased from 88.9% to **93.1% overall** (+4.2%)
  - Core: 93.1% (maintained high quality)
  - plugins/database: 89.7% (17 tests)
  - plugins/stream: 83.3% (13 tests)
  - examples/10-production-boilerplate: 60.6% (36 tests)
- **Test Count**: Added **70+ tests** across new features
  - Database: 17 tests
  - Stream plugin: 13 tests
  - Production boilerplate: 36 tests
  - Integration: 4 tests
  - **Total: 650+ tests** across all packages
- **Dependencies**: Added `github.com/coregx/stream` as ecosystem dependency
  - Core routing: Still ZERO dependencies (stdlib only)
  - Stream plugin: Depends on github.com/coregx/stream v0.1.0
  - Database plugin: Zero external dependencies (database/sql only)

### Ecosystem
- **stream v0.1.0 Released**: Companion library for real-time communications
  - **SSE**: 92.3% coverage, 61 tests, RFC text/event-stream compliant
  - **WebSocket**: 84.3% coverage, 253 tests, RFC 6455 compliant
  - Zero external dependencies (pure stdlib)
  - High performance: 11 μs/op (10 WS clients), 8 μs/op (10 SSE clients)
  - Production-ready with comprehensive documentation

### Documentation
- **README.md**: Updated with v0.3.0 features
  - New "Plugin Integration Methods" section
  - Real-time communications examples
  - Database integration patterns
  - Updated version badges (v0.3.0, 93.1% coverage)
  - Updated roadmap with v0.3.0 completion
- **Plugin Documentation**:
  - `plugins/database/README.md` - Complete database integration guide (558 lines)
  - `plugins/stream/README.md` - Complete stream integration guide (373 lines)
  - dbcontext pattern with 3 approaches
  - Repository pattern integration
  - Best practices and examples
- **Examples Documentation**:
  - `examples/README.md` - Navigation guide with learning path (121 lines)
  - `examples/10-production-boilerplate/README.md` - Production guide (14.8KB)
  - Progressive learning path (Beginner → Intermediate → Advanced)

### Performance
- **Maintained Routing Performance**: 256 ns/op (static), 326 ns/op (parametric)
- **Real-time Performance** (via stream v0.1.0):
  - SSE Hub broadcast (10 clients): 8 μs/op
  - WebSocket Hub broadcast (10 clients): 11 μs/op
- All benchmarks validated and documented
- No performance regressions

### Testing
- **Total Tests**: 650+ across all packages (up from ~580)
- **Coverage**:
  - Core: 93.1% (maintained high quality)
  - Database plugin: 89.7%
  - Stream plugin: 83.3%
  - Production boilerplate: 60.6%
- Comprehensive integration tests for all new features
- Production boilerplate demonstrates testing best practices (1,766 lines of tests)

### Contributors
- Enhanced by Claude (fursy-senior-architect agent)

## [0.2.0] - 2025-11-18

### Added

**Validator Plugin**
- New `plugins/validator` package with go-playground/validator/v10 integration
- Automatic request validation with 100+ validation tags
- RFC 9457 Problem Details error conversion
- 40+ default error messages for common validation tags
- Custom error messages support
- 94.3% test coverage

**Documentation Enhancements**
- **Middleware Section** in README.md (288 lines)
  - All 8 built-in middleware documented with examples
  - Configuration options for each middleware
  - Comparison table vs Gin/Echo/Fiber
  - OPUS visibility fix - all middleware now discoverable
- **Automatic Validation Section** in README.md
  - Complete guide to request validation
  - Type-safe Box[Req, Res] validation examples
  - RFC 9457 error responses
  - Comparison with other routers
- **Content Negotiation Section** in README.md
  - RFC 9110 compliant content negotiation
  - AI agent support (text/markdown)
  - Q-value priority examples
  - Multi-format response examples
- **Observability Section** in README.md
  - OpenTelemetry integration guide
  - Distributed tracing with Jaeger
  - Metrics collection with Prometheus
  - Custom spans examples
- **llms.md** - Complete guide for AI agents (1,716 lines)
  - Project architecture and structure
  - Development standards (encoding/json/v2, log/slog, minimal deps)
  - Testing requirements and git workflow
  - All 8 middleware documented
  - Common gotchas with fixes
  - Contributing guidelines

**Examples** (11 Total)
- **Basic Examples**
  - `01-hello-world` - Minimal fursy application (<30 lines)
  - `02-rest-api-crud` - Complete CRUD API (385 lines)
- **Advanced Examples**
  - `04-content-negotiation` - Multi-format responses (1,507 lines)
    - Accepts(), AcceptsAny(), Markdown() methods
    - Q-value priority handling
    - AI agent friendly responses
  - `05-middleware` - All middleware + custom patterns (1,512 lines)
    - All 8 built-in middleware demonstrated
    - 8 custom middleware patterns
    - Production-ready configurations
  - `06-opentelemetry` - Distributed tracing (1,270 lines)
    - OTLP/HTTP integration with Jaeger
    - Custom spans for DB queries and external calls
    - Docker Compose for Jaeger + Prometheus
    - 7 endpoints demonstrating tracing patterns
- **Validation Examples** (6 examples in validation/ directory)
  - `validation/01-basic` - Simple validation demo
  - `validation/02-rest-api-crud` - Full CRUD with validator
  - `validation/03-custom-validator` - Custom validation functions
  - `validation/04-nested-structs` - Nested struct validation
  - `validation/05-custom-messages` - Custom error messages
  - `validation/06-production` - Production-ready setup
- **Examples Index**
  - `examples/README.md` - Navigation guide (602 lines)
  - Progressive learning path (Beginner → Intermediate → Advanced)
  - Total learning time: ~3.5 hours

### Improvements

**Developer Experience**
- Progressive learning path from basic to advanced (11 examples)
- Complete navigation guide in examples/README.md
- AI agent friendly documentation (llms.md)
- All middleware now visible in README (OPUS discoverability fix)

**Statistics**
- 7,000+ lines of documentation added
- 5,000+ lines of example code
- 11 complete working examples
- 3 new plugins documented (Validator, OpenTelemetry, Metrics)

### Documentation

**Updated Files**
- README.md - Added 4 major sections (Middleware, Validation, Content Negotiation, Observability)
- llms.md - Created comprehensive AI agent guide
- examples/README.md - Created examples navigation index

**Coverage**
- All 8 middleware now documented
- All public APIs documented with examples
- Production patterns demonstrated in examples

## [0.1.0] - 2025-11-16

### Added

**Core HTTP Router**
- High-performance HTTP router with radix tree algorithm
- Support for three route types:
  - Static routes: `/users`
  - Named parameters: `/users/:id`
  - Wildcard routes: `/files/*path`
- All standard HTTP methods: GET, POST, PUT, DELETE, PATCH, HEAD, OPTIONS
- Generic `Handle(method, path, handler)` for custom methods

**Context API**
- Context-based request/response handling
- URL parameter extraction: `Param(key)`
- Query parameter helpers: `Query()`, `QueryDefault()`, `QueryValues()`
- Form parameter helpers: `Form()`, `FormDefault()`, `PostForm()`
- Data storage for middleware: `Get()`, `Set()`, `GetString()`, `GetInt()`, `GetBool()`

**Response Helpers**
- Explicit methods (full control):
  - `String(code, text)` - Text responses
  - `JSON(code, data)` - JSON serialization (uses `encoding/json/v2`)
  - `JSONIndent(code, data, indent)` - Pretty JSON
  - `XML(code, data)` - XML serialization
  - `NoContent(code)` - Empty responses
  - `Redirect(code, url)` - HTTP redirects (301, 302, 307, 308)
  - `Blob(code, contentType, data)` - Binary responses
  - `Stream(code, contentType, reader)` - Streaming responses
  - `Error(status, problem)` - RFC 9457 Problem Details responses
- Convenience methods (REST best practices):
  - `OK(obj)` - 200 OK JSON response
  - `Created(obj)` - 201 Created (POST best practice)
  - `Accepted(obj)` - 202 Accepted (async operations)
  - `NoContentSuccess()` - 204 No Content (DELETE best practice)
  - `Text(s)` - 200 OK plain text response

**HTTP Headers**
- `SetHeader(key, value)` - Set response headers
- `GetHeader(key)` - Get request headers

**Middleware**
- Middleware pipeline with `Next()` and `Abort()` pattern
- Pre-allocated handlers buffer (capacity 16)
- Route groups with nested middleware inheritance
- JWT Authentication middleware (94.2% coverage)
- Rate Limiting middleware (94.4% coverage, token bucket algorithm)
- Security Headers middleware (100% coverage, OWASP 2025 compliant)
- Circuit Breaker middleware (95.5% coverage, zero dependencies)
- Recovery middleware (panic recovery)
- Logger middleware (structured logging with `log/slog`)
- CORS middleware (Cross-Origin Resource Sharing)

**Performance Optimizations**
- Context pooling with `sync.Pool` - 1 alloc/op
- Radix tree routing: 256 ns/op static, 326 ns/op parametric
- Zero-allocation parameter extraction
- Pre-allocated buffers (params: 8, handlers: 16)
- Memory leak prevention (max capacity limits: 32/64)
- Efficient memory usage (~10M req/s throughput)

**Error Handling**
- **RFC 9457 Problem Details** - Standardized error responses
- Automatic 404 Not Found for unregistered routes
- Automatic 405 Method Not Allowed (configurable)
- Error propagation from handlers
- Predefined errors: `ErrInvalidRedirectCode`
- Helper functions: `BadRequest()`, `Unauthorized()`, `Forbidden()`, `NotFound()`, etc.

**Production Features**
- **Graceful Shutdown** - Connection draining, signal handling (SIGTERM, SIGINT)
- **Circuit Breaker** - Failure threshold, auto-recovery, zero dependencies
- **Rate Limiting** - Token bucket, per-IP/per-user, configurable limits
- **Security Headers** - CSP, HSTS, X-Frame-Options, X-Content-Type-Options
- **JWT Authentication** - Token validation, claims extraction, secure defaults

**Testing & Quality**
- Comprehensive test suite: 100+ test functions, 300+ test cases
- **91.7% overall test coverage** (exceeded Phase 2 target of 88%)
- Race condition testing with `-race` flag (all tests pass)
- Benchmark suite with 19 benchmarks
- Memory allocation tracking (1 alloc/op routing hot path)
- golangci-lint configuration with 34+ enabled linters
- Pre-release check script (`scripts/pre-release-check.sh`)
- Cross-platform testing (Linux, macOS, Windows)

**Documentation**
- Complete package documentation with examples
- godoc comments on all exported types and functions
- README.md with quick start guide
- CHANGELOG.md (this file)
- CONTRIBUTING.md - Development workflow and git-flow
- RELEASE_GUIDE.md - Release process documentation
- SECURITY.md - Security policy and best practices
- PERFORMANCE.md - Detailed benchmark results and optimization guide
- ROADMAP.md - Project roadmap and version strategy
- Example code for all major features

### Performance

**Benchmarks** (on Intel Core i7-1255U, 12th Gen):
- Static routes: **256 ns/op**, 1 alloc/op, ~10.5M ops/s
- Parametric routes: **326 ns/op**, 1 alloc/op, ~7.2M ops/s
- Multiple params: **344 ns/op**, 1 alloc/op, ~6.3M ops/s
- Deep nesting (4 params): **561 ns/op**, 1 alloc/op, ~4.0M ops/s
- Wildcard routes: **539 ns/op**, 1 alloc/op, ~7.8M ops/s
- Context.Param(): **3.7 ns/op**, 0 allocs/op
- Context.Query(): **21.8 ns/op**, 0 allocs/op
- Middleware chain: **1805 ns/op**, 11 allocs/op, ~1.7M ops/s

**Coverage**:
- Overall: **91.7%** (exceeded Phase 1 target of 85%)
- Security middleware: 94-100%
- Circuit breaker: 95.5%
- JWT authentication: 94.2%
- Rate limiting: 94.4%

See [PERFORMANCE.md](PERFORMANCE.md) for detailed results.

### Technical Details

**Dependencies**:
- **Minimal external dependencies** - Core routing: stdlib only
- **Middleware dependencies**: JWT (`golang-jwt/jwt/v5`), Rate Limiting (`golang.org/x/time`)
- Go 1.25+ required (uses generics and modern features)
- Uses standard library v2: `encoding/json/v2`, `log/slog`
- Standard library: `net/http`, `encoding/xml`, `sync`, `time`
- Plugins (optional) may have additional dependencies

**Architecture**:
- Clean separation: public API (fursy) wraps internal implementation (internal/radix)
- Radix tree routing algorithm (based on httprouter design)
- Context pooling pattern for performance
- Interface-based design for extensibility

### Breaking Changes

- Initial release, no breaking changes
- API is production-ready but may evolve in 0.x versions
- v1.0.0 will guarantee API stability (planned Q3 2026)

### Notes

This release represents **Phase 0-3 completion**:
- **Phase 0**: Project setup, CI/CD, documentation infrastructure
- **Phase 1**: Foundation - Radix tree routing, basic middleware, route groups
- **Phase 2**: API Excellence - RFC 9457, improved error handling
- **Phase 3**: Production Features - Auth, rate limiting, circuit breaker, pooling

**Next Steps** (v0.2.0+):
- Additional middleware (Database, Cache)
- Documentation website (fursy.coregx.dev)
- Migration guides from popular frameworks
- Community building and feedback

**Version Strategy**:
- **0.y.0** - New features (e.g., v0.2.0, v0.3.0)
- **0.y.z** - Bug fixes, hotfixes
- **v1.0.0** - Long-term API stability (Q3 2026, after 6-12 months production validation)

### Credits

This is the first production-ready release of FURSY. All core features are complete:
- ✅ Generic type-safe handlers with `Box[Req, Res]`
- ✅ Middleware pipeline system with Next/Abort pattern
- ✅ RFC 9457 Problem Details for standardized errors
- ✅ OpenAPI 3.1 specification generation (built-in)
- ✅ Route groups with nested middleware inheritance
- ✅ High-performance routing (256-326 ns/op, 1 alloc/op)
- ✅ Production features (JWT, Rate Limiting, Circuit Breaker, Security Headers)
- ✅ Convenience methods for REST best practices
- ✅ 91.7% test coverage

See [ROADMAP.md](ROADMAP.md) for future ecosystem features (v0.2.0+).

---

## [Unreleased]

### Planned for Future Releases (Phase 4: Ecosystem)

**v0.2.0+ (Feature Releases)** - As features are ready:
- Database middleware (PostgreSQL, MySQL, SQLite)
- Cache middleware (Redis, Memcached)
- Additional plugins and integrations
- Community-requested features

**v1.0.0 LTS** - After 6-12+ months of production usage:
- API stability guarantees
- Long-term support (3+ years)
- Enterprise-grade reliability
- No breaking changes in v1.x.x

See [ROADMAP.md](ROADMAP.md) for detailed plans and timelines.

---

[0.4.0]: https://github.com/coregx/fursy/releases/tag/v0.4.0
[0.3.4]: https://github.com/coregx/fursy/releases/tag/v0.3.4
[0.3.3]: https://github.com/coregx/fursy/releases/tag/v0.3.3
[0.3.2]: https://github.com/coregx/fursy/releases/tag/v0.3.2
[0.3.1]: https://github.com/coregx/fursy/releases/tag/v0.3.1
[0.3.0]: https://github.com/coregx/fursy/releases/tag/v0.3.0
[0.2.0]: https://github.com/coregx/fursy/releases/tag/v0.2.0
[0.1.0]: https://github.com/coregx/fursy/releases/tag/v0.1.0
