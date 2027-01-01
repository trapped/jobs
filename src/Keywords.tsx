import { useState } from 'react'
import { boundarySchemas } from './boundaries.generated'
import type { Filter } from './model'
import { Field, Modal, Switch } from './ui'

const examples = [
  { name: 'Product design', query: 'title:((product OR UX) AND design*) -intern' },
  { name: 'Data analysis', query: 'title:((data OR business) AND analyst*)' },
  { name: 'Customer support', query: 'title:(support OR "customer success") AND (email OR chat)' },
]

export function Keywords({
  filter,
  close,
  save,
}: {
  filter: Filter
  close: () => void
  save: (f: Filter) => void
}) {
  const [role, edit] = useState(filter.role)
  const [exact, toggle] = useState(!!filter.exact)
  const [titleOnly, scope] = useState(!!filter.titleOnly)
  return (
    <Modal title="Search keywords" close={close}>
      <form
        className="modalForm"
        onSubmit={(e) => {
          e.preventDefault()
          save({
            ...filter,
            role: role.trim().replace(/\s*\n\s*/g, ' '),
            exact,
            titleOnly,
            assist: exact ? false : filter.assist,
          })
        }}
      >
        <div className="body stack">
          <Field
            label="Keyword expression"
            rows={4}
            max={boundarySchemas.Filter.properties.role.maxLength}
            value={role}
            onChange={edit}
            placeholder={'"product designer" OR (UX AND design*)'}
          />
          <Switch checked={exact} onChange={toggle}>
            Exact keywords
          </Switch>
          <Switch checked={titleOnly} onChange={scope}>
            Search titles only unless a field is specified
          </Switch>
          <p className="muted">
            Quotes and operators turn on exact matching automatically. Plain role searches can also find
            related jobs. Use commas for alternatives.
          </p>
          <dl className="syntax">
            <dt>
              <code>=sql</code> · <code>design*</code>
            </dt>
            <dd>A whole word or a word starting with a prefix</dd>
            <dt>
              <code>"product designer"</code>
            </dt>
            <dd>Consecutive words, ignoring case and accents</dd>
            <dt>
              <code>(product OR UX) AND design*</code>
            </dt>
            <dd>Group alternatives. Spaces between exact terms also mean AND.</dd>
            <dt>
              <code>-sales</code> · <code>NOT "sales lead"</code>
            </dt>
            <dd>Exclude a word or phrase</dd>
            <dt>
              <code>company:"Example Studio"</code>
            </dt>
            <dd>Limit a term or group to title, company, location or description.</dd>
            <dt>
              <code>place:Switzerland</code>
            </dt>
            <dd>Include country aliases and Swiss office names. Use location: for literal text.</dd>
          </dl>
          <div className="stack">
            <h3>Try an example</h3>
            <div className="actions">
              {examples.map((x) => (
                <button
                  type="button"
                  className="pill"
                  key={x.name}
                  onClick={() => {
                    edit(x.query)
                    toggle(true)
                    scope(true)
                  }}
                >
                  {x.name}
                </button>
              ))}
            </div>
          </div>
        </div>
        <footer>
          <button type="button" className="text" onClick={close}>
            Cancel
          </button>
          <button className="button primary">Apply keywords</button>
        </footer>
      </form>
    </Modal>
  )
}
