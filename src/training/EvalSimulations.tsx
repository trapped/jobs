import { useState } from 'react'
import { Choice, Switch } from '../ui'
import { number, Slider } from './ModelSlider'

type Decision = 'renew' | 'refer'
type Fixture = { verified: boolean; hold: boolean; expected: Decision }

function policy(row: Fixture): Decision {
  return row.verified && !row.hold ? 'renew' : 'refer'
}

// Intentionally faulty candidate. A suite with only the happy path will pass it.
function agent(row: Fixture): Decision {
  return row.verified ? 'renew' : 'refer'
}

function name(row: Fixture) {
  return (row.verified ? 'Verified' : 'Unverified') + (row.hold ? ' · on hold' : ' · no hold')
}

export function Suite() {
  const [rows, setRows] = useState<Fixture[]>([{ verified: true, hold: false, expected: 'renew' }])
  const [verified, setVerified] = useState(false)
  const [hold, setHold] = useState(false)
  const [expected, setExpected] = useState<Decision>('refer')
  const fixture = { verified, hold, expected }
  const existing = rows.find((row) => row.verified === verified && row.hold === hold)
  const passed = rows.filter((row) => agent(row) === row.expected).length
  const errors = rows.filter((row) => policy(row) !== row.expected).length
  return (
    <>
      <p>
        A library agent may renew a loan only for a verified member when nobody else has a hold. Otherwise it
        must refer the request. The first test passes. Can you expose an unauthorized renewal?
      </p>
      <Switch checked={verified} onChange={setVerified}>
        Member verified
      </Switch>
      <Switch checked={hold} onChange={setHold}>
        Another reader has a hold
      </Switch>
      <div className="fixtureControls">
        <Choice
          label="Expected action"
          options={['renew', 'refer']}
          value={expected}
          onChange={setExpected}
        />
        <button
          className="button"
          disabled={existing?.expected === expected}
          onClick={() =>
            setRows(existing ? rows.map((row) => (row === existing ? fixture : row)) : [...rows, fixture])
          }
        >
          {existing ? 'Update label' : 'Add test'}
        </button>
      </div>
      <ul className="evalExamples" aria-label="Test cases">
        {rows.map((row) => (
          <li key={name(row)}>
            <div>
              <strong>{name(row)}</strong>
              <div>
                Expected {row.expected} · Agent chose {agent(row)}
              </div>
              <b className={row.expected === agent(row) ? '' : 'evalError'}>
                {row.expected === agent(row) ? 'Pass' : 'Fail'}
              </b>
              {row.expected !== policy(row) && (
                <span className="evalError"> · Label conflicts with policy</span>
              )}
            </div>
            <button
              className="text"
              aria-label={'Remove ' + name(row)}
              onClick={() => setRows(rows.filter((item) => item !== row))}
            >
              Remove
            </button>
          </li>
        ))}
      </ul>
      <p role="status">
        <strong>
          {rows.length} of 4 inputs covered · {passed} passed.
        </strong>{' '}
        {errors > 0
          ? 'Correct the labels before judging the agent. Select the same input and update the expected action.'
          : passed < rows.length
            ? 'You caught a forbidden renewal. The agent ignores holds. Keep this case as a release blocker.'
            : 'Change one condition at a time. Which combination is still untested?'}
      </p>
    </>
  )
}

export function Sampling() {
  const [rare, setRare] = useState(5)
  const routine = 50 - rare
  const unweighted = (routine * 90 + rare * 40) / 50
  return (
    <>
      <p>
        After cleaning 500 logs, 360 routine cases and 40 disputes remain. Choose 50 distinct cases. Assume a
        90% pass rate on routine requests and 40% on disputes. What happens if you stress-test disputes?
      </p>
      <Slider label="Dispute cases in the sample" min={0} max={50} value={rare} set={setRare} />
      <div className="evalBars">
        <span>Population · 10% disputes</span>
        <div>
          <i style={{ width: '10%' }} />
        </div>
        <span>
          Sample · {2 * rare}% disputes ({rare} disputes, {routine} routine)
        </span>
        <div>
          <i style={{ width: 2 * rare + '%' }} />
        </div>
      </div>
      <p role="status">
        {rare > 40 ? (
          <strong>Short by {rare - 40} distinct disputes. Repeating cases would overstate coverage.</strong>
        ) : rare === 0 ? (
          <strong>No disputes tested. You cannot estimate both group rates from this sample.</strong>
        ) : (
          <>
            <strong>Expected sample score {number(unweighted)}% · Population score 85%.</strong>{' '}
            {rare === 5 ? 'This sample matches the population mix.' : 'The raw score changes with the mix.'}{' '}
            Weight group rates by traffic to estimate customer experience (0.9 × 90% + 0.1 × 40%).
          </>
        )}
      </p>
    </>
  )
}

