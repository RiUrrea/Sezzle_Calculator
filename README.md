# Sezzle Calculator

A full-stack calculator: a React + TypeScript frontend that calls a Go REST microservice. The backend does all the arithmetic. The frontend validates input, calls the API and displays the result or error.

## Operations

| Operation | Operands | Result |
|---|---|---|
| `add` | `[a, b]` | a + b |
| `subtract` | `[minuend, subtrahend]` | minuend − subtrahend |
| `multiply` | `[a, b]` | a × b |
| `divide` | `[dividend, divisor]` | dividend ÷ divisor |
| `power` | `[base, exponent]` | base ^ exponent |
| `sqrt` | `[x]` | √x |
| `percentage` | `[a, b]` | a percent of b = `a * b / 100` (e.g. `[15, 200]` → 30) |

## Architecture

```
browser ──> nginx (Docker) or Vite dev server
              ├─ /        static React app
              └─ /api/*   reverse proxy ──> Go service :8080
```

The frontend and the API share an origin through the proxy, so there is no CORS.

**Backend (`backend/`)**: Go, standard library only.
- `cmd/server`: wiring, `PORT` config (default `8080`), timeouts, graceful shutdown on SIGINT/SIGTERM, JSON logs via `log/slog`.
- `internal/calculator`: the domain. An operation registry (name → arity + function), sentinel errors and checks for non-finite numbers. It knows nothing about HTTP.
- `internal/api`: the handlers.
  - Strict JSON decoding and a single table mapping domain errors to an HTTP status, error code and message.
  - A JSON catch-all for 404/405, request logging and panic recovery.

**Frontend (`frontend/`)**: Vite, React and TypeScript, plain CSS.
- `src/api/client.ts`: a typed client.
  - 2xx bodies are checked with hand-written type guards.
  - Every failure is thrown as an `ApiError` of kind `backend`, `network` or `unexpected`.
- `src/components/Calculator.tsx`: the form, built from `GET /operations`, with one input per operand.
- `src/lib/`: pure helpers: `parseOperand`, `formatResult` and `operationLabels`.

## Running

### With Docker (recommended)

```sh
docker compose up --build
```

Then open **http://localhost:3000**.

The backend isn't published to the host; it is reachable only through nginx's `/api` proxy. The frontend starts once the backend's `/healthz` healthcheck passes. Stop with `docker compose down`.

### Locally

Requires Go 1.27+ and a current Node.js LTS.

```sh
# Terminal 1: API on :8080 (PORT overrides it)
cd backend
go run ./cmd/server

# Terminal 2: Vite dev server on http://localhost:5173, proxies /api to :8080
cd frontend
npm ci
npm run dev
```

If the backend runs elsewhere, set `API_PROXY_TARGET` (e.g. `API_PROXY_TARGET=http://localhost:9000 npm run dev`).

## API reference

