import { useState, useEffect, type RefObject } from 'react'
import { Pause, RotateCcw, Timer } from 'lucide-react'
import type { Schema, Notice } from '../model'

export const when = (date: string) =>
  new Date(date).toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  })

export type SessionProps = {
  initial: Schema['LessonState']
  profile: string
  ai: boolean
  setDirty: (value: boolean) => void
  notice: Notice
  back: () => void
  done: (lesson?: Schema['Lesson'], language?: Schema['TrainingWork']['language']) => void
}

export function Countdown({
  minutes,
  start = minutes * 60,
  auto = false,
  paused = false,
  clock,
}: {
  minutes: number
  start?: number
  auto?: boolean
  paused?: boolean
  clock?: RefObject<number>
}) {
  const [remaining, setRemaining] = useState(start)
  const [end, setEnd] = useState(() => (auto && start ? Date.now() + start * 1000 : 0))
  useEffect(() => {
    if (clock) clock.current = remaining
  }, [remaining, clock])
  useEffect(() => {
    if (paused) setEnd(0)
  }, [paused])
  useEffect(() => {
    if (!end) return
    const tick = () => {
      const value = Math.max(0, Math.ceil((end - Date.now()) / 1000))
      setRemaining(value)
      if (!value) setEnd(0)
    }
    tick()
    const timer = setInterval(tick, 500)
    return () => clearInterval(timer)
  }, [end])
  return (
    <div className="actions">
      <button
        className="button"
        onClick={() => {
          if (!remaining) setRemaining(minutes * 60)
          setEnd(end ? 0 : Date.now() + (remaining || minutes * 60) * 1000)
        }}
        title={end ? 'Pause timer' : 'Start timer'}
      >
        {end ? <Pause /> : <Timer />}
        {remaining === 0
          ? 'Time’s up · Restart'
          : !end && remaining === minutes * 60
            ? 'Start timer'
            : (end ? 'Pause · ' : 'Resume · ') +
              Math.floor(remaining / 60) +
              ':' +
              String(remaining % 60).padStart(2, '0')}
      </button>
      {(!!end || remaining !== minutes * 60) && (
        <button
          className="icon"
          aria-label="Reset timer"
          onClick={() => {
            setEnd(0)
            setRemaining(minutes * 60)
          }}
        >
          <RotateCcw />
        </button>
      )}
    </div>
  )
}

export function ReviewButtons({
  initial,
  attempted,
  passed,
  clean,
  blocked,
  record,
}: {
  initial: Schema['LessonState']
  attempted: boolean
  passed: boolean
  clean: boolean
  blocked: boolean
  record: (rating: Schema['TrainingInput']['rating']) => void
}) {
  return (
    <>
      <div className="ratings">
        {(
          [
            ['again', '10 min'],
            ['hard', '1 day'],
            ['good', when(initial.goodDue)],
            ['easy', when(initial.easyDue)],
          ] as const
        ).map(([rating, label]) => (
          <button
            key={rating}
            className="button"
            disabled={blocked || (rating === 'again' ? !attempted : rating === 'hard' ? !passed : !clean)}
            onClick={() => record(rating)}
          >
            <strong>{rating}</strong>
            <small>{label}</small>
          </button>
        ))}
      </div>
      <small>
        Rating saves your attempt.{' '}
        {initial.goodDue === initial.due
          ? 'Early practice keeps your current due date and streak for Good and Easy.'
          : 'Return on the scheduled date to build a clean streak.'}
      </small>
    </>
  )
}
