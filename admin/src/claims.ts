// What a claim is, and how its parts are written, for the list and the claim page.

export type Status = 'PENDING' | 'APPROVED' | 'DECLINED'
export type Payment = { paidOn: string; amountCents: number; receiptNumber: string }
export type Claim = {
  id: string; memberId: string; kind: keyof typeof KINDS; amountCents: number; payableCents: number; happenedAt: string; status: Status
  plate: string; state: string; reference: string | null; declineReason: string | null
  issuer: string | null; dueOn: string | null; daysUntilDue: number | null; payment: Payment | null
}
export const CLAIM = 'id memberId kind amountCents payableCents happenedAt status plate state reference declineReason issuer dueOn daysUntilDue payment { paidOn amountCents receiptNumber }'

export const STATUSES: [Status, string][] = [['PENDING', 'To review'], ['APPROVED', 'Approved'], ['DECLINED', 'Declined']]
export const STATUS = { PENDING: 'To review', APPROVED: 'Approved', DECLINED: 'Declined' }
export const KINDS = { EXPIRED_METER: 'Expired meter', OVERSTAY: 'Overstay', LOADING_ZONE: 'Loading zone', NO_STOPPING: 'No stopping', TOWING: 'Towing' }
export const SIZES = { SMALL: 'Small', MEDIUM: 'Medium', LARGE: 'Large' }

export const when = (iso: string) => new Date(iso).toLocaleString('en-AU', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Australia/Brisbane' })
export const day = (date: string) => new Date(date + 'T00:00:00Z').toLocaleDateString('en-AU', { dateStyle: 'medium', timeZone: 'UTC' })
export const today = () => new Intl.DateTimeFormat('en-CA', { timeZone: 'Australia/Brisbane' }).format(new Date())
// Fines due within this many days are flagged.
export const SOON = 7
const days = (n: number) => `${n} day${n === 1 ? '' : 's'}`
export const due = (n: number) => (n < 0 ? `Overdue by ${days(-n)}` : n === 0 ? 'Due today' : `Due in ${days(n)}`)
export const message = (e: unknown) => (e instanceof Error ? e.message : 'Something went wrong')