Base path: `/api/v1`. All responses, errors included, are JSON. The examples hit the backend directly on `:8080`. Through Docker, use `http://localhost:3000/api/v1/...` instead (`/healthz` isn't proxied).

| Method | Path | Purpose |
|---|---|---|
| `POST` | `/api/v1/calculate` | Apply an operation |
| `GET` | `/api/v1/operations` | List operations and their arity |
| `GET` | `/healthz` | Health check → `{"status":"ok"}` |

### List operations

```sh
curl http://localhost:8080/api/v1/operations
```
```json
{"operations":[{"name":"add","arity":2},{"name":"subtract","arity":2},{"name":"multiply","arity":2},{"name":"divide","arity":2},{"name":"power","arity":2},{"name":"sqrt","arity":1},{"name":"percentage","arity":2}]}
```

### Calculate

```sh
curl -X POST http://localhost:8080/api/v1/calculate \
  -H 'Content-Type: application/json' \
  -d '{"operation": "divide", "operands": [10, 4]}'
```
```json
{"operation":"divide","operands":[10,4],"result":2.5}
```

More examples (`200 OK`):

| Request body | `result` |
|---|---|
| `{"operation":"add","operands":[2,3]}` | `5` |
| `{"operation":"subtract","operands":[10,4]}` | `6` |
| `{"operation":"multiply","operands":[6,7]}` | `42` |
| `{"operation":"power","operands":[2,10]}` | `1024` |
| `{"operation":"sqrt","operands":[16]}` | `4` |
| `{"operation":"percentage","operands":[15,200]}` | `30` |
| `{"operation":"add","operands":[0.1,0.2]}` | `0.30000000000000004` (raw float64; the UI shows `0.3`) |

### Errors

Every error uses the same envelope:

```json
{"error":{"code":"division_by_zero","message":"The divisor cannot be zero."}}
```

`code` is a stable, public identifier for clients to branch on. `message` is written for end users, and the UI shows it as-is. Internal error details are logged, never returned.

```sh
curl -i -X POST http://localhost:8080/api/v1/calculate \
  -H 'Content-Type: application/json' \
  -d '{"operation": "divide", "operands": [1, 0]}'
# HTTP/1.1 422 Unprocessable Entity
# {"error":{"code":"division_by_zero","message":"The divisor cannot be zero."}}
```

| Status | `code` | Example request |
|---|---|---|
| 400 | `invalid_json` | `{"operation":"add","operands":[1,"2"]}`, unknown fields, trailing data, missing fields or `null` operands |
| 400 | `unknown_operation` | `{"operation":"modulo","operands":[5,2]}` |
| 400 | `invalid_operand_count` | `{"operation":"sqrt","operands":[4,2]}` |
| 400 | `invalid_operand` | a NaN/±Inf operand (rejected by the domain; plain JSON cannot carry one) |
| 413 | `request_too_large` | body over 16 KiB |
| 422 | `division_by_zero` | `{"operation":"divide","operands":[1,0]}` |
| 422 | `negative_sqrt` | `{"operation":"sqrt","operands":[-4]}` |
| 422 | `result_out_of_range` | `{"operation":"power","operands":[10,400]}` (overflows to ±Inf) |
| 422 | `undefined_result` | `{"operation":"power","operands":[-8,0.5]}` (NaN) |
| 404 | `not_found` | `GET /api/v1/nope` |
| 405 | `method_not_allowed` | `GET /api/v1/calculate` (response carries `Allow: POST`) |
| 500 | `internal_error` | unexpected failure or panic; no details leaked |

```sh
# 413: a 20 KB body
head -c 20000 /dev/zero | tr '\0' ' ' | curl -X POST http://localhost:8080/api/v1/calculate \
  -H 'Content-Type: application/json' --data-binary @-

# 405 with Allow header
curl -i http://localhost:8080/api/v1/calculate
```

## Tests and coverage

```sh
(cd backend  && go test -race ./...)            # -race needs cgo; drop it if there's no C compiler
(cd frontend && npm test)                       # Vitest
(cd frontend && npm run lint && npm run build)  # oxlint; tsc -b also type-checks the tests
```

Current numbers, coverage commands and how to open the HTML reports are in **[COVERAGE.md](COVERAGE.md)**.

CI (`.github/workflows/ci.yml`) runs on every push and pull request:
- **Backend:** gofmt check, `go vet`, `go test -race` with coverage.
- **Frontend:** `npm ci`, oxlint, Vitest with coverage, build.

How the code is tested:
- **Backend:** domain logic is tested table-driven without HTTP. The API is tested through `httptest` with the real calculator, no mocks.
- **Frontend:** the API client is tested with a mocked `fetch`, and components with the client module mocked. The pure helpers are unit-tested.

## Design decisions and trade-offs

- **Standard library only (Go).** `net/http` with Go 1.22+ method/path patterns covers routing, `encoding/json` covers decoding and `log/slog` covers logging. No framework or dependency is needed for three routes.
- **One `/calculate` endpoint plus `/operations`, both driven by a registry.**
  - A single registry (name → arity + function) is the source of truth for operand-count validation and for `GET /operations`.
  - The UI builds its form from that list, so adding an operation is one registry entry, with no new route or hardcoded frontend list.
  - The frontend keeps only display labels and falls back to generic ones for unknown operations.
- **400 vs 413 vs 422.**
  - **400**: the request is malformed: bad JSON, unknown fields, trailing data, unknown operation, wrong operand count, non-finite operand.
  - **413**: the body exceeds the limit (`http.MaxBytesReader`, 16 KiB).
  - **422**: the request is well-formed but the math is undefined or can't be represented: division by zero, square root of a negative, overflow, NaN.
  - The domain returns sentinel errors and knows nothing about HTTP. One table in `internal/api` maps each to a status, code and message.
- **float64 with non-finite checks; display rounding to 15 significant digits.**
  - Plain IEEE-754 `float64` throughout. Go has no built-in decimal type, `math/big` lacks clean sqrt/power, and a decimal library wasn't justified.
  - NaN/±Inf **operands** are rejected before computing, because a non-finite input can produce a finite result (`divide [1, Inf] = 0`).
  - A central **result** check rejects ±Inf (`result_out_of_range`) and NaN (`undefined_result`), since `encoding/json` can't encode them, and turns `-0` into `0`.
  - The API returns the raw value. The UI shows `Number(x.toPrecision(15))` (0.30000000000000004 → 0.3), with the raw value in a tooltip.
  - If rounding would overflow to Infinity, the exact value is shown instead.
  - Trade-off: integers above 15 digits display rounded (9007199254740993 → 9007199254740990).
- **Stale responses ignored with a request counter, not `AbortSignal`.**
  - Each submit takes an id from a `useRef` counter. Any input or operation change bumps the counter, re-enables submit and clears the old result.
  - A response whose id is no longer current is dropped. This is simpler than wiring abort through the client, and it covers any late response.
  - Trade-off: superseded requests still run to completion on the server, which is harmless for a stateless calculation.
- **Arity validated as an integer ≥ 1, with no upper limit.**
  - The client's type guard rejects a negative, fractional or zero `arity`, because `Array(n)` would throw or render a form with no inputs.
  - There's no upper limit because the backend is our own, trusted service. A limit would be an arbitrary number to keep in sync with the registry.
- **Other choices:**
  - Inputs are `type="text"` with `inputMode="decimal"`, so partial input like `1e` isn't hidden. They are parsed strictly: `Infinity`, `NaN`, hex and `12abc` are rejected.
  - The percentage formula `a * b / 100` gives cleaner results than `a / 100 * b` (`[33, 90]` → 29.7), but the intermediate product can overflow for extreme inputs (`[1e308, 10]` → `result_out_of_range`).

## Assumptions

- One operation per request; no expression parsing, chaining, memory or history.
- Operation names are case-sensitive and not trimmed (`"Add"` is unknown).
- Operands are JSON numbers; strings like `"2"` are rejected rather than coerced.
- `percentage [a, b]` means "a percent of b".
- Underflow is accepted: `1e-400` parses as `0` in the UI and is sent as `0`.
- No authentication, rate limiting or persistence: it's a stateless public calculator.
- The frontend and backend are deployed together behind one origin (nginx or the Vite proxy); the API sends no CORS headers.
- The backend is trusted by the frontend: its `/operations` list defines what the UI offers.

## Possible improvements

- **Split `Calculator`:** extract hooks (`useOperations`, `useCalculation`) or a reducer that models the request as a discriminated union.
- **Focus management and loading announcement:**
  - Move focus to the first invalid field on submit, and back to the form after Retry.
  - Announce the loading state in a live region.
- **Stricter types:**
  - Enable `noUncheckedIndexedAccess` in `tsconfig`.
  - Make `ApiError` a discriminated union, so `code` is guaranteed when `kind === 'backend'`.
- **Client hardening:**
  - Add a request timeout (`AbortSignal.timeout`) and an `Accept: application/json` header.
  - Log unexpected responses.
- **UI polish:** a visible "Result" caption, and a secondary style for the Retry button.
- **Encode before `WriteHeader`:** `writeJSON` currently writes the status and then encodes, ignoring the encode error. Marshalling first would turn an encoding failure into a proper 500. Today this can't happen, because results are always finite.

## AI-assisted development

This project was built with AI-assisted TDD. The developer wrote the production code; the AI challenged designs, wrote tests from the spec, reviewed code and generated boilerplate (Docker, CI, docs) and CSS.

- Session transcripts: [`docs/ai-sessions/`](docs/ai-sessions/)
- Prompts used: [PROMPTS.md](PROMPTS.md)
