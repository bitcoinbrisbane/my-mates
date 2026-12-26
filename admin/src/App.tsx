import { useCallback, useEffect, useState } from 'react'
import { dollars, gql } from './api'

type Status = 'PENDING' | 'APPROVED' | 'DECLINED'
type Claim = { id: string; memberId: string; kind: keyof typeof KINDS; amountCents: number; payableCents: number; happenedAt: string; status: Status }

const STATUSES: [Status, string][] = [['PENDING', 'To review'], ['APPROVED', 'Approved'], ['DECLINED', 'Declined']]
const KINDS = { EXPIRED_METER: 'Expired meter', OVERSTAY: 'Overstay', LOADING_ZONE: 'Loading zone', NO_STOPPING: 'No stopping', TOWING: 'Towing' }
const when = (iso: string) => new Date(iso).toLocaleString('en-AU', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Australia/Brisbane' })
const message = (e: unknown) => (e instanceof Error ? e.message : 'Something went wrong')

export function App() {
  const [status, setStatus] = useState<Status>('PENDING')
  const [claims, setClaims] = useState<Claim[]>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('')

  const load = useCallback(
    (s: Status) =>
      gql<{ claims: Claim[] }>(
        'query($s: ClaimStatus) { claims(status: $s) { id memberId kind amountCents payableCents happenedAt status } }',
        { s },
      ).then((d) => d.claims),
    [],
  )

  useEffect(() => {
    let current = true
    setClaims(undefined)
    setError('')
    load(status).then((c) => current && setClaims(c)).catch((e) => current && setError(message(e)))
    return () => { current = false }
  }, [status, load])

  async function decide(id: string, approve: boolean) {
    setBusy(id)
    setError('')
    try {
      await gql('mutation($id: ID!, $approve: Boolean!) { decideClaim(id: $id, approve: $approve) { id } }', { id, approve })
      setClaims((c) => c?.filter((x) => x.id !== id))
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy('')
    }
  }

  return (
    <main>
      <h1>Claims</h1>
      <div className="row" role="group" aria-label="Show claims">
        {STATUSES.map(([s, label]) => <button key={s} aria-pressed={s === status} onClick={() => setStatus(s)}>{label}</button>)}
      </div>
      {error && <p role="alert" className="error">{error}</p>}
      {!claims && !error && <p className="muted">Loading claims…</p>}
      {claims?.length === 0 && <p className="muted">No claims here.</p>}
      <ul className="claims">
        {claims?.map((c) => (
          <li key={c.id}>
            <div>
              <div className="amount">{dollars(c.payableCents)}</div>
              {KINDS[c.kind]} for {c.memberId}, {when(c.happenedAt)}
              {c.payableCents < c.amountCents && <div className="muted">Claimed {dollars(c.amountCents)}, over the limit</div>}
            </div>
            {c.status === 'PENDING' && (
              <div className="row">
                <button disabled={busy !== ''} onClick={() => decide(c.id, false)}>Decline</button>
                <button className="go" disabled={busy !== ''} onClick={() => decide(c.id, true)}>Approve</button>
              </div>
            )}
          </li>
        ))}
      </ul>
    </main>
  )
}
