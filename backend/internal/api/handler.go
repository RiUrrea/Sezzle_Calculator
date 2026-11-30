// Package api exposes the calculator over HTTP as a JSON REST API.
//
// Every response, including errors, 404 and 405, is JSON. Errors use the
// envelope {"error": {"code": "...", "message": "..."}}, where code is one of
// the Code* constants and message is written for end users. Domain error
// messages are logged, never returned to the client.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/RiUrrea/Sezzle_Calculator/backend/internal/calculator"
)

// maxBodyBytes limits request bodies. A valid calculate request is under 100
// bytes; 16 KiB leaves ample room while bounding decoding work.
const maxBodyBytes = 16 << 10

// Error codes returned in the "code" field of error responses.
//
// These values are a public API contract: clients branch on them. Never
// rename or reuse a value; add a new code instead.
const (
	CodeInvalidJSON         = "invalid_json"
	CodeUnknownOperation    = "unknown_operation"
	CodeInvalidOperandCount = "invalid_operand_count"
	CodeInvalidOperand      = "invalid_operand"
	CodeRequestTooLarge     = "request_too_large"
	CodeNotFound            = "not_found"
	CodeMethodNotAllowed    = "method_not_allowed"
	CodeDivisionByZero      = "division_by_zero"
	CodeNegativeSqrt        = "negative_sqrt"
	CodeResultOutOfRange    = "result_out_of_range"
	CodeUndefinedResult     = "undefined_result"
	CodeInternalError       = "internal_error"
)

const (
	invalidRequestMessage = `The request body must be a JSON object like {"operation": "add", "operands": [1, 2]}, with numeric operands.`
	internalErrorMessage  = "An unexpected error occurred."
	healthPath            = "/healthz"
)

type route struct {
	method  string
	path    string
	handler func(*handler, http.ResponseWriter, *http.Request)
}

// routes is the single source of truth for both mux registration and the
// allowed-methods map the catch-all uses to answer 405, so the two cannot
// drift apart.
var routes = []route{
	{http.MethodPost, "/api/v1/calculate", (*handler).calculate},
	{http.MethodGet, "/api/v1/operations", (*handler).operations},
	{http.MethodGet, healthPath, (*handler).health},
}

// calculateRequest uses pointers so missing and null values can be rejected
// instead of silently becoming zero values:
//   - Operation is a pointer because a missing string decodes as "", which
//     would be indistinguishable from an explicit empty name.
//   - Operands needs no outer pointer: missing or null decodes to a nil slice,
//     while [] decodes to a non-nil empty slice.
//   - Operand elements are pointers because encoding/json decodes a null
//     element as 0, turning [1, null] into [1, 0].
type calculateRequest struct {
	Operation *string    `json:"operation"`
	Operands  []*float64 `json:"operands"`
}

type calculateResponse struct {
	Operation string    `json:"operation"`
	Operands  []float64 `json:"operands"`
	Result    float64   `json:"result"`
}

type operationResponse struct {
	Name  string `json:"name"`
	Arity int    `json:"arity"`
}

