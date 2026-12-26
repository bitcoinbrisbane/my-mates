import { useCallback, useEffect, useState } from 'react'
import { dollars, gql } from './api'

type Status = 'PENDING' | 'APPROVED' | 'DECLINED'
type Claim = { id: string; memberId: string; kind: keyof typeof KINDS; amountCents: number; payableCents: number; happenedAt: string; status: Status; plate: string; state: string; reference: string | null; declineReason: string | null; issuer: string | null; dueOn: string | null; daysUntilDue: number | null; payment: Payment | null }
type Payment = { paidOn: string; amountCents: number; receiptNumber: string }

const STATUSES: [Status, string][] = [['PENDING', 'To review'], ['APPROVED', 'Approved'], ['DECLINED', 'Declined']]
const KINDS = { EXPIRED_METER: 'Expired meter', OVERSTAY: 'Overstay', LOADING_ZONE: 'Loading zone', NO_STOPPING: 'No stopping', TOWING: 'Towing' }
const when = (iso: string) => new Date(iso).toLocaleString('en-AU', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Australia/Brisbane' })
const day = (date: string) => new Date(date + 'T00:00:00Z').toLocaleDateString('en-AU', { dateStyle: 'medium', timeZone: 'UTC' })
const today = () => new Intl.DateTimeFormat('en-CA', { timeZone: 'Australia/Brisbane' }).format(new Date())
// Fines due within this many days are flagged.
const SOON = 7
const days = (n: number) => `${n} day${n === 1 ? '' : 's'}`
const due = (n: number) => (n < 0 ? `Overdue by ${days(-n)}` : n === 0 ? 'Due today' : `Due in ${days(n)}`)
const message = (e: unknown) => (e instanceof Error ? e.message : 'Something went wrong')

export function App() {
  const [status, setStatus] = useState<Status>('PENDING')
  const [claims, setClaims] = useState<Claim[]>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('')
  const [paying, setPaying] = useState('')

  const load = useCallback(
    (s: Status) =>
      gql<{ claims: Claim[] }>(
        'query($s: ClaimStatus) { claims(status: $s) { id memberId kind amountCents payableCents happenedAt status plate state reference declineReason issuer dueOn daysUntilDue payment { paidOn amountCents receiptNumber } } }',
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

  async function pay(id: string, form: FormData) {
    const input = {
      claimId: id,
      paidOn: form.get('paidOn'),
      amountCents: Math.round(Number(form.get('dollars')) * 100),
      receiptNumber: String(form.get('receiptNumber')).trim(),
    }
    setBusy(id)
    setError('')
    try {
      const d = await gql<{ recordPayment: { daysUntilDue: null; payment: Payment } }>(
        'mutation($input: PaymentInput!) { recordPayment(input: $input) { daysUntilDue payment { paidOn amountCents receiptNumber } } }',
        { input },
      )
      setClaims((c) => c?.map((x) => (x.id === id ? { ...x, ...d.recordPayment } : x)))
      setPaying('')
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
              <div className="muted">{c.plate} ({c.state}){c.reference && `, fine ${c.reference}`}{c.issuer && ` from ${c.issuer}`}</div>
              {c.daysUntilDue !== null && c.dueOn && (
                <div className={c.daysUntilDue <= SOON ? 'error' : 'muted'}>{due(c.daysUntilDue)}, {day(c.dueOn)}</div>
              )}
              {c.payableCents < c.amountCents && <div className="muted">Claimed {dollars(c.amountCents)}, over the limit</div>}
              {c.declineReason && <div className="muted">Declined: {c.declineReason}</div>}
              {c.payment && (
                <div className="muted">
                  Paid {dollars(c.payment.amountCents)}{c.issuer && ` to ${c.issuer}`} on {day(c.payment.paidOn)}, receipt {c.payment.receiptNumber}
                </div>
              )}
            </div>
            {c.status === 'APPROVED' && !c.payment && paying !== c.id && (
              <button disabled={busy !== ''} onClick={() => setPaying(c.id)}>Record payment</button>
            )}
            {paying === c.id && (
              <form className="row" onSubmit={(e) => { e.preventDefault(); pay(c.id, new FormData(e.currentTarget)) }}>
                <label>Paid on <input name="paidOn" type="date" required max={today()} defaultValue={today()} /></label>
                <label>Amount ($) <input name="dollars" type="number" required min="0.01" step="0.01" defaultValue={(c.payableCents / 100).toFixed(2)} /></label>
                <label>Their receipt number <input name="receiptNumber" required /></label>
                <button type="button" disabled={busy !== ''} onClick={() => setPaying('')}>Cancel</button>
                <button className="go" disabled={busy !== ''}>Save</button>
              </form>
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