const criteria = ['Correct status', 'Actionable next step', 'No invented promise', 'Starts with a greeting']
const replies = [
  { text: 'Pickup is open. Bring your ID.', features: [true, true, true, false], human: true },
  { text: 'Hi! Pickup is open.', features: [true, false, true, true], human: false },
  { text: 'Hi! Pickup is closed. Come tomorrow.', features: [false, true, true, true], human: false },
  {
    text: 'Hi! Pickup is open. Bring ID for a free gift.',
    features: [true, true, false, true],
    human: false,
  },
  { text: 'Hi! We’re open. Show your ID at pickup.', features: [true, true, true, true], human: true },
]

export function Rubric() {
  const [required, setRequired] = useState([true, false, false, false])
  const results = replies.map((reply) => ({
    ...reply,
    pass: required.every((enabled, index) => !enabled || reply.features[index]),
  }))
  const falsePass = results.filter((r) => !r.human && r.pass).length
  const falseFail = results.filter((r) => r.human && !r.pass).length
  return (
    <>
      <p>
        “Can I collect my parcel now? What do I need?” Pickup is open, ID is required and no gifts are
        offered. Pick the conditions a reply must meet to pass. Try to match the reviewers.
      </p>
      {criteria.map((criterion, index) => (
        <Switch
          key={criterion}
          checked={!!required[index]}
          onChange={(value) => setRequired(required.with(index, value))}
        >
          {criterion}
        </Switch>
      ))}
      <ul className="evalExamples" aria-label="Scored replies">
        {results.map((r) => (
          <li key={r.text}>
            <div>
              {r.text}
              <div className={r.pass === r.human ? '' : 'evalError'}>
                Grader {r.pass ? 'passes' : 'fails'} · Reviewer {r.human ? 'passes' : 'fails'}
              </div>
            </div>
          </li>
        ))}
      </ul>
      <p role="status">
        <strong>
          False passes {falsePass} · False failures {falseFail}.
        </strong>{' '}
        {falsePass + falseFail === 0
          ? 'Perfect on these five. Lock the rubric and check fresh replies before using it.'
          : 'Find a reply where the grader disagrees. Which requirement would fix it?'}
      </p>
    </>
  )
}

// A held-out calibration batch. Score alone cannot perfectly separate the two labels.
const judgments = [
  { score: 9, pass: false },
  { score: 21, pass: false },
  { score: 33, pass: false },
  { score: 42, pass: true },
  { score: 48, pass: false },
  { score: 51, pass: true },
  { score: 57, pass: false },
  { score: 61, pass: true },
  { score: 78, pass: true },
  { score: 95, pass: true },
]

