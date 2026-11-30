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
- The AI may also write the CSS (presentation only): it styles the existing markup and class names, may propose extra classes, but never changes component logic.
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

## Frontend design decisions

### Stack and layout
- Vite + React + TypeScript in `frontend/`; tests with Vitest (jsdom), React Testing Library, user-event, jest-dom; v8 coverage.
- `src/api/`: typed API client, no React. `src/components/`: UI. `src/lib/`: pure helpers (input parsing, result formatting, labels).
- API base path is a single constant (`/api/v1`); no hardcoded URLs scattered in the client.
- Vite dev proxy sends `/api` to the backend; target read from an env variable, default `http://localhost:8080`. No CORS.
- Plain CSS, no UI library.

### API client
- `getOperations()` and `calculate(operation, operands)` return typed results.
- 2xx bodies are validated with small hand-written type guards (no schema library); a body that fails the guard is an unexpected response.
  - An operation's `arity` must be a positive integer (the UI builds one input per operand; `Array(n)` throws for negative/fractional n).
  - `unexpected` errors carry the actual HTTP status (e.g. a malformed 201 reports 201, an empty 204 reports 204).
- Failures throw `ApiError` with three distinct cases:
  - Backend error: response carries the error envelope -> HTTP status + `code` + `message`.
  - Network failure: `fetch` rejects.
  - Unexpected response: a server answered but the body is not the envelope or fails the type guard (e.g. the Vite/nginx proxy's 502/504 HTML when the backend is down).

### Error messages
- The backend `message` is user-facing and the API is the source of truth: the UI shows it as-is, no code -> text mapping.
- The frontend writes its own text only for network failures and unexpected responses.

### Input validation (client-side)
- Inputs are `type="text"` with `inputMode="decimal"` (not `type="number"`, which hides partial input like `"1e"` as `""`).
- Valid operand: trimmed, non-empty, plain decimal with optional sign and exponent, finite. Accepts `.5`, `5.`, `+5`, `-2.5E-4`. Rejects `""`, whitespace, `0x10`, `12abc`, `Infinity`, `NaN` (`JSON.stringify(Infinity)` would send `null`).
- `parseOperand` returns `{ ok: true, value }` or `{ ok: false, error }` with `ParseError` = `empty` | `invalid` | `not_finite` (e.g. `1e400`); each maps to its own field message.
- All fields are validated on submit and all errors shown at once; the API is called only when every operand parses.
- Underflow is accepted: `1e-400` parses as `0` (finite). Documented in the README.
- Math errors (division by zero, negative sqrt, out of range) are left to the backend.

### Result display
- Pure `formatResult(x)`: `Number(x.toPrecision(15))`, no `toLocaleString` (e.g. 0.30000000000000004 -> 0.3).
  - If rounding overflows to Infinity (values near `Number.MAX_VALUE` round up past it), it falls back to the exact value: a finite result is never shown as "Infinity".
  - Trade-off: integers above 15 digits display rounded (9007199254740993 -> 9007199254740990). Documented in the README.
- The raw value is shown in a `title` attribute on the result.

### Operations and labels
- The operation list and arity come from `GET /api/v1/operations`; the number of inputs follows arity.
- A frontend label map gives display names and operand labels (power: Base/Exponent, divide: Dividend/Divisor, percentage: Percent/Of, add/subtract/multiply: a/b, sqrt: a); unknown operations fall back to the raw name and generic labels (`Operand 1`, `Operand 2`, …). Backend unchanged.
  - Generic labels are also used when a known operation arrives with an arity that doesn't match its labels: the input count always follows the API.
  - Lookups use `Object.hasOwn`, so names like `toString` or `constructor` fall back instead of hitting `Object.prototype`. Label arrays are `readonly`.
- The first operation is selected by default. An empty operations list shows "No operations available." instead of a form.

### UI states and accessibility
- `/operations` failure -> error message with a Retry button.
- Changing operation or inputs clears the stale result/error.
- Switching to a unary operation drops the second operand so it is never sent.
- Submit disabled while loading; responses from superseded requests are ignored.
  - Mechanism: a request counter in a `useRef`. Each submit takes a new id; any input or operation change bumps the counter (superseding the in-flight request), re-enables submit and clears the result/error. A response or error whose id no longer matches is dropped. No `AbortSignal`.
  - Inputs stay editable while a request is pending.
- Real `<form onSubmit>` with a `type="submit"` button (Enter submits for free).
- Result in an always-rendered `role="status"` region (`aria-live="polite"`, `aria-label="Result"`); errors use `role="alert"`; field errors via `aria-invalid` + `aria-describedby`; visible focus; responsive layout.
- Element ids are prefixed with React `useId()`, so several instances never collide.
- A non-`ApiError` failure shows a generic message; internal error text is never displayed.

### Styling
- Plain CSS in `src/index.css`, written by the AI (see How we work). Styles the existing class names (`calculator`, `field`, `field-error`, `error`, `result`) and native elements scoped under `.calculator`.
- Color tokens on `:root` with a dark set under `prefers-color-scheme: dark`; contrast checked to WCAG AA (text >= 4.5:1, borders/focus >= 3:1) in both modes.
- 44px minimum touch targets, `:focus-visible` ring, distinct invalid/error/disabled styles, `prefers-reduced-motion` and `forced-colors` support.

### Possible improvements (README, not implemented)
- Split `Calculator` into hooks (`useOperations`, `useCalculation`) or model the request as a discriminated union.
- Focus management: move focus to the first invalid field on submit, and after Retry; announce loading in a live region.
- `noUncheckedIndexedAccess` in tsconfig; `ApiError` as a discriminated union (`code` guaranteed for `backend`).
- Request timeout (`AbortSignal.timeout`), `Accept: application/json` header, logging of unexpected responses.
- A secondary style for the Retry button, and a visible "Result" caption.

### Testing
- API client tested once, with a mocked `fetch` (`vi.stubGlobal` / `vi.spyOn`): request shape, success, the three error cases, malformed JSON.
- Components tested with the API client module mocked (`vi.mock`), so each layer is tested once.
- Pure helpers (parser, formatter, labels) unit-tested directly.
- No extra mocking library.
- Tests that need no DOM (`src/lib`, `src/api`) run in Vitest's `node` environment; component tests use jsdom. Vitest globals are off (explicit imports).
- `npm run build` runs `tsc -b`, which also type-checks the test files (including `expectTypeOf` compile-time checks).

### Code comments
- Doc comments on exported functions, types and components; short inline comments only where a decision isn't obvious (stale-request counter, type guards, 15-digit formatting and its Infinity fallback).

## Status
- [ ] Backend
- [ ] Frontend
- [ ] Docker, README, PROMPTS.md