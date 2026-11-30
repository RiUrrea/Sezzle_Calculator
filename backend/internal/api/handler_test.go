package api_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/RiUrrea/Sezzle_Calculator/backend/internal/api"
	"github.com/RiUrrea/Sezzle_Calculator/backend/internal/calculator"
)

// Error codes are part of the public API contract. They are written as string
// literals here on purpose (not imported from package api): changing a code's
// value in production code must break these tests.
const (
	codeInvalidJSON         = "invalid_json"
	codeUnknownOperation    = "unknown_operation"
	codeInvalidOperandCount = "invalid_operand_count"
	codeInvalidOperand      = "invalid_operand"
	codeDivisionByZero      = "division_by_zero"
	codeNegativeSqrt        = "negative_sqrt"
	codeResultOutOfRange    = "result_out_of_range"
	codeUndefinedResult     = "undefined_result"
	codeRequestTooLarge     = "request_too_large"
	codeNotFound            = "not_found"
	codeMethodNotAllowed    = "method_not_allowed"
	codeInternalError       = "internal_error"
)

const (
	calculatePath  = "/api/v1/calculate"
	operationsPath = "/api/v1/operations"
	healthPath     = "/healthz"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	return api.NewHandler(slog.New(slog.DiscardHandler))
}

func serve(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	newHandler(t).ServeHTTP(rec, req)
	return rec
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, want, rec.Body.String())
	}
}

func assertJSONContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	ct := rec.Header().Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || mediaType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
}

// decodeObject decodes data as a single JSON object whose keys are exactly
// wantKeys (case-sensitive).
//
// Decoding into a struct is not enough: encoding/json matches keys
// case-insensitively, so a response with "Result" instead of "result" (e.g. a
// missing json tag) would pass unnoticed.
func decodeObject(t *testing.T, data []byte, wantKeys ...string) map[string]json.RawMessage {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		t.Fatalf("response is not a JSON object: %v; body: %s", err, data)
	}
	gotKeys := make([]string, 0, len(obj))
	for k := range obj {
		gotKeys = append(gotKeys, k)
	}
	slices.Sort(gotKeys)
	want := slices.Sorted(slices.Values(wantKeys))
	if !slices.Equal(gotKeys, want) {
		t.Fatalf("JSON keys = %v, want %v; body: %s", gotKeys, want, data)
	}
	return obj
}

func unmarshal[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("cannot decode %s: %v", raw, err)
	}
	return v
}

type errorBody struct {
	code    string
	message string
}

// assertError checks status, Content-Type and the error envelope
// {"error": {"code": "...", "message": "..."}}, and returns the decoded body.
func assertError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) errorBody {
	t.Helper()
	assertStatus(t, rec, wantStatus)
	assertJSONContentType(t, rec)

	outer := decodeObject(t, rec.Body.Bytes(), "error")
	inner := decodeObject(t, outer["error"], "code", "message")
	got := errorBody{
		code:    unmarshal[string](t, inner["code"]),
		message: unmarshal[string](t, inner["message"]),
	}
	if got.code != wantCode {
		t.Fatalf("error code = %q, want %q", got.code, wantCode)
	}
	if got.message == "" {
		t.Fatal("error message is empty")
	}
	return got
}

func calculateBody(operation string, operands []float64) string {
	b, err := json.Marshal(map[string]any{"operation": operation, "operands": operands})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// ---------------------------------------------------------------------------
// POST /api/v1/calculate: success
// ---------------------------------------------------------------------------

func TestCalculate_Success(t *testing.T) {
	cases := []struct {
		name      string
		operation string
		operands  []float64
		want      float64
	}{
		{name: "binary operation", operation: "divide", operands: []float64{10, 2}, want: 5},
		{name: "unary operation", operation: "sqrt", operands: []float64{9}, want: 3},
		{name: "decimal result", operation: "percentage", operands: []float64{33, 90}, want: 29.7},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, http.MethodPost, calculatePath, calculateBody(tc.operation, tc.operands))

			assertStatus(t, rec, http.StatusOK)
			assertJSONContentType(t, rec)

			obj := decodeObject(t, rec.Body.Bytes(), "operation", "operands", "result")
			if got := unmarshal[string](t, obj["operation"]); got != tc.operation {
				t.Errorf("operation = %q, want %q", got, tc.operation)
			}
			if got := unmarshal[[]float64](t, obj["operands"]); !slices.Equal(got, tc.operands) {
				t.Errorf("operands = %v, want %v", got, tc.operands)
			}
			if got := unmarshal[float64](t, obj["result"]); got != tc.want {
				t.Errorf("result = %v, want %v", got, tc.want)
			}
		})
	}
}

