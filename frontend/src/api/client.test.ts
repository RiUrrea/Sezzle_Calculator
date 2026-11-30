// @vitest-environment node
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { API_BASE, ApiError, calculate, getOperations } from './client'

// Spec: CLAUDE.md, Frontend design decisions > API client.
// The client calls fetch(url, init) with a string URL.

const fetchMock = vi.fn<typeof fetch>()

beforeEach(() => {
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  fetchMock.mockReset()
  vi.unstubAllGlobals()
})

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

function textResponse(status: number, body: string, contentType = 'text/html'): Response {
  return new Response(body, { status, headers: { 'Content-Type': contentType } })
}

const proxyErrorPage = '<html><body><h1>502 Bad Gateway</h1></body></html>'

// Awaits a promise that must reject with an ApiError and returns the error.
async function expectApiError(promise: Promise<unknown>): Promise<ApiError> {
  const err = await promise.then(
    () => {
      throw new Error('expected promise to reject')
    },
    (e: unknown) => e,
  )
  expect(err).toBeInstanceOf(ApiError)
  return err as ApiError
}

function lastCall(): { url: string; init: RequestInit } {
  expect(fetchMock).toHaveBeenCalledTimes(1)
  const [url, init] = fetchMock.mock.calls[0]
  return { url: String(url), init: init ?? {} }
}

describe('API_BASE', () => {
  it('is the versioned API path', () => {
    expect(API_BASE).toBe('/api/v1')
  })
})

describe('getOperations', () => {
  const operations = [
    { name: 'add', arity: 2 },
    { name: 'sqrt', arity: 1 },
  ]

  it('sends GET to /api/v1/operations', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, { operations }))

    await getOperations()

    const { url, init } = lastCall()
    expect(url).toBe('/api/v1/operations')
    expect(init.method ?? 'GET').toBe('GET')
    expect(init.body).toBeUndefined()
  })

  it('returns the operations list', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, { operations }))

    await expect(getOperations()).resolves.toEqual(operations)
  })

  it('returns an empty list when the backend has no operations', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, { operations: [] }))

    await expect(getOperations()).resolves.toEqual([])
  })

  it('throws a backend ApiError for an error envelope', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(500, { error: { code: 'internal_error', message: 'Something went wrong.' } }),
    )

    const err = await expectApiError(getOperations())
    expect(err.kind).toBe('backend')
    expect(err.status).toBe(500)
    expect(err.code).toBe('internal_error')
    expect(err.message).toBe('Something went wrong.')
  })

  it('throws a network ApiError when fetch rejects', async () => {
    const cause = new TypeError('Failed to fetch')
    fetchMock.mockRejectedValue(cause)

    const err = await expectApiError(getOperations())
    expect(err.kind).toBe('network')
    expect(err.status).toBeUndefined()
    expect(err.code).toBeUndefined()
    expect(err.message).not.toBe('')
    expect(err.cause).toBe(cause)
  })

  it('throws an unexpected ApiError for a 502 with an HTML body', async () => {
    fetchMock.mockResolvedValue(textResponse(502, proxyErrorPage))

    const err = await expectApiError(getOperations())
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(502)
    expect(err.code).toBeUndefined()
    expect(err.message).not.toBe('')
  })

  it.each([
    ['missing operations field', {}],
    ['operations is not an array', { operations: 'add' }],
    ['operation without arity', { operations: [{ name: 'add' }] }],
    ['operation with non-string name', { operations: [{ name: 1, arity: 2 }] }],
    ['operation with non-number arity', { operations: [{ name: 'add', arity: '2' }] }],
    // Arity must be a positive integer: the UI builds Array(arity) from it,
    // which throws RangeError for negative or fractional lengths.
    ['operation with zero arity', { operations: [{ name: 'add', arity: 0 }] }],
    ['operation with negative arity', { operations: [{ name: 'add', arity: -1 }] }],
    ['operation with fractional arity', { operations: [{ name: 'add', arity: 1.5 }] }],
    ['one bad operation among valid ones', { operations: [{ name: 'add', arity: 2 }, { name: 'sqrt', arity: -1 }] }],
    ['body is null', null],
  ])('throws an unexpected ApiError for a 2xx with a malformed body (%s)', async (_, body) => {
    fetchMock.mockResolvedValue(jsonResponse(200, body))

    const err = await expectApiError(getOperations())
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(200)
  })

  it('accepts unary and binary arities', async () => {
    const ops = [
      { name: 'sqrt', arity: 1 },
      { name: 'add', arity: 2 },
    ]
    fetchMock.mockResolvedValue(jsonResponse(200, { operations: ops }))

    await expect(getOperations()).resolves.toEqual(ops)
  })

  it('reports the actual 2xx status for a malformed body', async () => {
    fetchMock.mockResolvedValue(jsonResponse(201, { unexpected: true }))

    const err = await expectApiError(getOperations())
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(201)
  })

  it('throws an unexpected ApiError with status 204 for an empty response', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }))

    const err = await expectApiError(getOperations())
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(204)
  })

  it('throws an unexpected ApiError for a 2xx with a non-JSON body', async () => {
    fetchMock.mockResolvedValue(textResponse(200, '<html></html>'))

    const err = await expectApiError(getOperations())
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(200)
  })
})

