import { useCallback, useEffect, useState } from 'react'
import { Actions } from './Actions'
import { dollars, gql } from './api'
import { CLAIM, type Claim, KINDS, SIZES, STATUS, type Status, message, when } from './claims'
import { Summary } from './Summary'

type Full = Claim & {
  createdAt: string
  session: { location: string; startedAt: string; moveBy: string; endedAt: string | null; size: keyof typeof SIZES }
  member: {
    size: keyof typeof SIZES; plate: string; state: string; parksPerMonth: number; parksUsed: number; claimsUsed: number
    claims: { id: string; kind: keyof typeof KINDS; payableCents: number; happenedAt: string; status: Status }[]
  }
  history: { kind: keyof typeof EVENTS; by: string; at: string; note: string }[]
}
const EVENTS = { SUBMITTED: 'Sent in', APPROVED: 'Approved', DECLINED: 'Declined', PAID: 'Paid' }
const QUERY = `query($id: ID!) { claim(id: $id) { ${CLAIM} createdAt
  session { location startedAt moveBy endedAt size }
  member { size plate state parksPerMonth parksUsed claimsUsed claims { id kind payableCents happenedAt status } }
  history { kind by at note } } }`

export function ClaimPage({ id }: { id: string }) {
  const [claim, setClaim] = useState<Full>()
  const [error, setError] = useState('')
  const load = useCallback(() => gql<{ claim: Full }>(QUERY, { id }).then((d) => setClaim(d.claim)).catch((e) => setError(message(e))), [id])
  useEffect(() => {
    setClaim(undefined)
    setError('')
    load()
  }, [load])

  const c = claim
  const others = c?.member.claims.filter((o) => o.id !== c.id) ?? []
  // Whether the fine fell inside the time on the sign.
  const late = c && new Date(c.happenedAt) > new Date(c.session.moveBy)
  return (
    <>
      <p><a href="#/">← All claims</a></p>
      <h1>Claim</h1>
      {error && <p role="alert" className="error">{error}</p>}
      {!c && !error && <p className="muted">Loading the claim…</p>}
      {c && (
        <>
          <section className="card top">
            <Summary claim={c} />
            <div>
              <p className="status">{STATUS[c.status]}{c.payment && ', paid'}</p>
              <Actions claim={c} onDone={load} onError={setError} />
            </div>
          </section>

          <div className="cols">
            <section className="card">
              <h2>Parking session</h2>
              <dl>
                <Row k="Where" v={c.session.location} />
                <Row k="Parked" v={when(c.session.startedAt)} />
                <Row k="Had to move by" v={when(c.session.moveBy)} />
                <Row k="Left" v={c.session.endedAt ? when(c.session.endedAt) : 'Still parked'} />
                <Row k="Fine" v={`${when(c.happenedAt)}, ${late ? 'after the time to move' : 'before the time to move'}`} />
                <Row k="Cover then" v={SIZES[c.session.size]} />
              </dl>
            </section>

            <section className="card">
              <h2>Member</h2>
              <dl>
                <Row k="Rego now" v={`${c.member.plate} (${c.member.state})`} />
                <Row k="Rego when parked" v={`${c.plate} (${c.state})`} />
                <Row k="Cover now" v={SIZES[c.member.size]} />
                <Row k="Parks this month" v={`${c.member.parksUsed} of ${c.member.parksPerMonth}`} />
                <Row k="Claims this year" v={String(c.member.claimsUsed)} />
              </dl>
            </section>
          </div>

          <section className="card">
            <h2>History</h2>
            <ol className="lines">
              {c.history.map((e, i) => (
                <li key={i}><strong>{EVENTS[e.kind]}</strong> by {e.by}, {when(e.at)}{e.note && <span className="muted"> · {e.note}</span>}</li>
              ))}
            </ol>
          </section>

          <section className="card">
            <h2>Their other claims</h2>
            {others.length === 0 && <p className="muted">None.</p>}
            <ul className="lines">
              {others.map((o) => (
                <li key={o.id}>
                  <a href={`#/claims/${o.id}`}>{dollars(o.payableCents)}, {KINDS[o.kind]}</a>, {when(o.happenedAt)} <span className="muted">· {STATUS[o.status]}</span>
                </li>
              ))}
            </ul>
          </section>
        </>
      )}
    </>
  )
}

function Row({ k, v }: { k: string; v: string }) {
  return <div><dt>{k}</dt><dd>{v}</dd></div>
}
