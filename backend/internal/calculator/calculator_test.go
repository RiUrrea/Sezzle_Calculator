// Black-box tests for the calculator domain package.
//
// They live in package calculator_test, so they can only use the exported API,
// the same way the HTTP layer will.
package calculator_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/RiUrrea/Sezzle_Calculator/backend/internal/calculator"
)

// testCase describes one Calculate call. Exactly one of want or wantErr is
// meaningful: if wantErr is non-nil the call must fail with an error matching
// it via errors.Is; otherwise it must succeed and return want exactly.
type testCase struct {
	name      string
	operation string
	operands  []float64
	want      float64
	wantErr   error
}

func runCases(t *testing.T, cases []testCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := calculator.Calculate(tc.operation, tc.operands)

			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Calculate(%q, %v) error = %v, want errors.Is(err, %v)",
						tc.operation, tc.operands, err, tc.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("Calculate(%q, %v) unexpected error: %v", tc.operation, tc.operands, err)
			}
			// Exact comparison on purpose: the domain uses plain IEEE-754 float64
			// with no rounding, so every expected value here is the exact float64
			// that the operation produces.
			if got != tc.want {
				t.Errorf("Calculate(%q, %v) = %v, want %v", tc.operation, tc.operands, got, tc.want)
			}
		})
	}
}

func TestCalculate_Add(t *testing.T) {
	runCases(t, []testCase{
		{name: "positive integers", operation: "add", operands: []float64{2, 3}, want: 5},
		{name: "negative and positive", operation: "add", operands: []float64{-7, 3}, want: -4},
		{name: "zeros", operation: "add", operands: []float64{0, 0}, want: 0},
		{name: "decimals", operation: "add", operands: []float64{1.5, 2.25}, want: 3.75},
		// Documents IEEE-754 semantics: the domain does not round results.
		{name: "ieee754 representation error is not rounded", operation: "add", operands: []float64{0.1, 0.2}, want: 0.30000000000000004},
		{name: "overflow to +Inf", operation: "add", operands: []float64{math.MaxFloat64, math.MaxFloat64}, wantErr: calculator.ErrResultOutOfRange},
		{name: "overflow to -Inf", operation: "add", operands: []float64{-math.MaxFloat64, -math.MaxFloat64}, wantErr: calculator.ErrResultOutOfRange},
	})
}

func TestCalculate_Subtract(t *testing.T) {
	runCases(t, []testCase{
		// Operand order: [minuend, subtrahend].
		{name: "minuend minus subtrahend", operation: "subtract", operands: []float64{10, 4}, want: 6},
		{name: "order matters", operation: "subtract", operands: []float64{4, 10}, want: -6},
		{name: "subtract negative", operation: "subtract", operands: []float64{5, -5}, want: 10},
		{name: "decimals", operation: "subtract", operands: []float64{5.5, 0.25}, want: 5.25},
		{name: "overflow to -Inf", operation: "subtract", operands: []float64{-math.MaxFloat64, math.MaxFloat64}, wantErr: calculator.ErrResultOutOfRange},
	})
}

func TestCalculate_Multiply(t *testing.T) {
	runCases(t, []testCase{
		{name: "positive integers", operation: "multiply", operands: []float64{6, 7}, want: 42},
		{name: "negative times positive", operation: "multiply", operands: []float64{-3, 4}, want: -12},
		{name: "negative times negative", operation: "multiply", operands: []float64{-3, -4}, want: 12},
		{name: "by zero", operation: "multiply", operands: []float64{123.456, 0}, want: 0},
		{name: "decimals", operation: "multiply", operands: []float64{2.5, 4}, want: 10},
		{name: "overflow to +Inf", operation: "multiply", operands: []float64{1e308, 10}, wantErr: calculator.ErrResultOutOfRange},
		{name: "overflow to -Inf", operation: "multiply", operands: []float64{-1e308, 10}, wantErr: calculator.ErrResultOutOfRange},
	})
}

func TestCalculate_Divide(t *testing.T) {
	runCases(t, []testCase{
		// Operand order: [dividend, divisor].
		{name: "exact division", operation: "divide", operands: []float64{10, 2}, want: 5},
		{name: "order matters", operation: "divide", operands: []float64{2, 10}, want: 0.2},
		{name: "fractional result", operation: "divide", operands: []float64{7, 2}, want: 3.5},
		{name: "negative dividend", operation: "divide", operands: []float64{-9, 3}, want: -3},
		{name: "zero dividend", operation: "divide", operands: []float64{0, 5}, want: 0},
		{name: "by zero", operation: "divide", operands: []float64{1, 0}, wantErr: calculator.ErrDivisionByZero},
		{name: "negative by zero", operation: "divide", operands: []float64{-1, 0}, wantErr: calculator.ErrDivisionByZero},
		// 0/0 is NaN in IEEE-754, but the more specific domain error wins.
		{name: "zero by zero", operation: "divide", operands: []float64{0, 0}, wantErr: calculator.ErrDivisionByZero},
		{name: "by negative zero", operation: "divide", operands: []float64{1, math.Copysign(0, -1)}, wantErr: calculator.ErrDivisionByZero},
		{name: "overflow to +Inf", operation: "divide", operands: []float64{math.MaxFloat64, 0.5}, wantErr: calculator.ErrResultOutOfRange},
	})
}

