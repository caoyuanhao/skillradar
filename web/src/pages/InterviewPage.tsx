import { type FormEvent, type KeyboardEvent, type ReactNode, useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import {
  type Interview,
  type InterviewStatus,
  MAX_ANSWER,
  useActiveInterview,
  useAgree,
  useAnswer,
  useDeleteInterview,
  useFinishInterview,
  useInterview,
  useInterviewStatus,
  useInterviews,
  useStartInterview,
  useWithdrawConsent,
} from '../api/interviews'
import { usePreferences } from '../api/me'
import { Clock } from '../components/Clock'
import { Card, ErrorBox, Loading } from '../components/common'
import { num } from '../lib/format'
import { useTimeLeft } from '../lib/useNow'

const LEVELS = [
  ['', 'Not specified'],
  ['intern', 'Internship'],
  ['new_grad', 'New grad'],
  ['mid', 'Mid-level'],
  ['senior', 'Senior'],
] as const

const NOT_NOW: Record<Exclude<InterviewStatus['availability'], 'ready'>, string> = {
  disabled: 'Mock interviews are switched off on this server: no API key for the interviewer is set up.',
  unavailable: "The interviewer can't be reached right now. Try again in a moment.",
  daily_limit: "You have used today's interview allowance. It frees up over the next 24 hours.",
  monthly_limit: "This site's interview allowance for the month is used up.",
}

function when(iso: string): string {
  return new Date(iso).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })
}

// ---------------------------------------------------------------- the talk

// Storage can be blocked or full; a draft then just doesn't survive a reload.
function loadDraft(key: string): string {
  try {
    return sessionStorage.getItem(key) ?? ''
  } catch {
    return ''
  }
}

function storeDraft(key: string, text: string) {
  try {
    if (text) sessionStorage.setItem(key, text)
    else sessionStorage.removeItem(key)
  } catch {
    // see above
  }
}

/** The answer being written, kept in this tab so that a reload doesn't lose it. A new key starts a new one. */
function useDraft(key: string): [string, (text: string) => void] {
  const [draft, setDraft] = useState(() => ({ key, text: loadDraft(key) }))
  return [
    draft.key === key ? draft.text : loadDraft(key),
    (text) => {
      setDraft({ key, text })
      storeDraft(key, text)
    },
  ]
}

function Said({ from, children }: { from: 'interviewer' | 'candidate'; children: ReactNode }) {
  return (
    <li className={from}>
      <span className="small muted">{from === 'interviewer' ? 'Interviewer' : 'You'}</span>
      <p>{children}</p>
    </li>
  )
}

function Conversation({ s, sending }: { s: Interview; sending?: string }) {
  return (
    <ol className="talk" aria-label="Conversation" aria-live="polite">
      {s.messages.map((m, i) => (
        <Said key={i} from={m.from}>
          {m.text}
        </Said>
      ))}
      {sending && <Said from="candidate">{sending}</Said>}
    </ol>
  )
}

