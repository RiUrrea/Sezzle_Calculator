import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, calculate, getOperations } from '../api/client'
import type { CalculationResult, Operation } from '../api/client'
import { Calculator } from './Calculator'

// Spec: CLAUDE.md, Frontend design decisions (Operations and labels, UI states
// and accessibility, Error messages, Result display, Testing).
// The API client module is mocked; ApiError stays real so `instanceof` works.
vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>()
  return { ...actual, getOperations: vi.fn(), calculate: vi.fn() }
})

const getOperationsMock = vi.mocked(getOperations)
const calculateMock = vi.mocked(calculate)

afterEach(() => {
  vi.resetAllMocks()
})

const OPERATIONS: Operation[] = [
  { name: 'add', arity: 2 },
  { name: 'subtract', arity: 2 },
  { name: 'multiply', arity: 2 },
  { name: 'divide', arity: 2 },
  { name: 'power', arity: 2 },
  { name: 'sqrt', arity: 1 },
  { name: 'percentage', arity: 2 },
]

const NETWORK_MESSAGE = 'Could not reach the server. Check your connection and try again.'
const UNEXPECTED_MESSAGE = 'The server returned an unexpected response. Please try again.'

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

function result(operation: string, operands: number[], value: number): CalculationResult {
  return { operation, operands, result: value }
}

async function renderLoaded(operations: Operation[] = OPERATIONS) {
  getOperationsMock.mockResolvedValue(operations)
  const user = userEvent.setup()
  render(<Calculator />)
  const select = await screen.findByRole('combobox', { name: 'Operation' })
  return { user, select }
}

function field(name: string): HTMLInputElement {
  return screen.getByRole('textbox', { name }) as HTMLInputElement
}

function submitButton(): HTMLButtonElement {
  // Accepts "Calculate" or a loading variant such as "Calculating…".
  return screen.getByRole('button', { name: /^calculat/i }) as HTMLButtonElement
}

function resultRegion(): HTMLElement {
  return screen.getByRole('status', { name: 'Result' })
}

// Fills the given labelled fields and submits with the button.
async function fillAndSubmit(user: ReturnType<typeof userEvent.setup>, values: Record<string, string>) {
  for (const [name, value] of Object.entries(values)) {
    await user.clear(field(name))
    await user.type(field(name), value)
  }
  await user.click(submitButton())
}

describe('Calculator: loading operations', () => {
  it('shows a loading message and no form while operations load', () => {
    getOperationsMock.mockReturnValue(new Promise(() => {}))
    render(<Calculator />)

    expect(screen.getByText(/loading operations/i)).toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: 'Operation' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^calculat/i })).not.toBeInTheDocument()
  })

  it('loads operations from the API once on mount', async () => {
    await renderLoaded()
    expect(getOperationsMock).toHaveBeenCalledTimes(1)
  })

  it('shows the error with a Retry button when loading fails, and retries', async () => {
    getOperationsMock
      .mockRejectedValueOnce(new ApiError('network', NETWORK_MESSAGE))
      .mockResolvedValueOnce(OPERATIONS)
    const user = userEvent.setup()
    render(<Calculator />)

    expect(await screen.findByRole('alert')).toHaveTextContent(NETWORK_MESSAGE)
    expect(screen.queryByRole('combobox', { name: 'Operation' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Retry' }))

    expect(await screen.findByRole('combobox', { name: 'Operation' })).toBeInTheDocument()
    expect(getOperationsMock).toHaveBeenCalledTimes(2)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument()
  })

  it('shows an empty state, not a broken form, when the API returns no operations', async () => {
    getOperationsMock.mockResolvedValue([])
    render(<Calculator />)

    expect(await screen.findByText(/no operations available/i)).toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: 'Operation' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^calculat/i })).not.toBeInTheDocument()
    expect(screen.queryByText(/loading operations/i)).not.toBeInTheDocument()
    expect(calculateMock).not.toHaveBeenCalled()
  })

  it('shows the backend message when loading fails with a backend error', async () => {
    getOperationsMock.mockRejectedValue(
      new ApiError('backend', 'Something went wrong.', { status: 500, code: 'internal_error' }),
    )
    render(<Calculator />)

    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong.')
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()
  })
})

