# Test coverage

Measured on 2026-11-30 (commit `532900e` + working tree). CI (`.github/workflows/ci.yml`) runs the same commands on every push and pull request.

## Backend (Go)

Statement coverage, `go test -covermode=atomic`:

| Package | Coverage |
|---|---|
| `internal/calculator` | 100.0% |
| `internal/api` | 98.0% |
| `cmd/server` | 0.0% (no tests, see below) |
| **Total** | **82.6%** |

### Reproduce

```sh
cd backend
go test -race -covermode=atomic -coverprofile=coverage.out ./...
go tool cover -func=coverage.out          # per-function table + total
go tool cover -html=coverage.out          # opens the HTML report in a browser
go tool cover -html=coverage.out -o coverage.html   # or write it to a file
```

`-race` needs cgo (a C compiler, `CGO_ENABLED=1`). Without one, for example on Windows, drop `-race`: the coverage numbers are the same.

### Uncovered

- `cmd/server/main.go`: the wiring, signal handling and graceful shutdown are not unit-tested. They are checked by running the server (the Docker healthcheck).
- `internal/api/handler.go:155`: the error-level log for a 5xx calculation error. `Calculate` only returns mapped sentinels (4xx), so this branch is defensive.
- `internal/api/handler.go:319`: `recoverPanics` re-panicking on `http.ErrAbortHandler` is not tested.

## Frontend (Vitest, v8)

| File | Stmts | Branch | Funcs | Lines |
|---|---|---|---|---|
| `src/App.tsx` | 100 | 100 | 100 | 100 |
| `src/api/client.ts` | 100 | 100 | 100 | 100 |
| `src/components/Calculator.tsx` | 95.78 | 87.03 | 100 | 100 |
| `src/lib/formatResult.ts` | 100 | 100 | 100 | 100 |
| `src/lib/operationLabels.ts` | 100 | 100 | 100 | 100 |
| `src/lib/parseOperand.ts` | 100 | 100 | 100 | 100 |
| **All files** | **97.36** | **92.85** | **100** | **100** |

177 tests in 6 files. Excluded from coverage: test files, `src/test/**` and `src/main.tsx` (the entry point).

### Reproduce

```sh
cd frontend
npm ci
npm run coverage            # text summary in the terminal + HTML report
```

The HTML report is written to `frontend/coverage/index.html`. Open it with `start coverage/index.html` (Windows), `open coverage/index.html` (macOS) or `xdg-open coverage/index.html` (Linux).

The terminal table only lists files below 100%. The HTML report shows every file.

### Uncovered

- `Calculator.tsx`: only defensive guards are uncovered, never statements on the normal path:
  - `:47`, `:55`: the `if (!active) return` checks that drop an operations response after unmount.
  - `:81`: `handleOperationChange` with a name that isn't in the list.
  - `:98`: submitting while a request is pending (the button is disabled).
  - `:169`, `:197`: `?? ''` / `: []` fallbacks for impossible states.
