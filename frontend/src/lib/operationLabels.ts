const OPERATION_LABELS: Readonly<Record<string, string>> = {
  add: 'Add',
  subtract: 'Subtract',
  multiply: 'Multiply',
  divide: 'Divide',
  power: 'Power',
  sqrt: 'Square root',
  percentage: 'Percentage',
}

const OPERAND_LABELS: Readonly<Record<string, readonly string[]>> = {
  add: ['a', 'b'],
  subtract: ['a', 'b'],
  multiply: ['a', 'b'],
  divide: ['Dividend', 'Divisor'],
  power: ['Base', 'Exponent'],
  percentage: ['Percent', 'Of'],
  sqrt: ['a'],
}

export function operationLabel(name: string): string {
  return Object.hasOwn(OPERATION_LABELS, name) ? OPERATION_LABELS[name] : name
}

export function operandLabels(name: string, arity: number): readonly string[] {
  if (Object.hasOwn(OPERAND_LABELS, name) && OPERAND_LABELS[name].length === arity) {
    return OPERAND_LABELS[name]
  }
  return Array.from({ length: arity }, (_, i) => `Operand ${i + 1}`)
}