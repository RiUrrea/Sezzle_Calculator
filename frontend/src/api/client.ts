export const API_BASE = '/api/v1'

export interface Operation {
  name: string
  arity: number
}

export interface CalculationResult {
  operation: string
  operands: number[]
  result: number
}

export type ApiErrorKind = 'backend' | 'network' | 'unexpected'

interface ApiErrorOptions {
  status?: number
  code?: string
  cause?: unknown
}

export class ApiError extends Error {
  readonly kind: ApiErrorKind
  readonly status: number | undefined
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

export async function getOperations(): Promise<Operation[]> {
  const { status, body } = await request('/operations')
  if (!isRecord(body) || !Array.isArray(body.operations) || !body.operations.every(isOperation)) {
    throw unexpected(status)
  }
  return body.operations
}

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

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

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