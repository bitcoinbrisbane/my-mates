import { useState } from 'react'
import { gql } from './api'
import { type Claim, message, today } from './claims'

// What an admin can do to a claim: decide it while it is pending, then record
// the payment once it is approved. onDone runs after anything changes.
export function Actions({ claim: c, onDone, onError }: { claim: Claim; onDone: () => void; onError: (message: string) => void }) {
  const [busy, setBusy] = useState(false)
  const [paying, setPaying] = useState(false)

  async function run(query: string, variables: Record<string, unknown>) {
    setBusy(true)
    onError('')
    try {
      await gql(query, variables)
      setPaying(false)
      onDone()
    } catch (e) {
      onError(message(e))
    } finally {
      setBusy(false)
    }
  }

  function decide(approve: boolean) {
    // The server refuses to decline without a reason.
    const reason = approve ? null : window.prompt('Why is this claim declined? The member will read this.')?.trim()
    if (!approve && !reason) return
    run('mutation($id: ID!, $approve: Boolean!, $reason: String) { decideClaim(id: $id, approve: $approve, reason: $reason) { id } }', { id: c.id, approve, reason })
  }

  function pay(form: FormData) {
    run('mutation($input: PaymentInput!) { recordPayment(input: $input) { id } }', {
      input: {
        claimId: c.id,
        paidOn: form.get('paidOn'),
        amountCents: Math.round(Number(form.get('dollars')) * 100),
        receiptNumber: String(form.get('receiptNumber')).trim(),
      },
    })
  }

  if (c.status === 'PENDING') {
    return (
      <div className="row">
        <button disabled={busy} onClick={() => decide(false)}>Decline</button>
        <button className="go" disabled={busy} onClick={() => decide(true)}>Approve</button>
      </div>
    )
  }
  if (c.status !== 'APPROVED' || c.payment) return null
  if (!paying) return <button onClick={() => setPaying(true)}>Record payment</button>
  return (
    <form className="row" onSubmit={(e) => { e.preventDefault(); pay(new FormData(e.currentTarget)) }}>
      <label>Paid on <input name="paidOn" type="date" required max={today()} defaultValue={today()} /></label>
      <label>Amount ($) <input name="dollars" type="number" required min="0.01" step="0.01" defaultValue={(c.payableCents / 100).toFixed(2)} /></label>
      <label>Their receipt number <input name="receiptNumber" required /></label>
      <button type="button" disabled={busy} onClick={() => setPaying(false)}>Cancel</button>
      <button className="go" disabled={busy}>Save</button>
    </form>
  )
}
