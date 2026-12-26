import { useCallback, useEffect, useState } from 'react'
import { dollars, gql } from './api'

type Status = 'PENDING' | 'APPROVED' | 'DECLINED'
type Claim = { id: string; memberId: string; kind: keyof typeof KINDS; amountCents: number; payableCents: number; happenedAt: string; status: Status; plate: string; state: string; reference: string | null; declineReason: string | null; paidAt: string | null }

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
        'query($s: ClaimStatus) { claims(status: $s) { id memberId kind amountCents payableCents happenedAt status plate state reference declineReason paidAt } }',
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
    // The server refuses to decline without a reason.
    const reason = approve ? null : window.prompt('Why is this claim declined? The member will read this.')?.trim()
    if (!approve && !reason) return
    setBusy(id)
    setError('')
    try {
      await gql('mutation($id: ID!, $approve: Boolean!, $reason: String) { decideClaim(id: $id, approve: $approve, reason: $reason) { id } }', { id, approve, reason })
      setClaims((c) => c?.filter((x) => x.id !== id))
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy('')
    }
  }

  async function paid(id: string) {
    const reference = window.prompt("What is the payment's reference?")?.trim()
    if (!reference) return
    setBusy(id)
    setError('')
    try {
      const d = await gql<{ markClaimPaid: { paidAt: string } }>(
        'mutation($id: ID!, $reference: String!) { markClaimPaid(id: $id, reference: $reference) { paidAt } }',
        { id, reference },
      )
      setClaims((c) => c?.map((x) => (x.id === id ? { ...x, paidAt: d.markClaimPaid.paidAt } : x)))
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
              <div className="muted">{c.plate} ({c.state}){c.reference && `, fine ${c.reference}`}</div>
              {c.payableCents < c.amountCents && <div className="muted">Claimed {dollars(c.amountCents)}, over the limit</div>}
              {c.declineReason && <div className="muted">Declined: {c.declineReason}</div>}
              {c.paidAt && <div className="muted">Paid {when(c.paidAt)}</div>}
            </div>
            {c.status === 'APPROVED' && !c.paidAt && (
              <button disabled={busy !== ''} onClick={() => paid(c.id)}>Mark as paid</button>
            )}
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