// Decoding the result into a float64 cannot tell -0 from 0, so the raw JSON
// text of the field is checked.
func TestCalculate_NegativeZeroResultIsEncodedAsZero(t *testing.T) {
	rec := serve(t, http.MethodPost, calculatePath, `{"operation":"multiply","operands":[-1,0]}`)

	assertStatus(t, rec, http.StatusOK)
	obj := decodeObject(t, rec.Body.Bytes(), "operation", "operands", "result")
	if got := string(obj["result"]); got != "0" {
		t.Errorf(`raw "result" = %s, want 0`, got)
	}
}

// ---------------------------------------------------------------------------
// POST /api/v1/calculate: domain errors
// ---------------------------------------------------------------------------

// Every domain error reachable through HTTP, end to end. ErrInvalidOperand is
// not reachable (JSON cannot carry NaN or ±Inf) and is covered by
// TestMapError.
func TestCalculate_DomainErrors(t *testing.T) {
	cases := []struct {
		name       string
		operation  string
		operands   []float64
		wantStatus int
		wantCode   string
	}{
		{name: "unknown operation", operation: "modulo", operands: []float64{1, 2}, wantStatus: http.StatusBadRequest, wantCode: codeUnknownOperation},
		{name: "too few operands", operation: "add", operands: []float64{1}, wantStatus: http.StatusBadRequest, wantCode: codeInvalidOperandCount},
		{name: "empty operands", operation: "add", operands: []float64{}, wantStatus: http.StatusBadRequest, wantCode: codeInvalidOperandCount},
		{name: "too many operands for unary", operation: "sqrt", operands: []float64{4, 9}, wantStatus: http.StatusBadRequest, wantCode: codeInvalidOperandCount},
		{name: "division by zero", operation: "divide", operands: []float64{1, 0}, wantStatus: http.StatusUnprocessableEntity, wantCode: codeDivisionByZero},
		{name: "negative sqrt", operation: "sqrt", operands: []float64{-1}, wantStatus: http.StatusUnprocessableEntity, wantCode: codeNegativeSqrt},
		{name: "result out of range", operation: "multiply", operands: []float64{1e308, 10}, wantStatus: http.StatusUnprocessableEntity, wantCode: codeResultOutOfRange},
		{name: "undefined result", operation: "power", operands: []float64{-8, 1.0 / 3}, wantStatus: http.StatusUnprocessableEntity, wantCode: codeUndefinedResult},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, http.MethodPost, calculatePath, calculateBody(tc.operation, tc.operands))

			got := assertError(t, rec, tc.wantStatus, tc.wantCode)

			// Domain error messages are for logs only: the API must write its own.
			_, domainErr := calculator.Calculate(tc.operation, tc.operands)
			if domainErr == nil {
				t.Fatalf("test setup: Calculate(%q, %v) did not fail", tc.operation, tc.operands)
			}
			if strings.Contains(got.message, domainErr.Error()) {
				t.Errorf("message %q leaks the domain error %q", got.message, domainErr.Error())
			}
		})
	}
}

// ---------------------------------------------------------------------------
// POST /api/v1/calculate: request validation
// ---------------------------------------------------------------------------