func TestCalculate_Power(t *testing.T) {
	runCases(t, []testCase{
		// Operand order: [base, exponent].
		{name: "integer exponent", operation: "power", operands: []float64{2, 10}, want: 1024},
		{name: "order matters", operation: "power", operands: []float64{10, 2}, want: 100},
		{name: "negative exponent", operation: "power", operands: []float64{2, -1}, want: 0.5},
		{name: "fractional exponent", operation: "power", operands: []float64{9, 0.5}, want: 3},
		{name: "negative base odd exponent", operation: "power", operands: []float64{-2, 3}, want: -8},
		{name: "negative base even exponent", operation: "power", operands: []float64{-2, 2}, want: 4},
		{name: "zero to the zero is one", operation: "power", operands: []float64{0, 0}, want: 1},
		{name: "anything to the zero is one", operation: "power", operands: []float64{-5.5, 0}, want: 1},
		// Negative base with a non-integer exponent is NaN in IEEE-754.
		{name: "negative base fractional exponent", operation: "power", operands: []float64{-8, 1.0 / 3}, wantErr: calculator.ErrUndefinedResult},
		// math.Pow(0, -1) is +Inf; per spec, ±Inf maps to out of range.
		{name: "zero to negative exponent", operation: "power", operands: []float64{0, -1}, wantErr: calculator.ErrResultOutOfRange},
		{name: "overflow to +Inf", operation: "power", operands: []float64{10, 309}, wantErr: calculator.ErrResultOutOfRange},
		{name: "overflow to -Inf", operation: "power", operands: []float64{-10, 309}, wantErr: calculator.ErrResultOutOfRange},
	})
}

func TestCalculate_Sqrt(t *testing.T) {
	runCases(t, []testCase{
		{name: "perfect square", operation: "sqrt", operands: []float64{9}, want: 3},
		{name: "non-perfect square", operation: "sqrt", operands: []float64{2}, want: math.Sqrt2},
		{name: "fraction", operation: "sqrt", operands: []float64{0.25}, want: 0.5},
		{name: "zero", operation: "sqrt", operands: []float64{0}, want: 0},
		{name: "negative zero is not negative", operation: "sqrt", operands: []float64{math.Copysign(0, -1)}, want: 0},
		{name: "negative", operation: "sqrt", operands: []float64{-1}, wantErr: calculator.ErrNegativeSqrt},
		{name: "tiny negative", operation: "sqrt", operands: []float64{-math.SmallestNonzeroFloat64}, wantErr: calculator.ErrNegativeSqrt},
	})
}

func TestCalculate_Percentage(t *testing.T) {
	runCases(t, []testCase{
		// [a, b] -> a percent of b = a * b / 100.
		{name: "spec example 15 percent of 200", operation: "percentage", operands: []float64{15, 200}, want: 30},
		{name: "order follows a percent of b", operation: "percentage", operands: []float64{50, 10}, want: 5},
		{name: "hundred percent is identity", operation: "percentage", operands: []float64{100, 42}, want: 42},
		{name: "over hundred percent", operation: "percentage", operands: []float64{150, 40}, want: 60},
		{name: "fractional percent", operation: "percentage", operands: []float64{12.5, 80}, want: 10},
		{name: "negative percent", operation: "percentage", operands: []float64{-10, 50}, want: -5},
		{name: "zero percent", operation: "percentage", operands: []float64{0, 999}, want: 0},
		{name: "percent of zero", operation: "percentage", operands: []float64{25, 0}, want: 0},
		// Pins the a * b / 100 formula: 2970 / 100 rounds to exactly 29.7,
		// whereas 33 / 100 * 90 would give 29.700000000000003.
		{name: "formula gives clean result for normal inputs", operation: "percentage", operands: []float64{33, 90}, want: 29.7},
		// Accepted trade-off of a * b / 100: the intermediate product overflows
		// even though the true result (1e307) fits in a float64.
		{name: "intermediate product overflows", operation: "percentage", operands: []float64{1e308, 10}, wantErr: calculator.ErrResultOutOfRange},
		{name: "overflow to +Inf", operation: "percentage", operands: []float64{math.MaxFloat64, math.MaxFloat64}, wantErr: calculator.ErrResultOutOfRange},
	})
}