describe('calculate', () => {
  it('sends POST to /api/v1/calculate with a JSON body', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(200, { operation: 'divide', operands: [10, 2], result: 5 }),
    )

    await calculate('divide', [10, 2])

    const { url, init } = lastCall()
    expect(url).toBe('/api/v1/calculate')
    expect(init.method).toBe('POST')
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
    expect(JSON.parse(String(init.body))).toEqual({ operation: 'divide', operands: [10, 2] })
  })

  it('sends a single operand for a unary operation', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, { operation: 'sqrt', operands: [9], result: 3 }))

    await calculate('sqrt', [9])

    const { init } = lastCall()
    expect(JSON.parse(String(init.body))).toEqual({ operation: 'sqrt', operands: [9] })
  })

  it('returns the calculation result', async () => {
    const body = { operation: 'divide', operands: [10, 2], result: 5 }
    fetchMock.mockResolvedValue(jsonResponse(200, body))

    await expect(calculate('divide', [10, 2])).resolves.toEqual(body)
  })

  it('returns a raw IEEE-754 result unchanged (formatting is a UI concern)', async () => {
    const body = { operation: 'add', operands: [0.1, 0.2], result: 0.30000000000000004 }
    fetchMock.mockResolvedValue(jsonResponse(200, body))

    const res = await calculate('add', [0.1, 0.2])
    expect(res.result).toBe(0.30000000000000004)
  })

  it.each([
    [400, 'invalid_operand_count', 'Operation requires 2 operands.'],
    [400, 'unknown_operation', 'Unknown operation.'],
    [422, 'division_by_zero', 'Division by zero is undefined.'],
    [422, 'negative_sqrt', 'Square root of a negative number is undefined.'],
  ])(
    'throws a backend ApiError for a %d %s envelope, keeping the backend message',
    async (status, code, message) => {
      fetchMock.mockResolvedValue(jsonResponse(status, { error: { code, message } }))

      const err = await expectApiError(calculate('divide', [1, 0]))
      expect(err.kind).toBe('backend')
      expect(err.status).toBe(status)
      expect(err.code).toBe(code)
      expect(err.message).toBe(message)
    },
  )

  it('throws a network ApiError when fetch rejects', async () => {
    const cause = new TypeError('Failed to fetch')
    fetchMock.mockRejectedValue(cause)

    const err = await expectApiError(calculate('add', [1, 2]))
    expect(err.kind).toBe('network')
    expect(err.status).toBeUndefined()
    expect(err.code).toBeUndefined()
    expect(err.message).not.toBe('')
    expect(err.cause).toBe(cause)
  })

  it('throws an unexpected ApiError for a 502 with an HTML body', async () => {
    fetchMock.mockResolvedValue(textResponse(502, proxyErrorPage))

    const err = await expectApiError(calculate('add', [1, 2]))
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(502)
    expect(err.code).toBeUndefined()
    expect(err.message).not.toBe('')
  })

  it.each([
    ['error envelope with non-string code', { error: { code: 42, message: 'x' } }],
    ['error envelope without message', { error: { code: 'division_by_zero' } }],
    ['JSON body that is not an envelope', { message: 'bad request' }],
  ])('throws an unexpected ApiError for a 4xx with a malformed envelope (%s)', async (_, body) => {
    fetchMock.mockResolvedValue(jsonResponse(400, body))

    const err = await expectApiError(calculate('add', [1, 2]))
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(400)
    expect(err.code).toBeUndefined()
  })

  it.each([
    ['missing result', { operation: 'add', operands: [1, 2] }],
    ['result is a string', { operation: 'add', operands: [1, 2], result: '3' }],
    ['result is null', { operation: 'add', operands: [1, 2], result: null }],
    ['operation is missing', { operands: [1, 2], result: 3 }],
    ['operands is not an array', { operation: 'add', operands: '1,2', result: 3 }],
    ['operands contains a non-number', { operation: 'add', operands: [1, '2'], result: 3 }],
  ])('throws an unexpected ApiError for a 2xx with a malformed body (%s)', async (_, body) => {
    fetchMock.mockResolvedValue(jsonResponse(200, body))

    const err = await expectApiError(calculate('add', [1, 2]))
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(200)
  })

  it('throws an unexpected ApiError for a 2xx with a non-JSON body', async () => {
    fetchMock.mockResolvedValue(textResponse(200, 'OK', 'text/plain'))

    const err = await expectApiError(calculate('add', [1, 2]))
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(200)
  })

  it('reports the actual 2xx status for a malformed body', async () => {
    fetchMock.mockResolvedValue(jsonResponse(201, { operation: 'add', operands: [1, 2] }))

    const err = await expectApiError(calculate('add', [1, 2]))
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(201)
  })

  it('throws an unexpected ApiError with status 204 for an empty response', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }))

    const err = await expectApiError(calculate('add', [1, 2]))
    expect(err.kind).toBe('unexpected')
    expect(err.status).toBe(204)
  })
})