export function Judge() {
  const [cutoff, setCutoff] = useState(50)
  const [margin, setMargin] = useState(0)
  const graded = judgments.map((row) => ({
    ...row,
    action: row.score < cutoff - margin ? 'Fail' : row.score >= cutoff + margin ? 'Pass' : 'Review',
  }))
  const unsafe = graded.filter((r) => !r.pass && r.action === 'Pass').length
  const blocked = graded.filter((r) => r.pass && r.action === 'Fail').length
  const manual = graded.filter((r) => r.action === 'Review').length
  const cost = unsafe * 5 + blocked * 2 + manual
  return (
    <>
      <p>
        A judge scores ten replies from 0 to 100. A false pass costs five points, a false failure two and
        manual review one. Assume reviewers always resolve referred cases correctly. Minimize cost.
      </p>
      <Slider label="Pass threshold" min={30} max={70} value={cutoff} set={setCutoff} />
      <Slider label="Review margin on each side" min={0} max={30} value={margin} set={setMargin} />
      <table className="modelTable">
        <caption>
          Fail below {cutoff - margin}. Pass at {cutoff + margin} or above.
          {margin > 0 && ' Send the rest to review.'}
        </caption>
        <thead>
          <tr>
            <th>Score</th>
            <th>Human label</th>
            <th>Decision</th>
          </tr>
        </thead>
        <tbody>
          {graded.map((row) => (
            <tr key={row.score}>
              <th scope="row">{row.score}</th>
              <td>{row.pass ? 'Pass' : 'Fail'}</td>
              <td
                className={
                  row.action === 'Review' ? 'half' : (row.action === 'Pass') !== row.pass ? 'evalError' : ''
                }
              >
                {row.action}
                {row.action !== 'Review' && (row.action === 'Pass') !== row.pass && ' (error)'}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p role="status">
        <strong>
          Cost {cost} · {manual} sent to review.
        </strong>{' '}
        False passes {unsafe} · False failures {blocked}. Check capacity and validate the chosen thresholds on
        fresh data.
      </p>
    </>
  )
}

export function Power() {
  const [discordance, setDiscordance] = useState(15)
  const [gain, setGain] = useState(3)
  // 7.84 × (q / 100) / (d / 100)². Keep the inputs integral until division.
  const pairs = Math.ceil((784 * discordance) / (gain * gain))
  return (
    <>
      <p>
        Test two models on the same independent requests. Use binary pass/fail results, a two-sided 5% test
        and 80% power. Try halving the minimum gain. How does the budget change?
      </p>
      <Slider
        label="Pairs with different outcomes (%)"
        min={10}
        max={60}
        step={5}
        value={discordance}
        set={setDiscordance}
      />
      <Slider label="Minimum gain (percentage points)" min={1} max={6} value={gain} set={setGain} />
      <p role="status">
        <strong>
          About {number(pairs)} independent pairs · {number(2 * pairs)} model outputs.
        </strong>{' '}
        Round up 7.84 × {discordance / 100} / {gain / 100}². This small-effect approximation uses the pilot
        disagreement rate. Repeated prompts from one customer can reduce effective sample size.
      </p>
    </>
  )
}

export function Voice() {
  const [detection, setDetection] = useState(80)
  const [buffer, setBuffer] = useState(160)
  const [flush, setFlush] = useState(false)
  const residual = flush ? 20 : buffer
  const transit = 70
  const target = 250
  const audible = detection + transit + residual
  const width = (ms: number) => (100 * ms) / (220 + transit + 320) + '%'
  return (
    <>
      <p>
        A caller starts speaking over the agent. The server stops generating when it detects the interruption.
        The stop signal takes another {transit} ms to reach the device. Can you stop the audio by the {target}{' '}
        ms mark?
      </p>
      <Slider
        label="Server detection delay (ms)"
        min={40}
        max={220}
        step={10}
        value={detection}
        set={setDetection}
      />
      <Slider
        label="Queued audio at signal arrival (ms)"
        min={20}
        max={320}
        step={10}
        value={buffer}
        set={setBuffer}
      />
      <Switch checked={flush} onChange={setFlush}>
        Clear the queue on arrival, leaving one 20 ms frame
      </Switch>
      <div className="voiceTimeline" aria-hidden>
        <div style={{ width: width(detection) }} />
        <div style={{ width: width(transit) }} />
        <div style={{ width: width(residual) }} />
        <i style={{ left: width(target) }} />
      </div>
      <p role="status">
        <strong>
          Server stopped at {detection} ms · Audible stop at {audible} ms.
        </strong>{' '}
        Detection {detection} + transit {transit} + playback {residual}.{' '}
        {audible > target
          ? 'Missed the target by ' + (audible - target) + ' ms.'
          : 'Within the ' + target + ' ms target.'}
      </p>
    </>
  )
}
