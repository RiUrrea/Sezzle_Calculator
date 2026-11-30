import { useEffect, useId, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { ApiError, calculate, getOperations } from '../api/client'
import type { Operation } from '../api/client'
import { formatResult } from '../lib/formatResult'
import { operandLabels, operationLabel } from '../lib/operationLabels'
import { parseOperand } from '../lib/parseOperand'
import type { ParseError } from '../lib/parseOperand'

const FIELD_ERROR_MESSAGES: Record<ParseError, string> = {
  empty: 'Enter a number.',
  invalid: 'Enter a valid number, like 12, -3.5 or 1e3.',
  not_finite: 'This number is too large.',
}

// Fallback for anything that isn't an ApiError, so internal error text is never shown.
const GENERIC_ERROR_MESSAGE = 'Something went wrong. Please try again.'

/**
 * Calculator form. Loads the operations from the API (with Retry on failure),
 * renders one input per operand, validates input client-side, and shows the
 * formatted result or the error message returned by the API client.
 */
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
  // Id of the newest calculation request. Every submit and every edit bumps it,
  // so a response whose id no longer matches is stale and gets ignored. A ref,
  // not state: it must not trigger renders and must be current inside awaits.
  const latestRequest = useRef(0)
  // Unique id prefix so label/aria-describedby links work with several instances.
  const idPrefix = useId()

  // Bumping loadAttempt (Retry) re-runs this effect. `active` drops the
  // response if the effect was cleaned up first (unmount, StrictMode re-run).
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

  // Called on any input or operation change: the in-flight request (if any) no
  // longer matches the form, so invalidate it, re-enable submit, and clear the
  // stale result or error.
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
    // Resize to the new arity: keeps leading values, drops extras (binary -> sqrt
    // never sends the second operand), and pads new inputs with ''.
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

    // Validate every field at once so all errors are shown together; the API
    // is only called when all operands parse.
    const operands: number[] = []
    const errors: (string | null)[] = []
    for (const value of values) {
      const parsed = parseOperand(value)
      if (parsed.ok) {
        operands.push(parsed.value)
        errors.push(null)
      } else {
        errors.push(FIELD_ERROR_MESSAGES[parsed.error])
      }
    }
    setFieldErrors(errors)
    if (errors.some((e) => e !== null)) return

    const requestId = ++latestRequest.current
    setPending(true)
    setResult(null)
    setCalcError(null)

    // Each branch checks the id: if the form changed while awaiting, this
    // request was superseded and must not touch the UI.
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
      <div className="calculator">
        <p role="alert" className="error">
          {loadError}
        </p>
        <button type="button" onClick={handleRetry}>
          Retry
        </button>
      </div>
    )
  }

  if (operations === null) {
    return (
      <div className="calculator">
        <p>Loading operations…</p>
      </div>
    )
  }

  if (operations.length === 0) {
    return (
      <div className="calculator">
        <p>No operations available.</p>
      </div>
    )
  }

  const current = operations.find((o) => o.name === selected)
  const labels = current ? operandLabels(current.name, current.arity) : []

  return (
    <div className="calculator">
      <form onSubmit={handleSubmit} noValidate>
        <div className="field">
          <label htmlFor={`${idPrefix}-operation`}>Operation</label>
          <select id={`${idPrefix}-operation`} value={selected} onChange={(e) => handleOperationChange(e.target.value)}>
            {operations.map((op) => (
              <option key={op.name} value={op.name}>
                {operationLabel(op.name)}
              </option>
            ))}
          </select>
        </div>

        {labels.map((label, i) => {
          const inputId = `${idPrefix}-operand-${i}`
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

      {/* Always rendered (empty until there is a result) so screen readers
          are already tracking the live region when the value appears. */}
      <div role="status" aria-label="Result" aria-live="polite" className="result">
        {result !== null && <span title={String(result)}>{formatResult(result)}</span>}
      </div>

      {calcError !== null && (
        <p role="alert" className="error">
          {calcError}
        </p>
      )}
    </div>
  )
}