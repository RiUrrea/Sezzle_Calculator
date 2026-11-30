package api

import (
	"log/slog"
	"net/http"
)

// This file is compiled only during tests. Because it is in package api, it can
// reach unexported identifiers and re-export them to the black-box tests in
// package api_test.

// MapError exposes the error mapping table so every domain sentinel can be
// tested, including ones that cannot be triggered through HTTP (a JSON number
// can never decode to NaN or ±Inf, so ErrInvalidOperand is unreachable) and the
// fallback for unexpected errors.
var MapError = mapError

// WithMiddleware applies the same middleware chain NewHandler uses around next.
// It lets tests inject a handler that panics, which no real route does, while
// still exercising the real middleware order.
func WithMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return (&handler{logger: logger}).withMiddleware(next)
}
