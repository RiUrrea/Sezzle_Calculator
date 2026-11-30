# Sezzle take-home: full-stack calculator

## Goal
Calculator app: React (TypeScript) frontend consuming a Go REST microservice.
Operations: add, subtract, multiply, divide, plus power, square root, percentage.
Priorities: correctness, clarity, maintainability, tests. Time budget 2-4 hours.

## Structure
- backend/  Go service, standard library only unless a dependency is clearly justified
- frontend/ React + TypeScript (Vite), tests with Vitest + Testing Library
- docs/ai-sessions/ exported AI transcripts

## How we work (AI-assisted TDD)
- The developer writes all production code (Go domain and handlers, React components and API client).
- The AI's role: challenge designs, write tests from the developer's spec, explain Go/TypeScript concepts, review code, and generate boilerplate (scaffolding, Docker, CI, README drafts).
- Never write or modify production code unless explicitly asked. When the developer is stuck, give hints or explain the concept before offering a solution.
- Tests must not be weakened to make them pass.
- Do not commit or push; the developer reviews and commits every change.

## Conventions
- Idiomatic Go: small packages, explicit error handling, table-driven tests
- Domain logic separated from HTTP so it can be tested on its own
- Errors returned as JSON with a stable error code

## Design decisions

### Backend layout
- `cmd/server` (main.go: wiring, config, server lifecycle), `internal/calculator` (domain, no HTTP knowledge), `internal/api` (handlers, error mapping).
- Standard library only; `net/http` with Go 1.22+ method/path routing, no frameworks.
- No DI container and no speculative interfaces; dependencies are wired by hand in main.go.

### Endpoints
- `POST /api/v1/calculate`: request `{"operation": "divide", "operands": [10, 2]}`, response `{"operation": "divide", "operands": [10, 2], "result": 5}`.
- `GET /api/v1/operations`: lists supported operations with their arity, so the frontend doesn't hardcode them.
- `GET /healthz`: health check (Docker).
- Catch-all route on `/` handles everything the three routes don't (a catch-all disables the mux's built-in 405, so it must do this itself):
  - Known path, wrong method -> JSON 405 with an `Allow` header listing the allowed methods.
  - Unknown path -> JSON 404.
  - Known paths and their allowed methods come from a small map in `internal/api`, so every error response uses the same JSON envelope.

### Operations
- Single registry (name -> arity + function) is the source of truth for both `/operations` and operand-count validation.
- Fixed arity: all operations are binary except `sqrt` (unary).
- Operand order:
  - `subtract`: [minuend, subtrahend]
  - `divide`: [dividend, divisor]
  - `power`: [base, exponent]
  - `percentage`: [a, b] -> a percent of b = `a * b / 100` (e.g. [15, 200] = 30); no division by an operand.
    - Formula chosen over `a / 100 * b` because it gives cleaner results for normal inputs ([33, 90] = 29.7 instead of 29.700000000000003).
    - Trade-off: the intermediate product can overflow for extreme values even when the true result fits ([1e308, 10] -> `result_out_of_range` although 1e307 is representable). Accepted and documented.
- Order of checks in `Calculate`: unknown operation -> operand count -> invalid (non-finite) operand -> operation-specific math errors (division by zero, negative sqrt) -> central result check.

### Number precision
- `float64` with IEEE-754 semantics (e.g. 0.1 + 0.2 = 0.30000000000000004); display rounding is a frontend concern.
- Inputs are validated before computing: any NaN or ±Inf operand -> 400 `invalid_operand` (`ErrInvalidOperand`). Checking only the result is not enough, because a non-finite input can produce a finite result (e.g. divide [1, Inf] = 0, power [1, NaN] = 1). JSON cannot carry these values, but the domain does not rely on the HTTP layer for that.
- One central check after every operation rejects non-finite results (also needed because `encoding/json` cannot marshal NaN/Inf):
  - ±Inf -> 422 `result_out_of_range`
  - NaN -> 422 `undefined_result`
- Negative zero results are normalized to +0 in the central result check (`encoding/json` would otherwise emit `"result": -0`).
- No decimals: Go has no built-in decimal type, `math/big` lacks clean sqrt/power, and a decimal library is a dependency not justified here. README explains this.

### Errors
- Envelope: `{"error": {"code": "<code>", "message": "..."}}`. Codes are named constants and part of the public API; tests assert on the code, not just the status.
- Domain exports sentinel errors (checked with `errors.Is`); `internal/api` holds a single error -> (HTTP status, code) mapping table. The domain never knows HTTP status codes.
- Domain error messages (`err.Error()`, including wrapped context like operand indexes) are NOT user-facing: they are for logs and debugging. `internal/api` maps each sentinel to its own error code and user-facing message, and never passes `err.Error()` to the client.
- 400: malformed request (invalid JSON, unknown fields, trailing data, unknown operation, wrong number of operands, non-finite operand).
- 413: body exceeds the limit (`http.MaxBytesReader`).
- 422: valid request, mathematically undefined (division by zero, negative sqrt, non-finite result).
- 404: unknown route (JSON, via catch-all).
- 405: known route, wrong method (JSON, via catch-all, with `Allow` header).
- 500: `internal_error`, no internal details leaked.
- Strict decoding: `DisallowUnknownFields()` and reject trailing data after the JSON object.

### Testability
- Domain: pure functions, table-driven tests, no HTTP.
- API: a constructor returns an `http.Handler` with routes registered; tests use `httptest.NewRecorder()` with the real calculator (no mocks needed).

### Operational
- `http.Server` with timeouts (at least `ReadHeaderTimeout`), graceful shutdown on SIGINT/SIGTERM via `Shutdown(ctx)`.
- Structured logging with `log/slog` (request logging middleware: method, path, status, duration).
- `PORT` read from env with a default.
- No CORS: Vite dev proxy in development, nginx same-origin proxy for `/api` in Docker.

## Status
- [ ] Backend
- [ ] Frontend
- [ ] Docker, README, PROMPTS.md