type operationsResponse struct {
	Operations []operationResponse `json:"operations"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type handler struct {
	logger *slog.Logger
	// allowedMethods maps each known path to its methods; built from routes.
	allowedMethods map[string][]string
}

// NewHandler returns an http.Handler serving:
//
//	POST /api/v1/calculate   apply an operation
//	GET  /api/v1/operations  list supported operations and their arity
//	GET  /healthz            health check
//
// Unknown paths get a JSON 404; known paths with the wrong method get a JSON
// 405 with an Allow header. Requests are logged and panics recovered as a
// JSON 500. The handler holds no mutable state and is safe for concurrent use.
func NewHandler(logger *slog.Logger) http.Handler {
	h := &handler{logger: logger, allowedMethods: make(map[string][]string)}

	mux := http.NewServeMux()
	for _, rt := range routes {
		mux.HandleFunc(rt.method+" "+rt.path, func(w http.ResponseWriter, r *http.Request) { rt.handler(h, w, r) })
		h.allowedMethods[rt.path] = append(h.allowedMethods[rt.path], rt.method)
		// The mux serves HEAD for GET patterns, so Allow must list it too.
		if rt.method == http.MethodGet {
			h.allowedMethods[rt.path] = append(h.allowedMethods[rt.path], http.MethodHead)
		}
	}
	// A catch-all matches every request, which disables the mux's built-in
	// (plain-text) 405, so the catch-all answers both 404 and 405 itself.
	mux.HandleFunc("/", h.notFoundOrMethodNotAllowed)

	return h.withMiddleware(mux)
}

// withMiddleware wraps next with request logging and panic recovery.
// Order matters: logging must be outermost so that a panicking request is
// still logged, with the 500 that recovery wrote. Tests reach this through
// export_test.go to inject a panicking handler.
func (h *handler) withMiddleware(next http.Handler) http.Handler {
	return h.logRequests(h.recoverPanics(next))
}

func (h *handler) calculate(w http.ResponseWriter, r *http.Request) {
	operation, operands, ok := h.decodeCalculateRequest(w, r)
	if !ok {
		return
	}

	result, err := calculator.Calculate(operation, operands)
	if err != nil {
		status, code, message := mapError(err)
		level := slog.LevelInfo
		if status >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		h.logger.Log(r.Context(), level, "calculation rejected", "operation", operation, "code", code, "error", err)
		writeError(w, status, code, message)
		return
	}

	writeJSON(w, http.StatusOK, calculateResponse{Operation: operation, Operands: operands, Result: result})
}

func (h *handler) decodeCalculateRequest(w http.ResponseWriter, r *http.Request) (string, []float64, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var req calculateRequest
	if err := dec.Decode(&req); err != nil {
		h.rejectBody(w, r, err)
		return "", nil, false
	}
	// Decode stops after the first JSON value, so a second Decode must hit EOF
	// to reject trailing data like `{...} {}` or `{...}garbage`. It can also
	// hit the body limit, which rejectBody reports as 413.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("unexpected data after the JSON object")
		}
		h.rejectBody(w, r, err)
		return "", nil, false
	}
	if req.Operation == nil || req.Operands == nil {
		h.rejectBody(w, r, errors.New("operation and operands are required"))
		return "", nil, false
	}

	operands := make([]float64, len(req.Operands))
	for i, v := range req.Operands {
		if v == nil {
			h.rejectBody(w, r, errors.New("operands must not contain null"))
			return "", nil, false
		}
		operands[i] = *v
	}
	return *req.Operation, operands, true
}

// rejectBody answers 413 if err comes from the body limit and 400
// invalid_json otherwise. err is logged, never sent to the client.
func (h *handler) rejectBody(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		h.logger.InfoContext(r.Context(), "request body too large", "limit", tooLarge.Limit)
		writeError(w, http.StatusRequestEntityTooLarge, CodeRequestTooLarge, "The request body is too large.")
		return
	}
	h.logger.InfoContext(r.Context(), "invalid request body", "error", err)
	writeError(w, http.StatusBadRequest, CodeInvalidJSON, invalidRequestMessage)
}

func (h *handler) operations(w http.ResponseWriter, _ *http.Request) {
	ops := calculator.Operations()
	resp := operationsResponse{Operations: make([]operationResponse, len(ops))}
	for i, op := range ops {
		resp.Operations[i] = operationResponse{Name: op.Name, Arity: op.Arity}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handler) notFoundOrMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	if methods, ok := h.allowedMethods[r.URL.Path]; ok {
		w.Header().Set("Allow", strings.Join(methods, ", "))
		writeError(w, http.StatusMethodNotAllowed, CodeMethodNotAllowed, "This method is not allowed for this endpoint.")
		return
	}
	writeError(w, http.StatusNotFound, CodeNotFound, "The requested resource was not found.")
}

// mapError is the single mapping from domain errors to HTTP status, error code
// and user-facing message. Matching uses errors.Is because the domain wraps
// its sentinels with context. Anything unrecognized is a bug and maps to 500.
func mapError(err error) (status int, code, message string) {
	switch {
	case errors.Is(err, calculator.ErrUnknownOperation):
		return http.StatusBadRequest, CodeUnknownOperation, "The operation is not supported. See GET /api/v1/operations."
	case errors.Is(err, calculator.ErrInvalidOperandCount):
		return http.StatusBadRequest, CodeInvalidOperandCount, "Wrong number of operands for this operation."
	case errors.Is(err, calculator.ErrInvalidOperand):
		return http.StatusBadRequest, CodeInvalidOperand, "Operands must be finite numbers."
	case errors.Is(err, calculator.ErrDivisionByZero):
		return http.StatusUnprocessableEntity, CodeDivisionByZero, "The divisor cannot be zero."
	case errors.Is(err, calculator.ErrNegativeSqrt):
		return http.StatusUnprocessableEntity, CodeNegativeSqrt, "Square root requires a non-negative number."
	case errors.Is(err, calculator.ErrResultOutOfRange):
		return http.StatusUnprocessableEntity, CodeResultOutOfRange, "The result is too large to represent."
	case errors.Is(err, calculator.ErrUndefinedResult):
		return http.StatusUnprocessableEntity, CodeUndefinedResult, "The result is not a real number."
	default:
		return http.StatusInternalServerError, CodeInternalError, internalErrorMessage
	}
}

// writeJSON writes body as JSON with the given status. The encode error is
// ignored: the status is already sent, and every response type marshals
// (the domain guarantees finite results, so no NaN or ±Inf).
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: errorDetail{Code: code, Message: message}})
}

// statusRecorder captures the response status for logging. It starts at 200
// because a handler that writes a body without calling WriteHeader gets an
// implicit 200.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (h *handler) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		h.logger.Log(r.Context(), requestLogLevel(r.URL.Path, rec.status), "request",
			"method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start))
	})
}

// requestLogLevel logs server errors at Error and health checks at Debug, so
// Docker's periodic HEALTHCHECK does not flood the logs.
func requestLogLevel(path string, status int) slog.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return slog.LevelError
	case path == healthPath:
		return slog.LevelDebug
	default:
		return slog.LevelInfo
	}
}

func (h *handler) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			// ErrAbortHandler is net/http's deliberate signal to abort the
			// response, not a bug: let the server handle it.
			if v == http.ErrAbortHandler {
				panic(v)
			}
			h.logger.ErrorContext(r.Context(), "panic recovered", "panic", v, "method", r.Method, "path", r.URL.Path)
			writeError(w, http.StatusInternalServerError, CodeInternalError, internalErrorMessage)
		}()
		next.ServeHTTP(w, r)
	})
}
