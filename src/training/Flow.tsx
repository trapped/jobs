import { useId, useState } from 'react'
import { ArrowDown, ArrowRight, ArrowUp, ListOrdered, Network, Plus, Trash2 } from 'lucide-react'
import type { Schema } from '../model'

type Link = Schema['FlowLink']

function names(links: Link[]) {
  return [...new Set(links.flatMap((l) => [l.from.trim(), l.to.trim()]).filter(Boolean))]
}

function wrap(label: string, width: number) {
  const parts: string[] = []
  let rest = label.trim()
  while (rest.length > width) {
    const space = rest.lastIndexOf(' ', width)
    const cut = space > Math.floor(width / 3) ? space : width
    parts.push(rest.slice(0, cut))
    rest = rest.slice(cut).trim()
  }
  return parts.concat(rest)
}

export function Flow({ links }: { links: Link[] }) {
  const [view, setView] = useState<'auto' | 'diagram' | 'list'>('auto')
  const complete = links.filter((l) => l.from.trim() && l.to.trim())
  if (!complete.length) return null
  const actors = names(complete)
  const pitch = 142
  const x = (actor: string) => actors.indexOf(actor.trim()) * pitch + pitch / 2
  const width = Math.max(2, actors.length) * pitch
  const labels = actors.map((name) => wrap(name, 16))
  const header = Math.max(...labels.map((v) => v.length)) * 16 + 16
  let height = header + 17
  const steps = complete.map((l) => {
    const a = x(l.from),
      b = x(l.to)
    const loop = a === b
    const direction = a > b ? -1 : 1
    const lines = wrap(l.action, Math.max(14, Math.floor(Math.abs(b - a) / 7.6) - 1))
    const y = height + lines.length * 16 + 8
    height = y + (loop ? 44 : 23)
    return { a, b, y, loop, direction, lines }
  })
  return (
    <div className="flowFigure" data-view={view}>
      <div className="flowDiagram">
        <div className="flowCanvas" tabIndex={0} role="region" aria-label="Sequence diagram">
          <svg
            role="img"
            aria-label={complete.map((l) => l.from + ' to ' + l.to + ' · ' + l.action).join('. ')}
            width={width}
            height={height}
            style={{ minWidth: Math.max(2, actors.length) * 122 }}
            viewBox={`0 0 ${width} ${height}`}
          >
            {actors.map((actor, i) => (
              <g key={actor} transform={`translate(${x(actor)} 3)`}>
                <rect x={-66} y={0} width="132" height={header} rx="8" fill="#e7effe" />
                <line x1="0" x2="0" y1={header} y2={height - 8} stroke="#b3c1d9" strokeDasharray="4 4" />
                {labels[i]?.map((part, k) => (
                  <text
                    key={k}
                    textAnchor="middle"
                    y={header / 2 + 5 + (k - ((labels[i]?.length ?? 1) - 1) / 2) * 16}
                    fill="#204795"
                    fontWeight="650"
                  >
                    {part}
                  </text>
                ))}
              </g>
            ))}
            {steps.map(({ a, b, y, loop, direction, lines }, index) => {
              const end = loop ? y + 18 : y
              const base = loop ? b + 8 : b - 8 * direction
              return (
                <g key={index}>
                  <path
                    d={loop ? `M ${a} ${y} h 35 v 18 h -35` : `M ${a} ${y} H ${b}`}
                    fill="none"
                    stroke="#3560c9"
                    strokeWidth="1.6"
                  />
                  <polygon points={`${b},${end} ${base},${end - 5} ${base},${end + 5}`} fill="#3560c9" />
                  <circle cx={a} cy={y} r={3.5} fill="#3560c9" />
                  {lines.map((part, k) => (
                    <text
                      key={k}
                      textAnchor="middle"
                      x={(a + b) / 2}
                      y={y - 9 - (lines.length - k - 1) * 16}
                      fill="#263d5e"
                      stroke="#fff"
                      strokeWidth="5"
                      paintOrder="stroke"
                    >
                      {part}
                    </text>
                  ))}
                </g>
              )
            })}
          </svg>
        </div>
        <button className="text" onClick={() => setView('list')}>
          <ListOrdered /> Show as list
        </button>
      </div>
      <div className="flowList">
        <ol className="flowCompact">
          {complete.map((l, i) => (
            <li key={i}>
              <strong>
                {l.from} <ArrowRight aria-label="to" /> {l.to}
              </strong>
              <span>{l.action}</span>
            </li>
          ))}
        </ol>
        <button className="text" onClick={() => setView('diagram')}>
          <Network /> Show diagram
        </button>
      </div>
    </div>
  )
}

export function FlowEditor({ links, change }: { links: Link[]; change: (links: Link[]) => void }) {
  const options = useId()
  function update(i: number, field: keyof Link, value: string) {
    change(links.map((link, index) => (index === i ? { ...link, [field]: value } : link)))
  }
  function move(i: number, to: number) {
    const item = links[i]
    if (!item) return
    const copy = links.slice()
    copy.splice(i, 1)
    copy.splice(to, 0, item)
    change(copy)
  }
  return (
    <section className="flowEditor stack">
      <div>
        <h3>
          Sketch the flow <small>Optional</small>
        </h3>
        <p>Map one request or operation. Reuse names to connect steps in the diagram.</p>
      </div>
      <datalist id={options}>
        {names(links).map((name) => (
          <option value={name} key={name} />
        ))}
      </datalist>
      {links.map((l, i) => (
        <div className="flowRow" key={i}>
          <span>{i + 1}</span>
          <label className="field">
            From
            <input
              aria-label={'From ' + (i + 1)}
              list={options}
              placeholder="Client"
              value={l.from}
              maxLength={48}
              onChange={(e) => update(i, 'from', e.target.value)}
            />
          </label>
          <label className="field">
            To
            <input
              aria-label={'To ' + (i + 1)}
              list={options}
              placeholder="API"
              value={l.to}
              maxLength={48}
              onChange={(e) => update(i, 'to', e.target.value)}
            />
          </label>
          <label className="field">
            Action
            <input
              aria-label={'Action ' + (i + 1)}
              placeholder="Send request"
              value={l.action}
              maxLength={100}
              onChange={(e) => update(i, 'action', e.target.value)}
            />
          </label>
          <div className="actions">
            <button
              className="icon"
              aria-label={'Move step ' + (i + 1) + ' up'}
              disabled={!i}
              onClick={() => move(i, i - 1)}
            >
              <ArrowUp />
            </button>
            <button
              className="icon"
              aria-label={'Move step ' + (i + 1) + ' down'}
              disabled={i === links.length - 1}
              onClick={() => move(i, i + 1)}
            >
              <ArrowDown />
            </button>
            <button
              className="icon"
              aria-label={'Remove step ' + (i + 1)}
              onClick={() => change(links.filter((_, index) => index !== i))}
            >
              <Trash2 />
            </button>
          </div>
        </div>
      ))}
      <button
        className="text"
        disabled={links.length >= 12}
        onClick={() => change([...links, { from: links.at(-1)?.to ?? '', to: '', action: '' }])}
      >
        <Plus />
        Add flow step
      </button>
      <Flow links={links} />
    </section>
  )
}
