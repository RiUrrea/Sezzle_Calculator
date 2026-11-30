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

const maxBodyBytes = 16 << 10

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

var routes = []route{
	{http.MethodPost, "/api/v1/calculate", (*handler).calculate},
	{http.MethodGet, "/api/v1/operations", (*handler).operations},
	{http.MethodGet, healthPath, (*handler).health},
}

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
	logger         *slog.Logger
	allowedMethods map[string][]string
}

func NewHandler(logger *slog.Logger) http.Handler {
	h := &handler{logger: logger, allowedMethods: make(map[string][]string)}

	mux := http.NewServeMux()
	for _, rt := range routes {
		mux.HandleFunc(rt.method+" "+rt.path, func(w http.ResponseWriter, r *http.Request) { rt.handler(h, w, r) })
		h.allowedMethods[rt.path] = append(h.allowedMethods[rt.path], rt.method)
		if rt.method == http.MethodGet {
			h.allowedMethods[rt.path] = append(h.allowedMethods[rt.path], http.MethodHead)
		}
	}
	mux.HandleFunc("/", h.notFoundOrMethodNotAllowed)

	return h.withMiddleware(mux)
}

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

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: errorDetail{Code: code, Message: message}})
}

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
			if v == http.ErrAbortHandler {
				panic(v)
			}
			h.logger.ErrorContext(r.Context(), "panic recovered", "panic", v, "method", r.Method, "path", r.URL.Path)
			writeError(w, http.StatusInternalServerError, CodeInternalError, internalErrorMessage)
		}()
		next.ServeHTTP(w, r)
	})
}
