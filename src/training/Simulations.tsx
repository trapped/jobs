import { useState } from 'react'
import { ChevronDown, RotateCcw, SlidersHorizontal } from 'lucide-react'
import { Switch } from '../ui'
import './simulations.css'

// Each model uses a small worked example separate from the scored case.
// Nothing from exploring a model is stored on the attempt or sent to the coach.
const models = new Map([
  ['sd-queue', { title: 'Drain a queue', Demo: Queue }],
  ['sd-shards', { title: 'Distribute a hot key', Demo: Shards }],
  ['sd-global', { title: 'Partition a replica group', Demo: Quorum }],
  ['ai-attention', { title: 'Change a future token', Demo: Attention }],
  ['ai-serving', { title: 'Budget a KV cache', Demo: Cache }],
  ['ai-kernel', { title: 'Update a running softmax', Demo: Softmax }],
])

export function hasSimulation(id: string) {
  return models.has(id)
}

export function Simulation({ id }: { id: string }) {
  const [reset, restart] = useState(0)
  const model = models.get(id)
  if (!model) return null
  return (
    <details className="prepDisclosure simulation">
      <summary>
        <span className="inline">
          <SlidersHorizontal /> Try it · {model.title}
        </span>
        <ChevronDown />
      </summary>
      <div className="stack" role="group" aria-label={model.title}>
        <model.Demo key={reset} />
        <button className="text" onClick={() => restart(reset + 1)}>
          <RotateCcw /> Reset example
        </button>
      </div>
    </details>
  )
}

const number = (value: number) => value.toLocaleString('en-US', { maximumFractionDigits: 3 })

