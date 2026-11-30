// @vitest-environment node
import { describe, expect, expectTypeOf, it } from 'vitest'
import { operandLabels, operationLabel } from './operationLabels'

// Spec: CLAUDE.md, Frontend design decisions > Operations and labels.

// Names that exist on Object.prototype: a plain object lookup would return
// inherited functions instead of falling back.
const PROTOTYPE_NAMES = ['toString', 'constructor', 'hasOwnProperty', 'valueOf', '__proto__']

describe('operationLabel', () => {
  it.each([
    ['add', 'Add'],
    ['subtract', 'Subtract'],
    ['multiply', 'Multiply'],
    ['divide', 'Divide'],
    ['power', 'Power'],
    ['sqrt', 'Square root'],
    ['percentage', 'Percentage'],
  ])('labels %s as %j', (name, expected) => {
    expect(operationLabel(name)).toBe(expected)
  })

  it('falls back to the raw name for an unknown operation', () => {
    expect(operationLabel('modulo')).toBe('modulo')
  })

  it('is case-sensitive (backend names are lowercase)', () => {
    expect(operationLabel('Add')).toBe('Add')
    expect(operationLabel('ADD')).toBe('ADD')
  })

  it.each(PROTOTYPE_NAMES)('falls back to the raw name for %j, not an inherited property', (name) => {
    expect(operationLabel(name)).toBe(name)
  })
})

describe('operandLabels', () => {
  it.each([
    ['add', 2, ['a', 'b']],
    ['subtract', 2, ['a', 'b']],
    ['multiply', 2, ['a', 'b']],
    ['divide', 2, ['Dividend', 'Divisor']],
    ['power', 2, ['Base', 'Exponent']],
    ['percentage', 2, ['Percent', 'Of']],
    ['sqrt', 1, ['a']],
  ])('labels %s (arity %d) as %j', (name, arity, expected) => {
    expect(operandLabels(name, arity)).toEqual(expected)
  })

  it.each([
    [1, ['Operand 1']],
    [2, ['Operand 1', 'Operand 2']],
    [3, ['Operand 1', 'Operand 2', 'Operand 3']],
  ])('uses generic labels for an unknown operation with arity %d', (arity, expected) => {
    expect(operandLabels('modulo', arity)).toEqual(expected)
  })

  // If the backend changes an arity, known labels no longer fit: the input
  // count must follow the API, never the label map.
  it.each([
    ['sqrt', 2, ['Operand 1', 'Operand 2']],
    ['divide', 1, ['Operand 1']],
    ['add', 3, ['Operand 1', 'Operand 2', 'Operand 3']],
  ])('uses generic labels when %s has an unexpected arity %d', (name, arity, expected) => {
    expect(operandLabels(name, arity)).toEqual(expected)
  })

  it.each(PROTOTYPE_NAMES.flatMap((name) => [[name, 1] as const, [name, 2] as const]))(
    'uses generic labels for %j with arity %d, not an inherited property',
    (name, arity) => {
      const labels = operandLabels(name, arity)
      expect(labels).toHaveLength(arity)
      expect(labels).toEqual(Array.from({ length: arity }, (_, i) => `Operand ${i + 1}`))
    },
  )

  // Compile-time check (enforced by `tsc -b` in `npm run build`): the shared
  // label arrays are returned as readonly so callers cannot mutate them.
  it('returns a readonly array type', () => {
    expectTypeOf(operandLabels('add', 2)).toEqualTypeOf<readonly string[]>()
  })
})