func TestCalculate_InvalidJSON(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "empty body", body: ""},
		{name: "malformed JSON", body: `{"operation":"add","operands":[1,2]`},
		{name: "not an object", body: `[1, 2]`},
		{name: "unknown field", body: `{"operation":"add","operands":[1,2],"extra":true}`},
		{name: "misspelled field", body: `{"operation":"add","operandz":[1,2]}`},
		{name: "trailing object", body: `{"operation":"add","operands":[1,2]} {}`},
		{name: "trailing garbage", body: `{"operation":"add","operands":[1,2]}garbage`},
		{name: "operands as strings", body: `{"operation":"add","operands":["1","2"]}`},
		{name: "operands not an array", body: `{"operation":"add","operands":3}`},
		{name: "operation not a string", body: `{"operation":1,"operands":[1,2]}`},
		{name: "null operands", body: `{"operation":"add","operands":null}`},
		{name: "missing operands", body: `{"operation":"add"}`},
		{name: "missing operation", body: `{"operands":[1,2]}`},
		{name: "null operation", body: `{"operation":null,"operands":[1,2]}`},
		// encoding/json silently decodes a null array element as 0, so without
		// an explicit check this would become divide [1, 0] -> division_by_zero.
		{name: "null operand element", body: `{"operation":"divide","operands":[1,null]}`},
		// Too large for float64: rejected while decoding, before the domain.
		{name: "number out of float64 range", body: `{"operation":"add","operands":[1e400,1]}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, http.MethodPost, calculatePath, tc.body)

			got := assertError(t, rec, http.StatusBadRequest, codeInvalidJSON)

			// Decoder errors expose Go internals (type and field names, e.g.
			// "json: cannot unmarshal number 1e400 into req.operands.0").
			if strings.Contains(got.message, "json:") {
				t.Errorf("message %q leaks the decoder error", got.message)
			}
		})
	}
}

// Assumes the body limit is at most 1 MiB; a valid calculate request is well
// under 100 bytes.
func TestCalculate_BodyTooLarge(t *testing.T) {
	var b bytes.Buffer
	b.WriteString(`{"operation":"add","operands":[1`)
	for b.Len() < 2<<20 {
		b.WriteString(",1")
	}
	b.WriteString(`]}`)

	rec := serve(t, http.MethodPost, calculatePath, b.String())

	assertError(t, rec, http.StatusRequestEntityTooLarge, codeRequestTooLarge)
}

// bodyLimit is the request body limit decided in the design (16 KiB).
const bodyLimit = 16 << 10

// paddedBody returns a valid add [1, 2] request padded with whitespace (valid
// JSON) to exactly size bytes, either before or after the object.
func paddedBody(t *testing.T, size int, padBefore bool) string {
	t.Helper()
	const obj = `{"operation":"add","operands":[1,2]}`
	if size < len(obj) {
		t.Fatalf("test setup: size %d is smaller than the object", size)
	}
	pad := strings.Repeat(" ", size-len(obj))
	if padBefore {
		return pad + obj
	}
	return obj + pad
}

// Pins the exact limit, and that it applies to the whole body, not only to the
// first JSON value. Trailing padding over the limit is the regression case: the
// first Decode succeeds and the limit is only hit while checking for trailing
// data, which used to return 400 invalid_json instead of 413.
func TestCalculate_BodyLimit(t *testing.T) {
	cases := []struct {
		name      string
		size      int
		padBefore bool
		tooLarge  bool
	}{
		{name: "at limit, padding before object", size: bodyLimit, padBefore: true},
		{name: "at limit, padding after object", size: bodyLimit, padBefore: false},
		{name: "one byte over limit, padding before object", size: bodyLimit + 1, padBefore: true, tooLarge: true},
		{name: "one byte over limit, padding after object", size: bodyLimit + 1, padBefore: false, tooLarge: true},
		{name: "far over limit, padding after object", size: 2 * bodyLimit, padBefore: false, tooLarge: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, http.MethodPost, calculatePath, paddedBody(t, tc.size, tc.padBefore))

			if tc.tooLarge {
				assertError(t, rec, http.StatusRequestEntityTooLarge, codeRequestTooLarge)
				return
			}
			assertStatus(t, rec, http.StatusOK)
			obj := decodeObject(t, rec.Body.Bytes(), "operation", "operands", "result")
			if got := unmarshal[float64](t, obj["result"]); got != 3 {
				t.Errorf("result = %v, want 3", got)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Middleware
// ---------------------------------------------------------------------------

// decodeLogRecords parses slog JSON output, one record per line.
func decodeLogRecords(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	dec := json.NewDecoder(logs)
	for {
		var r map[string]any
		err := dec.Decode(&r)
		if err == io.EOF {
			return records
		}
		if err != nil {
			t.Fatalf("cannot parse log output: %v", err)
		}
		records = append(records, r)
	}
}

// Regression: the request logger must wrap panic recovery, so a panicking
// request still gets its request log line, with the 500 that recovery wrote.
func TestMiddleware_PanickingRequestIsLoggedWith500(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	panicking := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})

	rec := httptest.NewRecorder()
	api.WithMiddleware(logger, panicking).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))

	got := assertError(t, rec, http.StatusInternalServerError, codeInternalError)
	if strings.Contains(got.message, "boom") {
		t.Errorf("message %q leaks the panic value", got.message)
	}

	// The request log line is the record that carries the response status.
	for _, r := range decodeLogRecords(t, &logs) {
		if status, ok := r["status"].(float64); ok && r["path"] == "/boom" {
			if status != http.StatusInternalServerError {
				t.Fatalf("request logged with status %v, want 500; record: %v", status, r)
			}
			return
		}
	}
	t.Fatalf("no request log record with a status for /boom; logs:\n%s", logs.String())
}

// ---------------------------------------------------------------------------
// Error mapping table
// ---------------------------------------------------------------------------

func TestMapError(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "unknown operation", err: calculator.ErrUnknownOperation, wantStatus: http.StatusBadRequest, wantCode: codeUnknownOperation},
		{name: "invalid operand count", err: calculator.ErrInvalidOperandCount, wantStatus: http.StatusBadRequest, wantCode: codeInvalidOperandCount},
		{name: "invalid operand", err: calculator.ErrInvalidOperand, wantStatus: http.StatusBadRequest, wantCode: codeInvalidOperand},
		{name: "division by zero", err: calculator.ErrDivisionByZero, wantStatus: http.StatusUnprocessableEntity, wantCode: codeDivisionByZero},
		{name: "negative sqrt", err: calculator.ErrNegativeSqrt, wantStatus: http.StatusUnprocessableEntity, wantCode: codeNegativeSqrt},
		{name: "result out of range", err: calculator.ErrResultOutOfRange, wantStatus: http.StatusUnprocessableEntity, wantCode: codeResultOutOfRange},
		{name: "undefined result", err: calculator.ErrUndefinedResult, wantStatus: http.StatusUnprocessableEntity, wantCode: codeUndefinedResult},
		// The domain wraps sentinels with context; matching must use errors.Is.
		{name: "wrapped sentinel", err: fmt.Errorf("divide: %w", calculator.ErrDivisionByZero), wantStatus: http.StatusUnprocessableEntity, wantCode: codeDivisionByZero},
		{name: "wrapped invalid operand", err: fmt.Errorf("%w: operand 0 is not a finite number", calculator.ErrInvalidOperand), wantStatus: http.StatusBadRequest, wantCode: codeInvalidOperand},
		// Anything unknown is a bug: 500 with no details.
		{name: "unexpected error", err: errors.New("database exploded"), wantStatus: http.StatusInternalServerError, wantCode: codeInternalError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, code, message := api.MapError(tc.err)

			if status != tc.wantStatus {
				t.Errorf("status = %d, want %d", status, tc.wantStatus)
			}
			if code != tc.wantCode {
				t.Errorf("code = %q, want %q", code, tc.wantCode)
			}
			if message == "" {
				t.Error("message is empty")
			}
			if strings.Contains(message, tc.err.Error()) {
				t.Errorf("message %q leaks err.Error() %q", message, tc.err.Error())
			}
		})
	}
}

// ---------------------------------------------------------------------------
// GET /api/v1/operations
// ---------------------------------------------------------------------------

func TestOperations(t *testing.T) {
	rec := serve(t, http.MethodGet, operationsPath, "")

	assertStatus(t, rec, http.StatusOK)
	assertJSONContentType(t, rec)

	obj := decodeObject(t, rec.Body.Bytes(), "operations")
	items := unmarshal[[]json.RawMessage](t, obj["operations"])

	want := calculator.Operations()
	if len(items) != len(want) {
		t.Fatalf("got %d operations, want %d; body: %s", len(items), len(want), rec.Body.String())
	}
	for i, item := range items {
		op := decodeObject(t, item, "name", "arity")
		name := unmarshal[string](t, op["name"])
		arity := unmarshal[int](t, op["arity"])
		if name != want[i].Name || arity != want[i].Arity {
			t.Errorf("operations[%d] = {%q, %d}, want {%q, %d}", i, name, arity, want[i].Name, want[i].Arity)
		}
	}
}

// ---------------------------------------------------------------------------
// GET /healthz
// ---------------------------------------------------------------------------

func TestHealthz(t *testing.T) {
	rec := serve(t, http.MethodGet, healthPath, "")

	assertStatus(t, rec, http.StatusOK)
}

// ---------------------------------------------------------------------------
// Catch-all: 404 and 405
// ---------------------------------------------------------------------------

func TestUnknownPath_ReturnsJSON404(t *testing.T) {
	paths := []string{
		"/",
		"/nope",
		"/api/v1",
		"/api/v2/calculate",
		calculatePath + "/",            // trailing slash is a different path
		strings.ToUpper(calculatePath), // paths are case-sensitive
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			rec := serve(t, http.MethodGet, path, "")

			assertError(t, rec, http.StatusNotFound, codeNotFound)
		})
	}
}

func TestKnownPathWrongMethod_ReturnsJSON405WithAllow(t *testing.T) {
	cases := []struct {
		method    string
		path      string
		wantAllow string
	}{
		{method: http.MethodGet, path: calculatePath, wantAllow: http.MethodPost},
		{method: http.MethodPut, path: calculatePath, wantAllow: http.MethodPost},
		{method: http.MethodPost, path: operationsPath, wantAllow: http.MethodGet},
		{method: http.MethodDelete, path: healthPath, wantAllow: http.MethodGet},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := serve(t, tc.method, tc.path, "")

			assertError(t, rec, http.StatusMethodNotAllowed, codeMethodNotAllowed)

			// Allow is a comma-separated list; GET routes may also list HEAD.
			allow := rec.Header().Get("Allow")
			var methods []string
			for m := range strings.SplitSeq(allow, ",") {
				methods = append(methods, strings.TrimSpace(m))
			}
			if !slices.Contains(methods, tc.wantAllow) {
				t.Errorf("Allow = %q, want it to contain %s", allow, tc.wantAllow)
			}
			if slices.Contains(methods, tc.method) {
				t.Errorf("Allow = %q must not contain the rejected method %s", allow, tc.method)
			}
		})
	}
}