describe('Calculator: operation selector', () => {
  it('lists the operations from the API with friendly labels, in API order', async () => {
    const { select } = await renderLoaded()

    const options = within(select).getAllByRole('option') as HTMLOptionElement[]
    expect(options.map((o) => o.textContent)).toEqual([
      'Add',
      'Subtract',
      'Multiply',
      'Divide',
      'Power',
      'Square root',
      'Percentage',
    ])
    expect(options.map((o) => o.value)).toEqual(OPERATIONS.map((op) => op.name))
  })

  it('selects the first operation by default', async () => {
    const { select } = await renderLoaded()
    expect(select).toHaveValue('add')
  })

  it('falls back to the raw name and generic operand labels for an unknown operation', async () => {
    const { user, select } = await renderLoaded([{ name: 'modulo', arity: 2 }])

    expect(within(select).getByRole('option', { name: 'modulo' })).toBeInTheDocument()
    expect(field('Operand 1')).toBeInTheDocument()
    expect(field('Operand 2')).toBeInTheDocument()

    calculateMock.mockResolvedValue(result('modulo', [7, 3], 1))
    await fillAndSubmit(user, { 'Operand 1': '7', 'Operand 2': '3' })
    expect(calculateMock).toHaveBeenCalledWith('modulo', [7, 3])
  })
})

describe('Calculator: operand inputs', () => {
  it.each([
    ['add', ['a', 'b']],
    ['subtract', ['a', 'b']],
    ['multiply', ['a', 'b']],
    ['divide', ['Dividend', 'Divisor']],
    ['power', ['Base', 'Exponent']],
    ['percentage', ['Percent', 'Of']],
    ['sqrt', ['a']],
  ])('%s shows inputs labelled %j', async (operation, labels) => {
    const { user, select } = await renderLoaded()
    await user.selectOptions(select, operation)

    const inputs = screen.getAllByRole('textbox')
    expect(inputs).toHaveLength(labels.length)
    labels.forEach((label, i) => {
      expect(inputs[i]).toHaveAccessibleName(label)
    })
  })

  it('uses text inputs with a decimal keyboard hint', async () => {
    await renderLoaded()
    for (const name of ['a', 'b']) {
      expect(field(name)).toHaveAttribute('type', 'text')
      expect(field(name)).toHaveAttribute('inputmode', 'decimal')
    }
  })

  it('starts with empty inputs', async () => {
    await renderLoaded()
    expect(field('a')).toHaveValue('')
    expect(field('b')).toHaveValue('')
  })
})

describe('Calculator: client-side validation', () => {
  it.each([
    ['empty', '', /enter a number/i],
    ['whitespace only', '   ', /enter a number/i],
    ['invalid', '12abc', /valid number/i],
    ['not finite', '1e400', /too large/i],
  ])('flags a %s operand on its field and does not call the API', async (_, input, message) => {
    const { user } = await renderLoaded()

    if (input !== '') await user.type(field('a'), input)
    await user.type(field('b'), '2')
    await user.click(submitButton())

    expect(field('a')).toHaveAttribute('aria-invalid', 'true')
    expect(field('a')).toHaveAccessibleDescription(message)
    expect(field('b')).not.toHaveAttribute('aria-invalid', 'true')
    expect(calculateMock).not.toHaveBeenCalled()
  })

  it('flags every invalid field at once', async () => {
    const { user } = await renderLoaded()

    await user.click(submitButton())

    expect(field('a')).toHaveAttribute('aria-invalid', 'true')
    expect(field('b')).toHaveAttribute('aria-invalid', 'true')
    expect(field('a')).toHaveAccessibleDescription(/enter a number/i)
    expect(field('b')).toHaveAccessibleDescription(/enter a number/i)
    expect(calculateMock).not.toHaveBeenCalled()
  })

  it('clears the field error once the input is fixed and resubmitted', async () => {
    const { user } = await renderLoaded()
    await user.type(field('b'), '2')
    await user.click(submitButton())
    expect(field('a')).toHaveAttribute('aria-invalid', 'true')

    calculateMock.mockResolvedValue(result('add', [1, 2], 3))
    await fillAndSubmit(user, { a: '1' })

    expect(field('a')).not.toHaveAttribute('aria-invalid', 'true')
    expect(field('a')).not.toHaveAccessibleDescription(/enter a number/i)
  })

  it('sends the parsed numbers (trimmed, exponent expanded)', async () => {
    const { user } = await renderLoaded()
    calculateMock.mockResolvedValue(result('add', [1.5, 20], 21.5))

    await fillAndSubmit(user, { a: ' 1.5 ', b: '2e1' })

    expect(calculateMock).toHaveBeenCalledWith('add', [1.5, 20])
  })
})