// Non-finite inputs cannot arrive through JSON, but the domain must not rely on
// the HTTP layer for that. Inputs are validated before computing, because a
// non-finite input can produce a finite result that the central result check
// would let through (e.g. 1 / Inf = 0).
func TestCalculate_NonFiniteOperands(t *testing.T) {
	inf := math.Inf(1)
	negInf := math.Inf(-1)
	nan := math.NaN()
	runCases(t, []testCase{
		// The case that motivates input validation: finite result from Inf.
		{name: "divide by +Inf gives finite result", operation: "divide", operands: []float64{1, inf}, wantErr: calculator.ErrInvalidOperand},
		{name: "add +Inf", operation: "add", operands: []float64{inf, 1}, wantErr: calculator.ErrInvalidOperand},
		{name: "add -Inf as second operand", operation: "add", operands: []float64{1, negInf}, wantErr: calculator.ErrInvalidOperand},
		{name: "subtract Inf minus Inf", operation: "subtract", operands: []float64{inf, inf}, wantErr: calculator.ErrInvalidOperand},
		{name: "multiply NaN", operation: "multiply", operands: []float64{nan, 2}, wantErr: calculator.ErrInvalidOperand},
		{name: "multiply Inf by zero", operation: "multiply", operands: []float64{inf, 0}, wantErr: calculator.ErrInvalidOperand},
		// Pow(1, NaN) and Pow(NaN, 0) are both 1 in IEEE-754: finite results.
		{name: "power one to NaN gives finite result", operation: "power", operands: []float64{1, nan}, wantErr: calculator.ErrInvalidOperand},
		{name: "power NaN to zero gives finite result", operation: "power", operands: []float64{nan, 0}, wantErr: calculator.ErrInvalidOperand},
		{name: "percentage of -Inf", operation: "percentage", operands: []float64{10, negInf}, wantErr: calculator.ErrInvalidOperand},
		{name: "sqrt +Inf", operation: "sqrt", operands: []float64{inf}, wantErr: calculator.ErrInvalidOperand},
		{name: "sqrt NaN", operation: "sqrt", operands: []float64{nan}, wantErr: calculator.ErrInvalidOperand},
	})
}

// Results are normalized so that negative zero is returned as +0:
// encoding/json would otherwise render it as "result": -0. A plain == check
// cannot tell the two apart (-0 == 0 is true), so the sign bit is checked.
func TestCalculate_NegativeZeroIsNormalized(t *testing.T) {
	negZero := math.Copysign(0, -1)
	cases := []struct {
		name      string
		operation string
		operands  []float64
	}{
		{name: "multiply negative by zero", operation: "multiply", operands: []float64{-1, 0}},
		{name: "multiply underflow to negative zero", operation: "multiply", operands: []float64{-1e-200, 1e-200}},
		{name: "sqrt of negative zero", operation: "sqrt", operands: []float64{negZero}},
		{name: "add negative zeros", operation: "add", operands: []float64{negZero, negZero}},
		{name: "subtract zero from negative zero", operation: "subtract", operands: []float64{negZero, 0}},
		{name: "divide zero by negative", operation: "divide", operands: []float64{0, -5}},
		{name: "power negative zero to odd exponent", operation: "power", operands: []float64{negZero, 3}},
		{name: "percentage negative of zero", operation: "percentage", operands: []float64{-10, 0}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := calculator.Calculate(tc.operation, tc.operands)
			if err != nil {
				t.Fatalf("Calculate(%q, %v) unexpected error: %v", tc.operation, tc.operands, err)
			}
			if got != 0 || math.Signbit(got) {
				t.Errorf("Calculate(%q, %v) = %v (signbit %v), want +0", tc.operation, tc.operands, got, math.Signbit(got))
			}
		})
	}
}

// Order of checks: unknown operation, operand count, invalid operand, math
// errors, central result check.
func TestCalculate_CheckPrecedence(t *testing.T) {
	nan := math.NaN()
	negInf := math.Inf(-1)
	runCases(t, []testCase{
		{name: "unknown operation before invalid operand", operation: "modulo", operands: []float64{nan, 1}, wantErr: calculator.ErrUnknownOperation},
		{name: "operand count before invalid operand", operation: "add", operands: []float64{nan}, wantErr: calculator.ErrInvalidOperandCount},
		{name: "invalid operand before division by zero", operation: "divide", operands: []float64{nan, 0}, wantErr: calculator.ErrInvalidOperand},
		{name: "invalid operand before negative sqrt", operation: "sqrt", operands: []float64{negInf}, wantErr: calculator.ErrInvalidOperand},
	})
}

