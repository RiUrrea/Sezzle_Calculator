/** Base path of the versioned backend API (same origin; proxied by Vite/nginx). */
export const API_BASE = '/api/v1'

/** An operation supported by the backend and how many operands it takes. */
export interface Operation {
  name: string
  arity: number
}

/** Successful response of POST /calculate. `result` is the raw IEEE-754 value. */
export interface CalculationResult {
  operation: string
  operands: number[]
  result: number
}

/**
 * - `backend`: the server answered with the JSON error envelope.
 * - `network`: the request never got a response (fetch rejected).
 * - `unexpected`: a response arrived but isn't the expected shape
 *   (e.g. a proxy's 502 HTML page, or a 2xx body that fails validation).
 */
export type ApiErrorKind = 'backend' | 'network' | 'unexpected'

interface ApiErrorOptions {
  status?: number
  code?: string
  cause?: unknown
}

/**
 * The only error the client throws. `message` is always safe to show the user:
 * the backend's message for `backend`, the client's own text otherwise.
 */
export class ApiError extends Error {
  readonly kind: ApiErrorKind
  /** HTTP status; undefined for `network`. */
  readonly status: number | undefined
  /** Stable backend error code (e.g. "division_by_zero"); only set for `backend`. */
  readonly code: string | undefined

  constructor(kind: ApiErrorKind, message: string, options: ApiErrorOptions = {}) {
    super(message, { cause: options.cause })
    this.name = 'ApiError'
    this.kind = kind
    this.status = options.status
    this.code = options.code
  }
}

const NETWORK_MESSAGE = 'Could not reach the server. Check your connection and try again.'
const UNEXPECTED_MESSAGE = 'The server returned an unexpected response. Please try again.'

/** Fetches the supported operations. Throws {@link ApiError} on failure. */
export async function getOperations(): Promise<Operation[]> {
  const { status, body } = await request('/operations')
  if (!isRecord(body) || !Array.isArray(body.operations) || !body.operations.every(isOperation)) {
    throw unexpected(status)
  }
  return body.operations
}

/** Asks the backend to compute an operation. Throws {@link ApiError} on failure. */
export async function calculate(operation: string, operands: number[]): Promise<CalculationResult> {
  const { status, body } = await request('/calculate', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ operation, operands }),
  })
  if (!isCalculationResult(body)) {
    throw unexpected(status)
  }
  return body
}

// Sends the request and classifies failures into the three ApiError kinds.
// On success it returns the parsed JSON body still untyped: each caller
// validates it with its own type guard.
async function request(path: string, init?: RequestInit): Promise<{ status: number; body: unknown }> {
  let response: Response
  try {
    response = await fetch(API_BASE + path, init)
  } catch (cause) {
    throw new ApiError('network', NETWORK_MESSAGE, { cause })
  }

  const body = await readJson(response)

  if (!response.ok) {
    if (isErrorEnvelope(body)) {
      throw new ApiError('backend', body.error.message, {
        status: response.status,
        code: body.error.code,
      })
    }
    throw unexpected(response.status)
  }
  if (body === undefined) {
    throw unexpected(response.status)
  }
  return { status: response.status, body }
}

// Returns undefined for a missing or non-JSON body instead of throwing, so the
// caller can classify it as an unexpected response.
async function readJson(response: Response): Promise<unknown> {
  try {
    return await response.json()
  } catch {
    return undefined
  }
}

function unexpected(status: number): ApiError {
  return new ApiError('unexpected', UNEXPECTED_MESSAGE, { status })
}

// Type guards: response JSON is `unknown` until checked. Hand-written instead
// of a schema library because the API surface is three small shapes.

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

// Arity must be a positive integer: the UI renders one input per operand and
// Array(n) throws for negative or fractional lengths.
function isOperation(value: unknown): value is Operation {
  return (
    isRecord(value) &&
    typeof value.name === 'string' &&
    typeof value.arity === 'number' &&
    Number.isInteger(value.arity) &&
    value.arity >= 1
  )
}

function isCalculationResult(value: unknown): value is CalculationResult {
  return (
    isRecord(value) &&
    typeof value.operation === 'string' &&
    Array.isArray(value.operands) &&
    value.operands.every((n) => typeof n === 'number') &&
    typeof value.result === 'number'
  )
}

function isErrorEnvelope(value: unknown): value is { error: { code: string; message: string } } {
  return (
    isRecord(value) &&
    isRecord(value.error) &&
    typeof value.error.code === 'string' &&
    typeof value.error.message === 'string'
  )
}