describe('Calculator: successful calculation', () => {
  it('shows the formatted result in a live region, with the raw value in a title', async () => {
    const { user } = await renderLoaded()
    calculateMock.mockResolvedValue(result('add', [0.1, 0.2], 0.30000000000000004))

    await fillAndSubmit(user, { a: '0.1', b: '0.2' })

    const region = await screen.findByRole('status', { name: 'Result' })
    const value = await within(region).findByText('0.3')
    expect(value).toHaveAttribute('title', '0.30000000000000004')
    expect(region).not.toHaveTextContent('0.30000000000000004')
  })

  it('calls the API with the selected operation and its operands in order', async () => {
    const { user, select } = await renderLoaded()
    await user.selectOptions(select, 'divide')
    calculateMock.mockResolvedValue(result('divide', [10, 4], 2.5))

    await fillAndSubmit(user, { Dividend: '10', Divisor: '4' })

    expect(calculateMock).toHaveBeenCalledTimes(1)
    expect(calculateMock).toHaveBeenCalledWith('divide', [10, 4])
    expect(await within(resultRegion()).findByText('2.5')).toBeInTheDocument()
  })

  it('submits with Enter from an input', async () => {
    const { user } = await renderLoaded()
    calculateMock.mockResolvedValue(result('add', [1, 2], 3))

    await user.type(field('a'), '1')
    await user.type(field('b'), '2{Enter}')

    expect(calculateMock).toHaveBeenCalledWith('add', [1, 2])
    expect(await within(resultRegion()).findByText('3')).toBeInTheDocument()
  })
})

describe('Calculator: calculation errors', () => {
  it.each([
    [422, 'division_by_zero', 'Division by zero is undefined.'],
    [422, 'negative_sqrt', 'Square root of a negative number is undefined.'],
    [400, 'invalid_operand_count', 'Operation requires 2 operands.'],
  ])('shows a %d %s backend message as returned', async (status, code, message) => {
    const { user } = await renderLoaded()
    calculateMock.mockRejectedValue(new ApiError('backend', message, { status, code }))

    await fillAndSubmit(user, { a: '1', b: '0' })

    expect(await screen.findByRole('alert')).toHaveTextContent(message)
  })

  it.each([
    ['network', new ApiError('network', NETWORK_MESSAGE), NETWORK_MESSAGE],
    ['unexpected', new ApiError('unexpected', UNEXPECTED_MESSAGE, { status: 502 }), UNEXPECTED_MESSAGE],
  ])('shows the %s error message', async (_, error, message) => {
    const { user } = await renderLoaded()
    calculateMock.mockRejectedValue(error)

    await fillAndSubmit(user, { a: '1', b: '2' })

    expect(await screen.findByRole('alert')).toHaveTextContent(message)
  })

  it('shows a generic message, not internals, for a non-ApiError failure', async () => {
    const { user } = await renderLoaded()
    calculateMock.mockRejectedValue(new Error('internal stack detail'))

    await fillAndSubmit(user, { a: '1', b: '2' })

    const alert = await screen.findByRole('alert')
    expect(alert).not.toHaveTextContent('internal stack detail')
    expect(alert.textContent?.trim()).not.toBe('')
  })

  it('does not mark fields invalid for a backend error', async () => {
    const { user } = await renderLoaded()
    calculateMock.mockRejectedValue(
      new ApiError('backend', 'Division by zero is undefined.', { status: 422, code: 'division_by_zero' }),
    )

    await fillAndSubmit(user, { a: '1', b: '0' })
    await screen.findByRole('alert')

    expect(field('a')).not.toHaveAttribute('aria-invalid', 'true')
    expect(field('b')).not.toHaveAttribute('aria-invalid', 'true')
  })
})