function Slider({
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

function Queue() {
  const [rate, setRate] = useState(120)
  // Fluid approximation with an initially empty queue and no retries.
  const spike = Math.max(0, 150 - rate) * 60
  const rest = Math.max(0, spike + (100 - rate) * 120)
  const drain = spike === 0 ? 0 : rate > 100 ? spike / (rate - 100) : Infinity
  const end = 130 + Math.min(120, drain) * 1.5
  const ceiling = Math.max(2000, Math.ceil(Math.max(spike, rest) / 1000) * 1000)
  const y = (v: number) => 110 - (88 * v) / ceiling
  const path = `M40 110 L130 ${y(spike)} L${end} ${y(rest)} H310`
  return (
    <>
      <p>
        Start empty. For one minute 150 jobs arrive each second, then 100 per second. Assume steady processing
        and no retries. What rate clears the queue by minute three?
      </p>
      <Slider label="Jobs processed per second" min={60} max={170} step={5} value={rate} set={setRate} />
      <svg
        className="queuePlot"
        role="img"
        aria-label={`Queue depth. ${spike} jobs at one minute. ${rest} jobs at three minutes.`}
        viewBox="-12 0 334 136"
      >
        <path d="M40 22H310 M40 110H310" stroke="#cfdaeb" />
        <path d={path + ' V110 H40 Z'} fill="#e1ecff" />
        <path d="M130 22V110" stroke="#6180b6" strokeDasharray="3 3" />
        <path d={path} fill="none" stroke="#2452cb" strokeWidth="2.5" />
        <circle cx="130" cy={y(spike)} r="3.5" fill="#2452cb" />
        <text x="34" y="26" textAnchor="end">
          {number(ceiling)}
        </text>
        <text x="34" y="112" textAnchor="end">
          0
        </text>
        <text x="40" y="130">
          Start
        </text>
        <text x="130" y="130" textAnchor="middle">
          1 min
        </text>
        <text x="310" y="130" textAnchor="end">
          3 min
        </text>
        <text x="40" y="13">
          Queued jobs
        </text>
      </svg>
      <p role="status">
        <strong>
          {number(spike)} jobs at 1 min · {number(rest)} at 3 min.
        </strong>{' '}
        {!spike
          ? 'No backlog builds.'
          : rate < 100
            ? `The queue keeps growing by ${100 - rate} jobs/s.`
            : rate === 100
              ? 'New arrivals take all capacity. The backlog never shrinks.'
              : `With ${rate - 100} jobs/s to spare, the backlog clears ${number(drain)} s after the spike ends.`}
      </p>
    </>
  )
}

function Shards() {
  const [stripes, setStripes] = useState(1)
  const [hot, setHot] = useState(1800)
  const peak = 300 + hot / stripes
  return (
    <>
      <p>
        Four shards each handle 300 background writes/s and can sustain 1,000 in total per shard. Spread a
        busy customer evenly across distinct shards. How few stripes avoid overload?
      </p>
      <Slider label="Customer writes per second" min={600} max={3000} step={300} value={hot} set={setHot} />
      <Slider label="Stripes" min={1} max={4} value={stripes} set={setStripes} />
      <div className="loadPlot">
        {[1, 2, 3, 4].map((n) => {
          const load = n <= stripes ? peak : 300
          return (
            <div key={n}>
              <span>Shard {n}</span>
              <div className="loadTrack" aria-hidden>
                <div className={load > 1000 ? 'over' : ''} style={{ width: load / 33 + '%' }} />
              </div>
              <strong>{number(load)}/s</strong>
            </div>
          )
        })}
      </div>
      <p role="status">
        <strong>
          {peak > 1000 ? `Over by ${number(peak - 1000)} writes/s on each busy shard.` : 'All shards fit.'}
        </strong>{' '}
        A customer-wide read now visits {stripes} {stripes === 1 ? 'shard' : 'shards'}. A device lookup with
        the routing key still visits one.
      </p>
    </>
  )
}

function Quorum() {
  const [split, cut] = useState(true)
  const [down, fail] = useState<string[]>([])
  const a = ['A1', 'A2', 'A3']
  const b = ['B1', 'B2']
  const count = (group: string[]) => group.filter((id) => !down.includes(id)).length
  const left = count(a),
    right = count(b)
  const largest = split ? Math.max(left, right) : left + right
  return (
    <>
      <p>
        Five voters need three for a majority. Select a voter to stop or restart it. Stop A1, then reconnect
        the sites. Which voters can still agree on a new write?
      </p>
      <Switch checked={split} onChange={cut}>
        Cut the link between sites
      </Switch>
      <div className="voterGroups">
        {[a, b].map((group, i) => (
          <div key={i}>
            <strong>Site {i === 0 ? 'A' : 'B'}</strong>
            <div>
              {group.map((id) => {
                const off = down.includes(id)
                return (
                  <button
                    key={id}
                    aria-pressed={!off}
                    onClick={() => fail(off ? down.filter((v) => v !== id) : [...down, id])}
                  >
                    {id}
                    <span>{off ? 'Down' : 'Up'}</span>
                  </button>
                )
              })}
            </div>
          </div>
        ))}
      </div>
      <p role="status">
        <strong>
          {largest >= 3
            ? split
              ? 'Site A has a majority.'
              : 'The connected sites have a majority.'
            : 'No majority.'}
        </strong>{' '}
        The largest connected group has {largest} of 5 voters. Failures leave the configured majority at
        three.
      </p>
      <small>
        A majority makes progress possible. The protocol still needs a valid leader and durable replication.
      </small>
    </>
  )
}

function Attention() {
  const [mask, setMask] = useState(true)
  const [future, setFuture] = useState(10)
  const values = [2, 6, future]
  function row(query: number) {
    // All unmasked logits are zero, so the softmax is uniform over visible keys.
    const weights = values.map((_, key) => (mask ? (key > query ? 0 : 1 / (query + 1)) : 1 / values.length))
    const result = values.reduce((sum, v, index) => sum + v * (weights[index] ?? 0), 0)
    return { weights, result }
  }
  return (
    <>
      <p>
        All three attention scores start at zero in each row. Change the last value. Can the query at position
        1 see the future? Try both mask settings.
      </p>
      <Slider label="Value at position 2" min={-10} max={30} value={future} set={setFuture} />
      <Switch checked={mask} onChange={setMask}>
        Mask future keys before softmax
      </Switch>
      <table className="modelTable">
        <caption>Weights by key · values [2, 6, {future}]</caption>
        <thead>
          <tr>
            <th scope="col">Query</th>
            <th scope="col">K0</th>
            <th scope="col">K1</th>
            <th scope="col">K2</th>
            <th scope="col">Output</th>
          </tr>
        </thead>
        <tbody>
          {values.map((_, i) => {
            const { weights, result } = row(i)
            return (
              <tr key={i}>
                <th scope="row">Q{i}</th>
                {weights.map((w, k) => (
                  <td
                    key={k}
                    className={w === 1 ? 'full' : w === 0 ? 'masked' : w === 0.5 ? 'half' : 'third'}
                  >
                    {w === 1 / 3 ? '⅓' : w === 0.5 ? '½' : w}
                  </td>
                ))}
                <td>
                  <strong>{number(result)}</strong>
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
      <p role="status">
        <strong>Output at position 1 is {number(row(1).result)}.</strong>{' '}
        {mask
          ? 'Only the first two keys contribute. Their mean stays at 4.'
          : 'Every key gets a third of the weight, so the last value leaks into earlier outputs.'}
      </p>
    </>
  )
}

function Cache() {
  const [length, setLength] = useState(1024)
  const [count, setCount] = useState(8)
  const per = (2048 * length) / 2 ** 20
  const used = per * count
  const budget = 32
  const room = Math.floor(budget / per)
  return (
    <>
      <p>
        Use 2,048 bytes per token from the four-layer example. The cache has 32 MiB to itself. Assume equal
        lengths, independent sequences and no allocator overhead. How many fit at 3,072 tokens?
      </p>
      <Slider
        label="Cached tokens per sequence"
        min={256}
        max={4096}
        step={256}
        value={length}
        set={setLength}
      />
      <Slider label="Concurrent sequences" min={1} max={16} value={count} set={setCount} />
      <div className="memoryPlot">
        <div className="cacheBlocks" aria-hidden>
          {Array.from({ length: count }, (_, i) => (
            <span
              key={i}
              className={i >= room ? 'over' : ''}
              style={{ width: (per / Math.max(used, budget)) * 100 + '%' }}
            />
          ))}
        </div>
        <span>
          {number(count)} × {number(per)} MiB = {number(used)} MiB
        </span>
      </div>
      <p role="status">
        <strong>
          {used > budget ? `${number(used - budget)} MiB over budget.` : `${number(budget - used)} MiB free.`}
        </strong>{' '}
        The ideal cache limit is {room} sequences. Throughput and latency can set a lower practical limit.
      </p>
    </>
  )
}

function Softmax() {
  const [power, setPower] = useState(1)
  const [rescale, setRescale] = useState(true)
  const score = power * Math.LN2
  const max = Math.max(0, score)
  const factor = rescale ? Math.exp(-max) : 1
  const weight = Math.exp(score - max)
  const mass = 2 * factor + weight
  const total = 6 * factor + 6 * weight
  const batch = (6 + 6 * 2 ** power) / (2 + 2 ** power)
  return (
    <>
      <p>
        Start with scores [0, 0] and values [2, 4]. Append score k × ln 2 with value 6. Turn rescaling off.
        When does the running result diverge from a single softmax?
      </p>
      <Slider label="Score multiplier k" min={-3} max={6} value={power} set={setPower} />
      <Switch checked={rescale} onChange={setRescale}>
        Rescale previous contributions
      </Switch>
      <table className="modelTable">
        <caption>
          Running maximum {number(max)} · carry factor {number(factor)}
        </caption>
        <thead>
          <tr>
            <th scope="col">Step</th>
            <th scope="col">Mass ℓ</th>
            <th scope="col">Sum a</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <th scope="row">First block</th>
            <td>2</td>
            <td>6</td>
          </tr>
          <tr>
            <th scope="row">Carry over</th>
            <td>{number(2 * factor)}</td>
            <td>{number(6 * factor)}</td>
          </tr>
          <tr>
            <th scope="row">Add last token</th>
            <td>{number(mass)}</td>
            <td>{number(total)}</td>
          </tr>
        </tbody>
      </table>
      <p role="status">
        <strong>
          Running {number(total / mass)} · Batch {number(batch)}.
        </strong>{' '}
        {max === 0
          ? 'The maximum stays at zero. No change of scale is needed.'
          : rescale
            ? 'Both old terms use the new scale. Dividing a by ℓ matches the batch result.'
            : 'The maximum rose. Old contributions have too much weight. Multiply both by exp(0 − m).'}
      </p>
    </>
  )
}
