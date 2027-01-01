export const number = (value: number) => value.toLocaleString('en-US', { maximumFractionDigits: 3 })

export function Slider({
  label,
  min,
  max,
  step = 1,
  value,
  set,
}: {
  label: string
  min: number
  max: number
  step?: number
  value: number
  set: (value: number) => void
}) {
  return (
    <label className="modelSlider">
      <span>{label}</span>
      <strong aria-hidden>{number(value)}</strong>
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        onChange={(event) => set(event.target.valueAsNumber)}
      />
    </label>
  )
}