func TestCalculate_UnknownOperation(t *testing.T) {
	runCases(t, []testCase{
		{name: "unsupported name", operation: "modulo", operands: []float64{1, 2}, wantErr: calculator.ErrUnknownOperation},
		{name: "empty name", operation: "", operands: []float64{1, 2}, wantErr: calculator.ErrUnknownOperation},
		// Names are case-sensitive and not trimmed.
		{name: "wrong case", operation: "ADD", operands: []float64{1, 2}, wantErr: calculator.ErrUnknownOperation},
		{name: "surrounding whitespace", operation: " add ", operands: []float64{1, 2}, wantErr: calculator.ErrUnknownOperation},
		// The operation is checked before the operands.
		{name: "unknown takes precedence over operand count", operation: "modulo", operands: nil, wantErr: calculator.ErrUnknownOperation},
	})
}

func TestCalculate_InvalidOperandCount(t *testing.T) {
	runCases(t, []testCase{
		{name: "binary with nil operands", operation: "add", operands: nil, wantErr: calculator.ErrInvalidOperandCount},
		{name: "binary with empty operands", operation: "divide", operands: []float64{}, wantErr: calculator.ErrInvalidOperandCount},
		{name: "binary with one operand", operation: "multiply", operands: []float64{1}, wantErr: calculator.ErrInvalidOperandCount},
		{name: "binary with three operands", operation: "add", operands: []float64{1, 2, 3}, wantErr: calculator.ErrInvalidOperandCount},
		{name: "unary with no operands", operation: "sqrt", operands: nil, wantErr: calculator.ErrInvalidOperandCount},
		{name: "unary with two operands", operation: "sqrt", operands: []float64{4, 9}, wantErr: calculator.ErrInvalidOperandCount},
		// Arity is validated before the math: no division-by-zero error here.
		{name: "operand count takes precedence over math errors", operation: "divide", operands: []float64{1, 0, 0}, wantErr: calculator.ErrInvalidOperandCount},
	})
}

func TestOperations_ListsSupportedOperationsInStableOrder(t *testing.T) {
	want := []calculator.Operation{
		{Name: "add", Arity: 2},
		{Name: "subtract", Arity: 2},
		{Name: "multiply", Arity: 2},
		{Name: "divide", Arity: 2},
		{Name: "power", Arity: 2},
		{Name: "sqrt", Arity: 1},
		{Name: "percentage", Arity: 2},
	}

	got := calculator.Operations()

	if !slices.Equal(got, want) {
		t.Fatalf("Operations() = %+v, want %+v", got, want)
	}
}

// The registry is the single source of truth: every listed operation must be
// accepted by Calculate with exactly Arity operands and rejected otherwise.
func TestOperations_AgreeWithCalculateValidation(t *testing.T) {
	for _, op := range calculator.Operations() {
		t.Run(op.Name, func(t *testing.T) {
			// 1 is a safe operand for every operation (no zero divisor, no
			// negative sqrt, no overflow).
			exact := slices.Repeat([]float64{1}, op.Arity)
			if _, err := calculator.Calculate(op.Name, exact); err != nil {
				t.Errorf("Calculate(%q, %v) unexpected error: %v", op.Name, exact, err)
			}

			tooFew := slices.Repeat([]float64{1}, op.Arity-1)
			if _, err := calculator.Calculate(op.Name, tooFew); !errors.Is(err, calculator.ErrInvalidOperandCount) {
				t.Errorf("Calculate(%q, %v) error = %v, want ErrInvalidOperandCount", op.Name, tooFew, err)
			}

			tooMany := slices.Repeat([]float64{1}, op.Arity+1)
			if _, err := calculator.Calculate(op.Name, tooMany); !errors.Is(err, calculator.ErrInvalidOperandCount) {
				t.Errorf("Calculate(%q, %v) error = %v, want ErrInvalidOperandCount", op.Name, tooMany, err)
			}
		})
	}
}

// Callers (e.g. the HTTP layer) must not be able to corrupt the registry by
// modifying the returned slice.
func TestOperations_ReturnsACopy(t *testing.T) {
	first := calculator.Operations()
	if len(first) == 0 {
		t.Fatal("Operations() returned no operations")
	}
	first[0] = calculator.Operation{Name: "hacked", Arity: 99}

	second := calculator.Operations()
	if second[0].Name == "hacked" {
		t.Fatal("modifying the slice returned by Operations() changed the registry")
	}
}
