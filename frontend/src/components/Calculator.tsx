import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { ApiError, calculate, getOperations } from '../api/client'
import type { Operation } from '../api/client'
import { formatResult } from '../lib/formatResult'
import { operandLabels, operationLabel } from '../lib/operationLabels'
import { parseOperand } from '../lib/parseOperand'
import type { ParseResult } from '../lib/parseOperand'

type ParseError = Extract<ParseResult, { ok: false }>['error']

const FIELD_ERROR_MESSAGES: Record<ParseError, string> = {
  empty: 'Enter a number.',
  invalid: 'Enter a valid number, like 12, -3.5 or 1e3.',
  not_finite: 'This number is too large.',
}

const GENERIC_ERROR_MESSAGE = 'Something went wrong. Please try again.'

export function Calculator() {
  const [operations, setOperations] = useState<Operation[] | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [loadAttempt, setLoadAttempt] = useState(0)
  const [selected, setSelected] = useState('')
  const [values, setValues] = useState<string[]>([])
  const [fieldErrors, setFieldErrors] = useState<(string | null)[]>([])
  const [result, setResult] = useState<number | null>(null)
  const [calcError, setCalcError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)
  const latestRequest = useRef(0)

  useEffect(() => {
    let active = true
    getOperations().then(
      (ops) => {
        if (!active) return
        setOperations(ops)
        if (ops.length > 0) {
          setSelected(ops[0].name)
          setValues(Array(ops[0].arity).fill(''))
        }
      },
      (err: unknown) => {
        if (!active) return
        setLoadError(err instanceof ApiError ? err.message : GENERIC_ERROR_MESSAGE)
      },
    )
    return () => {
      active = false
    }
  }, [loadAttempt])

  function handleRetry() {
    setLoadError(null)
    setLoadAttempt((n) => n + 1)
  }

  function supersedeRequest() {
    latestRequest.current++
    setPending(false)
    setResult(null)
    setCalcError(null)
  }

  function handleOperationChange(name: string) {
    const op = operations?.find((o) => o.name === name)
    if (!op) return
    setSelected(name)
    setValues((prev) => Array.from({ length: op.arity }, (_, i) => prev[i] ?? ''))
    setFieldErrors([])
    supersedeRequest()
  }

  function handleValueChange(index: number, value: string) {
    setValues((prev) => prev.map((v, i) => (i === index ? value : v)))
    setFieldErrors((prev) => prev.map((e, i) => (i === index ? null : e)))
    supersedeRequest()
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (pending) return

    const parsed = values.map(parseOperand)
    const errors = parsed.map((p) => (p.ok ? null : FIELD_ERROR_MESSAGES[p.error]))
    setFieldErrors(errors)
    if (errors.some((e) => e !== null)) return

    const operands = parsed.map((p) => (p.ok ? p.value : 0))
    const requestId = ++latestRequest.current
    setPending(true)
    setResult(null)
    setCalcError(null)

    try {
      const response = await calculate(selected, operands)
      if (requestId === latestRequest.current) {
        setResult(response.result)
      }
    } catch (err) {
      if (requestId === latestRequest.current) {
        setCalcError(err instanceof ApiError ? err.message : GENERIC_ERROR_MESSAGE)
      }
    } finally {
      if (requestId === latestRequest.current) {
        setPending(false)
      }
    }
  }

  if (loadError !== null) {
    return (
      <section className="calculator">
        <p role="alert" className="error">
          {loadError}
        </p>
        <button type="button" onClick={handleRetry}>
          Retry
        </button>
      </section>
    )
  }

  if (operations === null) {
    return (
      <section className="calculator">
        <p>Loading operations…</p>
      </section>
    )
  }

  const current = operations.find((o) => o.name === selected)
  const labels = current ? operandLabels(current.name, current.arity) : []

  return (
    <section className="calculator">
      <form onSubmit={handleSubmit} noValidate>
        <div className="field">
          <label htmlFor="operation">Operation</label>
          <select id="operation" value={selected} onChange={(e) => handleOperationChange(e.target.value)}>
            {operations.map((op) => (
              <option key={op.name} value={op.name}>
                {operationLabel(op.name)}
              </option>
            ))}
          </select>
        </div>

        {labels.map((label, i) => {
          const inputId = `operand-${i}`
          const errorId = `${inputId}-error`
          const error = fieldErrors[i] ?? null
          return (
            <div className="field" key={inputId}>
              <label htmlFor={inputId}>{label}</label>
              <input
                id={inputId}
                type="text"
                inputMode="decimal"
                autoComplete="off"
                value={values[i] ?? ''}
                onChange={(e) => handleValueChange(i, e.target.value)}
                aria-invalid={error ? true : undefined}
                aria-describedby={error ? errorId : undefined}
              />
              {error && (
                <p id={errorId} className="field-error">
                  {error}
                </p>
              )}
            </div>
          )
        })}

        <button type="submit" disabled={pending}>
          {pending ? 'Calculating…' : 'Calculate'}
        </button>
      </form>

      <div role="status" aria-label="Result" aria-live="polite" className="result">
        {result !== null && <span title={String(result)}>{formatResult(result)}</span>}
      </div>

      {calcError !== null && (
        <p role="alert" className="error">
          {calcError}
        </p>
      )}
    </section>
  )
}