import { dollars } from './api'
import { type Claim, KINDS, SOON, day, due, when } from './claims'

// The lines that say what a claim is, shared by the list and the claim page.
export function Summary({ claim: c }: { claim: Claim }) {
  return (
    <div>
      <div className="amount">{dollars(c.payableCents)}</div>
      {KINDS[c.kind]}, {when(c.happenedAt)}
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
  )
}