function ActiveInterview({ s, fetchedAt }: { s: Interview; fetchedAt: number }) {
  const navigate = useNavigate()
  const answer = useAnswer()
  const finish = useFinishInterview()
  const [sure, setSure] = useState(false)
  const [text, setText] = useDraft(`interview-${s.id}-${s.turns}`)
  const left = useTimeLeft(s.remainingSeconds, fetchedAt)
  const waiting = answer.isPending || s.busy
  const form = useRef<HTMLFormElement>(null)
  useEffect(() => {
    // The box, and with it the newest message above it. The opening is read from the top.
    if (s.turns > 0 || waiting) form.current?.scrollIntoView?.({ block: 'nearest' })
  }, [s.turns, waiting])

  async function send() {
    if (waiting || !text.trim()) return
    try {
      const next = await answer.mutateAsync({ id: s.id, turns: s.turns, text })
      setText('')
      if (next.status === 'finished') void navigate(`/me/interviews/${s.id}`)
    } catch {
      // shown below; the text stays in the box
    }
  }

  async function end() {
    try {
      await finish.mutateAsync(s.id)
      void navigate(`/me/interviews/${s.id}`)
    } catch {
      // shown below
    }
  }

  return (
    <>
      <header className="page-head clock-head">
        <div>
          <h1>
            Mock interview · <Clock left={left} low={180} /> left
          </h1>
          <p className="muted">
            {s.phase === 'questions' ? `Question ${s.question} of ${s.questions}` : 'Your turn to ask questions'}
          </p>
        </div>
      </header>
      <div className="layout-2">
        <Card>
          <Conversation s={s} sending={answer.isPending ? answer.variables.text.trim() : undefined} />
          {waiting && (
            <p className="muted thinking" role="status">
              The interviewer is thinking…
            </p>
          )}
          <form
            ref={form}
            className="answer"
            onSubmit={(e: FormEvent) => {
              e.preventDefault()
              void send()
            }}
          >
            <label className="field">
              <span className="field-label">Your answer</span>
              <textarea
                value={answer.isPending ? '' : text}
                maxLength={MAX_ANSWER}
                readOnly={waiting} // not disabled, which would take the focus away from someone typing
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e: KeyboardEvent) => {
                  if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                    e.preventDefault()
                    void send()
                  }
                }}
              />
            </label>
            <div className="button-row">
              <button type="submit" className="primary" disabled={waiting || !text.trim()}>
                Send
              </button>
              <span className="small muted">
                {text.length > MAX_ANSWER * 0.8 ? `${num(text.length)} of ${num(MAX_ANSWER)} characters` : 'Ctrl+Enter sends'}
              </span>
            </div>
          </form>
          {answer.isError && !answer.isPending && <ErrorBox title="Not sent." error={answer.error} />}
        </Card>
        <aside className="side">
          <Card title="End interview">
            {left <= 0 && (
              <p className="small notice">Time is up. Send what you have, and the interviewer will close.</p>
            )}
            <p className="small muted">You can stop at any time. The conversation is kept in your past interviews.</p>
            {sure ? (
              <div className="button-row">
                <button type="button" className="primary" disabled={finish.isPending} onClick={() => void end()}>
                  End now
                </button>
                <button type="button" onClick={() => setSure(false)}>
                  Keep going
                </button>
              </div>
            ) : (
              <button type="button" onClick={() => setSure(true)}>
                End interview…
              </button>
            )}
            {finish.isError && <ErrorBox title="Not ended." error={finish.error} />}
          </Card>
        </aside>
      </div>
    </>
  )
}

// ---------------------------------------------------------------- before it

function Consent({ version }: { version: number }) {
  const agree = useAgree()
  return (
    <Card title="Before your first interview">
      <ul>
        <li>The interviewer is an AI: Claude, a model made by Anthropic. It makes mistakes, and it decides nothing about a real job.</li>
        <li>
          Your answers and the interview's settings are sent to Anthropic, which normally keeps them for 30 days.
        </li>
        <li>
          SkillRadar stores the conversation in your account until you delete the interview or the account. It is part
          of your data export.
        </li>
        <li>Leave out other people's names and anything an employer would consider confidential.</li>
      </ul>
      <button type="button" className="primary" disabled={agree.isPending} onClick={() => agree.mutate(version)}>
        I agree
      </button>
      {agree.isError && <ErrorBox title="Not saved." error={agree.error} />}
    </Card>
  )
}