describe('Calculator: stale result and error', () => {
  it('clears the result when an input changes', async () => {
    const { user } = await renderLoaded()
    calculateMock.mockResolvedValue(result('add', [40, 2], 42))
    await fillAndSubmit(user, { a: '40', b: '2' })
    expect(await within(resultRegion()).findByText('42')).toBeInTheDocument()

    await user.type(field('b'), '0')

    expect(screen.queryByText('42')).not.toBeInTheDocument()
  })

  it('clears the result when the operation changes', async () => {
    const { user, select } = await renderLoaded()
    calculateMock.mockResolvedValue(result('add', [40, 2], 42))
    await fillAndSubmit(user, { a: '40', b: '2' })
    expect(await within(resultRegion()).findByText('42')).toBeInTheDocument()

    await user.selectOptions(select, 'multiply')

    expect(screen.queryByText('42')).not.toBeInTheDocument()
  })

  it('clears the error when an input changes', async () => {
    const { user } = await renderLoaded()
    calculateMock.mockRejectedValue(
      new ApiError('backend', 'Division by zero is undefined.', { status: 422, code: 'division_by_zero' }),
    )
    await fillAndSubmit(user, { a: '1', b: '0' })
    expect(await screen.findByRole('alert')).toBeInTheDocument()

    await user.type(field('b'), '5')

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('clears the error when the operation changes', async () => {
    const { user, select } = await renderLoaded()
    calculateMock.mockRejectedValue(new ApiError('network', NETWORK_MESSAGE))
    await fillAndSubmit(user, { a: '1', b: '2' })
    expect(await screen.findByRole('alert')).toBeInTheDocument()

    await user.selectOptions(select, 'subtract')

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})

describe('Calculator: switching to a unary operation', () => {
  it('drops the second operand so it is never sent', async () => {
    const { user, select } = await renderLoaded()
    await user.type(field('a'), '9')
    await user.type(field('b'), '4')

    await user.selectOptions(select, 'sqrt')

    expect(screen.getAllByRole('textbox')).toHaveLength(1)
    expect(field('a')).toHaveValue('9')

    calculateMock.mockResolvedValue(result('sqrt', [9], 3))
    await user.click(submitButton())
    expect(calculateMock).toHaveBeenCalledWith('sqrt', [9])
  })

  it('does not restore the dropped operand when switching back', async () => {
    const { user, select } = await renderLoaded()
    await user.type(field('a'), '9')
    await user.type(field('b'), '4')

    await user.selectOptions(select, 'sqrt')
    await user.selectOptions(select, 'add')

    expect(field('a')).toHaveValue('9')
    expect(field('b')).toHaveValue('')
  })
})

describe('Calculator: pending request', () => {
  it('disables submit while the calculation is in flight', async () => {
    const { user } = await renderLoaded()
    const pending = deferred<CalculationResult>()
    calculateMock.mockReturnValue(pending.promise)

    await fillAndSubmit(user, { a: '1', b: '2' })
    expect(submitButton()).toBeDisabled()

    await user.click(submitButton())
    await user.type(field('b'), '{Enter}')
    expect(calculateMock).toHaveBeenCalledTimes(1)

    await act(async () => pending.resolve(result('add', [1, 2], 3)))

    expect(submitButton()).toBeEnabled()
    expect(within(resultRegion()).getByText('3')).toBeInTheDocument()
  })

  it('re-enables submit after a failed calculation', async () => {
    const { user } = await renderLoaded()
    const pending = deferred<CalculationResult>()
    calculateMock.mockReturnValue(pending.promise)

    await fillAndSubmit(user, { a: '1', b: '2' })
    expect(submitButton()).toBeDisabled()

    await act(async () => pending.reject(new ApiError('network', NETWORK_MESSAGE)))

    expect(submitButton()).toBeEnabled()
    expect(screen.getByRole('alert')).toHaveTextContent(NETWORK_MESSAGE)
  })
})

describe('Calculator: stale responses', () => {
  // A request is superseded when the inputs or the operation change while it
  // is in flight: its response is ignored and submit becomes available again.

  it('ignores a response that arrives after an input changed', async () => {
    const { user } = await renderLoaded()
    const first = deferred<CalculationResult>()
    calculateMock.mockReturnValueOnce(first.promise)

    await fillAndSubmit(user, { a: '1', b: '2' })
    await user.type(field('b'), '0')
    expect(submitButton()).toBeEnabled()

    await act(async () => first.resolve(result('add', [1, 2], 3)))

    expect(screen.queryByText('3')).not.toBeInTheDocument()
  })

  it('ignores a response that arrives after the operation changed', async () => {
    const { user, select } = await renderLoaded()
    const first = deferred<CalculationResult>()
    calculateMock.mockReturnValueOnce(first.promise)

    await fillAndSubmit(user, { a: '6', b: '3' })
    await user.selectOptions(select, 'multiply')

    await act(async () => first.resolve(result('add', [6, 3], 9)))

    expect(screen.queryByText('9')).not.toBeInTheDocument()
  })

  it('keeps the newest result when an older response arrives late', async () => {
    const { user } = await renderLoaded()
    const first = deferred<CalculationResult>()
    const second = deferred<CalculationResult>()
    calculateMock.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)

    await fillAndSubmit(user, { a: '1', b: '2' })
    await fillAndSubmit(user, { b: '20' })
    expect(calculateMock).toHaveBeenLastCalledWith('add', [1, 20])

    await act(async () => second.resolve(result('add', [1, 20], 21)))
    await act(async () => first.resolve(result('add', [1, 2], 3)))

    expect(within(resultRegion()).getByText('21')).toBeInTheDocument()
    expect(screen.queryByText('3')).not.toBeInTheDocument()
  })

  it('ignores an error from a superseded request', async () => {
    const { user } = await renderLoaded()
    const first = deferred<CalculationResult>()
    calculateMock.mockReturnValueOnce(first.promise)

    await fillAndSubmit(user, { a: '1', b: '0' })
    await user.type(field('b'), '5')

    await act(async () =>
      first.reject(new ApiError('backend', 'Division by zero is undefined.', { status: 422 })),
    )

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})
