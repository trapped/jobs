import { useEffect, useRef, useState, type ReactNode } from 'react'
import { ArrowUpRight, Check, ChevronDown, CircleAlert, LoaderCircle, X } from 'lucide-react'
import { company, initials, reason, type Listing } from './model'

export function Modal({
  title,
  children,
  close,
  wide = false,
}: {
  title: string
  children: ReactNode
  close: () => void
  wide?: boolean
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current
    dialog?.showModal()
    return () => dialog?.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-label={title}
      className={wide ? 'wide' : ''}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
    >
      <header className="dialogHead">
        <h2>{title}</h2>
        <button className="icon" aria-label="Close dialog" onClick={close}>
          <X />
        </button>
      </header>
      {children}
    </dialog>
  )
}

export function Choice<T extends string>({
  value,
  options,
  onChange,
  label,
  labels,
  disabled = false,
}: {
  value: T
  options: readonly T[]
  onChange: (x: T) => void
  label: string
  labels?: Partial<Record<T, string>>
  disabled?: boolean
}) {
  return (
    <label className="field">
      {label}
      <span className="selectBox">
        <select
          disabled={disabled}
          value={value}
          onChange={(e) => {
            const x = options.find((o) => o === e.target.value)
            if (x !== undefined) onChange(x)
          }}
        >
          {options.map((o) => (
            <option key={o} value={o}>
              {labels?.[o] ?? o.charAt(0).toUpperCase() + o.slice(1)}
            </option>
          ))}
        </select>
        <ChevronDown />
      </span>
    </label>
  )
}

export function Field({
  label,
  value,
  onChange,
  placeholder,
  required = false,
  max = 180,
  rows = 0,
  type = 'text',
  hint,
}: {
  label: string
  value: string
  onChange: (x: string) => void
  placeholder?: string
  required?: boolean
  max?: number
  rows?: number
  type?: string
  hint?: string
}) {
  const props = { value, required, maxLength: max, placeholder }
  return (
    <label className="field">
      {label}
      {rows > 0 ? (
        <textarea rows={rows} {...props} onChange={(e) => onChange(e.target.value)} />
      ) : (
        <input type={type} {...props} onChange={(e) => onChange(e.target.value)} />
      )}
      {hint && <small>{hint}</small>}
    </label>
  )
}
export function Switch({
  checked,
  onChange,
  children,
  disabled = false,
}: {
  checked: boolean
  onChange: (v: boolean) => void
  children: ReactNode
  disabled?: boolean
}) {
  return (
    <label className="check">
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span>
        <Check />
      </span>
      {children}
    </label>
  )
}
export function useTask() {
  const [pending, setPending] = useState(false),
    [error, setError] = useState('')
  const busy = useRef(false)
  function run(fn: () => Promise<void>) {
    if (busy.current) return
    busy.current = true
    setPending(true)
    setError('')
    void fn()
      .catch((e: unknown) => setError(reason(e)))
      .finally(() => {
        busy.current = false
        setPending(false)
      })
  }
  return { run, pending, error, clear: () => setError('') }
}
export function ErrorNote({ message }: { message: string }) {
  return message ? (
    <p className="error" role="alert">
      <CircleAlert />
      {message}
    </p>
  ) : null
}
export function Spinner() {
  return <LoaderCircle aria-label="Loading" className="spin" />
}
export function Badge({ job }: { job: Listing }) {
  const s = company(job)
  const hue = Array.from(s).reduce((n, c) => n + c.charCodeAt(0) * 13, 0) % 7
  return (
    <span aria-hidden className={'monogram shade' + hue}>
      {initials(s)}
    </span>
  )
}
export function SourceLink({ url, children }: { url: string; children: ReactNode }) {
  if (!url.startsWith('https://')) return null
  return (
    <a href={url} rel="noreferrer noopener" target="_blank">
      {children}
      <ArrowUpRight />
    </a>
  )
}
