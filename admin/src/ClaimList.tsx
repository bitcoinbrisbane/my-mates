import { useCallback, useEffect, useState } from 'react'
import { Actions } from './Actions'
import { gql } from './api'
import { CLAIM, type Claim, STATUSES, type Status, message } from './claims'
import { Summary } from './Summary'

const PAGE = 50

export function ClaimList() {
  const [status, setStatus] = useState<Status>('PENDING')
  const [claims, setClaims] = useState<Claim[]>()
  const [total, setTotal] = useState(0)
  const [error, setError] = useState('')
  const [more, setMore] = useState(false)

  // Loads one page. offset 0 starts the list again.
  const load = useCallback(async (status: Status, offset: number) => {
    const d = await gql<{ claims: Claim[]; claimCount: number }>(
      `query($status: ClaimStatus, $limit: Int, $offset: Int) { claimCount(status: $status) claims(status: $status, limit: $limit, offset: $offset) { ${CLAIM} } }`,
      { status, limit: PAGE, offset },
    )
    setTotal(d.claimCount)
    setClaims((old) => (offset && old ? [...old, ...d.claims.filter((c) => !old.some((o) => o.id === c.id))] : d.claims))
  }, [])

  useEffect(() => {
    setClaims(undefined)
    setError('')
    load(status, 0).catch((e) => setError(message(e)))
  }, [status, load])

  function showMore() {
    setMore(true)
    load(status, claims?.length ?? 0).catch((e) => setError(message(e))).finally(() => setMore(false))
  }

  return (
    <>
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
            <a className="open" href={`#/claims/${c.id}`} aria-label={`Open the claim for ${c.plate}`}><Summary claim={c} /></a>
            <Actions claim={c} onError={setError} onDone={() => load(status, 0).catch((e) => setError(message(e)))} />
          </li>
        ))}
      </ul>
      {claims && claims.length > 0 && (
        <p className="muted">
          Showing {claims.length} of {total}.{' '}
          {claims.length < total && <button disabled={more} onClick={showMore}>Show more</button>}
        </p>
      )}
    </>
  )
}
