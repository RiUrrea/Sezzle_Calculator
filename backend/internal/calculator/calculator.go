// Package calculator implements the calculator's arithmetic, independent of
// any transport. Operations use IEEE-754 float64 semantics without rounding.
//
// Error messages are meant for logs and debugging, not for end users; callers
// should match errors with errors.Is against the exported sentinels.
package calculator

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Validation errors: the request itself is invalid.
var (
	// ErrUnknownOperation means the operation name is not supported.
	// Names are case-sensitive and not trimmed.
	ErrUnknownOperation = errors.New("unknown operation")
	// ErrInvalidOperandCount means the number of operands does not match the
	// operation's arity.
	ErrInvalidOperandCount = errors.New("invalid operand count")
	// ErrInvalidOperand means an operand is NaN or ±Inf.
	ErrInvalidOperand = errors.New("invalid operand")
)

// Math errors: the request is valid but the result is undefined or cannot be
// represented.
var (
	// ErrDivisionByZero means the divisor is zero (including -0).
	ErrDivisionByZero = errors.New("division by zero")
	// ErrNegativeSqrt means sqrt was given a negative number.
	ErrNegativeSqrt = errors.New("square root of a negative number")
	// ErrResultOutOfRange means the result overflowed to ±Inf.
	ErrResultOutOfRange = errors.New("result out of range")
	// ErrUndefinedResult means the result is NaN, e.g. a negative base raised
	// to a non-integer exponent.
	ErrUndefinedResult = errors.New("undefined result")
)

// Operation describes a supported operation.
type Operation struct {
	// Name identifies the operation, e.g. "divide".
	Name string
	// Arity is the exact number of operands the operation takes.
	Arity int
}

type entry struct {
	Operation
	// compute performs the operation. Calculate guarantees that operands has
	// exactly Arity elements, all finite, so implementations may index
	// directly and need not check for NaN or ±Inf inputs.
	compute func(operands []float64) (float64, error)
}

// registry is the single source of truth for both Operations and the
// validation in Calculate. Its order is the order Operations returns.

var registry = []entry{
	binaryOp("add", add),
	binaryOp("subtract", subtract),
	binaryOp("multiply", multiply),
	binaryOp("divide", divide),
	binaryOp("power", power),
	unaryOp("sqrt", sqrt),
	binaryOp("percentage", percentage),
}

var byName = func() map[string]entry {
	m := make(map[string]entry, len(registry))
	for _, e := range registry {
		m[e.Name] = e
	}
	return m
}()

// Operations returns the supported operations in a stable order. The returned
// slice is a copy and may be modified by the caller.
func Operations() []Operation {
	ops := make([]Operation, len(registry))
	for i, e := range registry {
		ops[i] = e.Operation
	}
	return ops
}

// Calculate applies the named operation to operands and returns the result.
//
// Operand order:
//
//	add        [a, b]                 a + b
//	subtract   [minuend, subtrahend]  minuend - subtrahend
//	multiply   [a, b]                 a * b
//	divide     [dividend, divisor]    dividend / divisor
//	power      [base, exponent]       base ^ exponent
//	sqrt       [x]                    √x
//	percentage [a, b]                 a percent of b: a * b / 100
//
// Checks run in this order, and the first failure is returned:
// unknown operation, operand count, non-finite operand, operation-specific
// math errors (division by zero, negative sqrt), and finally a non-finite
// result. Errors wrap the exported sentinels. A negative zero result is
// returned as +0.
func Calculate(operation string, operands []float64) (float64, error) {
	e, ok := byName[operation]
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrUnknownOperation, operation)
	}
	if len(operands) != e.Arity {
		return 0, fmt.Errorf("%w: %s expects %d operands, got %d", ErrInvalidOperandCount, operation, e.Arity, len(operands))
	}
	if i := slices.IndexFunc(operands, notFinite); i >= 0 {
		return 0, fmt.Errorf("%w: operand %d is not a finite number", ErrInvalidOperand, i)
	}

	result, err := e.compute(operands)
	if err == nil {
		result, err = ensureFinite(result)
	}
	if err != nil {
		return 0, fmt.Errorf("%s: %w", operation, err)
	}
	return result, nil
}

func binaryOp(name string, f func(a, b float64) (float64, error)) entry {
	return entry{
		Operation: Operation{Name: name, Arity: 2},
		compute:   func(o []float64) (float64, error) { return f(o[0], o[1]) },
	}
}

func unaryOp(name string, f func(a float64) (float64, error)) entry {
	return entry{
		Operation: Operation{Name: name, Arity: 1},
		compute:   func(o []float64) (float64, error) { return f(o[0]) },
	}
}

func add(a, b float64) (float64, error)      { return a + b, nil }
func subtract(a, b float64) (float64, error) { return a - b, nil }
func multiply(a, b float64) (float64, error) { return a * b, nil }

func divide(dividend, divisor float64) (float64, error) {
	if divisor == 0 {
		return 0, ErrDivisionByZero
	}
	return dividend / divisor, nil
}

func power(base, exponent float64) (float64, error) {
	return math.Pow(base, exponent), nil
}

func sqrt(x float64) (float64, error) {
	if x < 0 {
		return 0, ErrNegativeSqrt
	}
	return math.Sqrt(x), nil
}

// percentage returns percent% of the value of, computed as percent * of / 100.
// This order gives cleaner results for normal inputs than percent / 100 * of
// ([33, 90] = 29.7 instead of 29.700000000000003). Trade-off: the product can
// overflow for extreme values even when the true result fits, e.g.
// [1e308, 10] yields ErrResultOutOfRange although 1e307 is representable.
func percentage(percent, of float64) (float64, error) {
	return percent * of / 100, nil
}

func ensureFinite(r float64) (float64, error) {
	switch {
	case math.IsNaN(r):
		return 0, ErrUndefinedResult
	case math.IsInf(r, 0):
		return 0, ErrResultOutOfRange
	}
	// Adding 0 turns -0 into +0 (IEEE-754) and leaves every other value
	// unchanged, so encoding/json never emits "-0".
	return r + 0, nil
}

func notFinite(x float64) bool {
	return math.IsNaN(x) || math.IsInf(x, 0)
}
