import { boundarySchemas } from './boundaries.generated'
import type { Schema } from './model'

// Only the schema keywords accepted by codegen/generate.ts occur here.
// Decode untrusted JSON without eval or an unsafe type assertion.
type Shape = {
  readonly type?: string
  readonly $ref?: string
  readonly items?: Shape
  readonly minItems?: number
  readonly maxItems?: number
  readonly minimum?: number
  readonly maximum?: number
  readonly properties?: Readonly<Record<string, Shape>>
  readonly required?: readonly string[]
  readonly additionalProperties?: boolean
  readonly minLength?: number
  readonly maxLength?: number
  readonly pattern?: string
  readonly enum?: readonly string[]
  readonly format?: string
}
const shapes: Readonly<Record<string, Shape>> = boundarySchemas
function record(v: unknown): v is Record<string, unknown> {
  return !!v && typeof v === 'object' && !Array.isArray(v)
}
function calendarDate(s: string) {
  if (!/^\d{4}-\d\d-\d\d$/.test(s)) return false
  const date = new Date(s + 'T00:00:00Z')
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === s
}
function valid(s: Shape | undefined, v: unknown): boolean {
  if (!s) return false
  if (s.$ref) return valid(shapes[s.$ref.replace('#/components/schemas/', '')], v)
  switch (s.type ?? '') {
    case 'object':
      return (
        record(v) &&
        (!s.required || s.required.every((k) => Object.hasOwn(v, k))) &&
        Object.entries(v).every(([k, item]) => valid(s.properties?.[k], item))
      )
    case 'array':
      return (
        Array.isArray(v) &&
        v.length >= (s.minItems ?? 0) &&
        v.length <= (s.maxItems ?? Infinity) &&
        v.every((item: unknown) => valid(s.items, item))
      )
    case 'string': {
      if (typeof v !== 'string') return false
      const length = Array.from(v).length
      return (
        length >= (s.minLength ?? 0) &&
        length <= (s.maxLength ?? Infinity) &&
        (!s.enum || s.enum.includes(v)) &&
        (!s.pattern || new RegExp(s.pattern).test(v)) &&
        (s.format !== 'date' || calendarDate(v))
      )
    }
    case 'integer':
    case 'number':
      return (
        typeof v === 'number' &&
        Number.isFinite(v) &&
        (s.type === 'number' || Number.isSafeInteger(v)) &&
        v >= (s.minimum ?? -Infinity) &&
        v <= (s.maximum ?? Infinity)
      )
    case 'boolean':
      return typeof v === 'boolean'
    default:
      return false
  }
}
export function conforms<K extends keyof typeof boundarySchemas>(
  name: K,
  value: unknown,
): value is Schema[K] {
  return valid(shapes[name], value)
}