function StartForm({ status }: { status: InterviewStatus }) {
  const start = useStartInterview()
  const saved = usePreferences().data?.level.toLowerCase()
  const [minutes, setMinutes] = useState(status.minutes.includes(30) ? 30 : status.minutes[0])
  const [chosen, setChosen] = useState<string | null>(null)
  const [themes, setThemes] = useState<string[]>([])
  const level = chosen ?? (LEVELS.some(([v]) => v === saved) ? saved! : '')
  return (
    <Card title="New behavioral interview">
      <div className="filters">
        <label className="field">
          <span className="field-label">Length</span>
          <select value={minutes} onChange={(e) => setMinutes(Number(e.target.value))}>
            {status.minutes.map((m) => (
              <option key={m} value={m}>
                {m} min
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span className="field-label">Preparing for</span>
          <select value={level} onChange={(e) => setChosen(e.target.value)}>
            {LEVELS.map(([v, name]) => (
              <option key={v} value={v}>
                {name}
              </option>
            ))}
          </select>
        </label>
      </div>
      <fieldset className="theme-choice">
        <legend className="field-label">Themes (none: a mix)</legend>
        {status.themes.map((t) => (
          <label key={t.id}>
            <input
              type="checkbox"
              checked={themes.includes(t.id)}
              onChange={(e) => setThemes(e.target.checked ? [...themes, t.id] : themes.filter((x) => x !== t.id))}
            />
            {t.name}
          </label>
        ))}
      </fieldset>
      <p className="small muted">
        An AI interviewer asks about things you have done and follows up on what you write. Answer in English, as you
        would say it. The clock starts when you press Start. Scoring is still being built; for now you keep the
        conversation.
      </p>
      <button
        type="button"
        className="primary"
        disabled={start.isPending}
        onClick={() => start.mutate({ minutes, level: level || null, themes })}
      >
        Start
      </button>
      {start.isError && <ErrorBox title="Not started." error={start.error} />}
    </Card>
  )
}

function History() {
  const done = (useInterviews().data ?? []).filter((s) => s.status === 'finished')
  if (done.length === 0) return null
  return (
    <Card title="Past interviews">
      <table className="rank-table">
        <thead>
          <tr>
            <th>Started</th>
            <th className="num">Questions</th>
            <th className="num">Answers</th>
          </tr>
        </thead>
        <tbody>
          {done.map((s) => (
            <tr key={s.id}>
              <td>
                <Link to={`/me/interviews/${s.id}`}>{when(s.startedAt)}</Link>{' '}
                <span className="small muted">· {s.minutes} min</span>
              </td>
              <td className="num">{s.questions}</td>
              <td className="num">{s.turns}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  )
}

function Withdraw() {
  const withdraw = useWithdrawConsent()
  return (
    <p className="small muted">
      You agreed that your interviews are sent to Anthropic.{' '}
      <button type="button" disabled={withdraw.isPending} onClick={() => withdraw.mutate()}>
        Withdraw
      </button>
      {withdraw.isError && ` ${withdraw.error.message}`}
    </p>
  )
}

/** /me/interviews: the interview in progress, or a form to start one and past interviews. */
export default function InterviewsPage() {
  const active = useActiveInterview()
  const status = useInterviewStatus()
  if (active.isPending || status.isPending) return <Loading what="mock interviews" />
  if (active.isError) return <ErrorBox error={active.error} />
  if (active.data) return <ActiveInterview s={active.data} fetchedAt={active.dataUpdatedAt} />
  if (status.isError) return <ErrorBox error={status.error} />
  const s = status.data
  return (
    <>
      <header className="page-head">
        <div>
          <h1>Mock interviews</h1>
          <p className="muted">Practice behavioral interviews in writing, with follow-up questions.</p>
        </div>
      </header>
      <div className="stack">
        {s.availability !== 'ready' ? (
          <Card>
            <p>{NOT_NOW[s.availability]}</p>
          </Card>
        ) : s.consented ? (
          <StartForm status={s} />
        ) : (
          <Consent version={s.consentVersion} />
        )}
        <History />
        {s.consented && <Withdraw />}
      </div>
    </>
  )
}

/** /me/interviews/:id: a past interview's conversation. */
export function InterviewRecordPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const q = useInterview(Number(id))
  const remove = useDeleteInterview()
  const [sure, setSure] = useState(false)
  if (q.isPending) return <Loading what="the interview" />
  if (q.isError) return <ErrorBox error={q.error} />
  const s = q.data
  return (
    <>
      <header className="page-head">
        <div>
          <p className="small">
            <Link to="/me/interviews">← Mock interviews</Link>
          </p>
          <h1>Behavioral interview</h1>
          <p className="muted">
            {when(s.startedAt)} · {s.minutes} min · {s.turns} {s.turns === 1 ? 'answer' : 'answers'}
            {s.status === 'active' && ' · in progress'}
          </p>
        </div>
      </header>
      <Card>
        <Conversation s={s} />
      </Card>
      <Card title="Delete">
        <p className="small muted">Removes the interview and its conversation from SkillRadar for good.</p>
        {sure ? (
          <div className="button-row">
            <button
              type="button"
              className="primary"
              disabled={remove.isPending}
              onClick={() => remove.mutateAsync(s.id).then(() => navigate('/me/interviews'), () => undefined)}
            >
              Delete now
            </button>
            <button type="button" onClick={() => setSure(false)}>
              Keep it
            </button>
          </div>
        ) : (
          <button type="button" onClick={() => setSure(true)}>
            Delete interview…
          </button>
        )}
        {remove.isError && <ErrorBox title="Not deleted." error={remove.error} />}
      </Card>
    </>
  )
}
