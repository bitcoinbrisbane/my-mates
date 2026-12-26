import { useEffect, useState } from 'react'
import { NotOpen, type Session, current, signIn, signOut } from './api'
import { ClaimList } from './ClaimList'
import { ClaimPage } from './ClaimPage'
import { message } from './claims'

// The page is chosen by the part of the address after #, as #/claims/<id>, so
// the server only ever has to serve one file.
function usePath() {
  const [path, setPath] = useState(location.hash.slice(1))
  useEffect(() => {
    const changed = () => { setPath(location.hash.slice(1)); window.scrollTo(0, 0) }
    addEventListener('hashchange', changed)
    return () => removeEventListener('hashchange', changed)
  }, [])
  return path
}

export function App() {
  // undefined while loading, null when signed out.
  const [session, setSession] = useState<Session | null>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const path = usePath()

  useEffect(() => {
    current().then(setSession).catch((e) => setError(e instanceof NotOpen ? e.message : message(e)))
  }, [])

  async function run(what: () => Promise<Session | null>) {
    setBusy(true)
    setError('')
    try {
      setSession(await what())
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy(false)
    }
  }
  const out = <button disabled={busy} onClick={() => run(() => signOut().then(() => null))}>Sign out</button>

  let body
  if (session === undefined) body = error ? null : <p className="muted">Loading…</p>
  else if (session === null) {
    body = (
      <>
        <h1>Mates Parking admin</h1>
        <p>Sign in with the passkey you made on the Mates Parking website.</p>
        <button className="go" disabled={busy} onClick={() => run(signIn)}>Sign in with passkey</button>
      </>
    )
  } else if (!session.admin) {
    body = (
      <>
        <h1>Not an admin</h1>
        <p>You’re signed in{session.rego && <> as <strong>{session.rego}</strong></>}, but this account can’t review claims. Admins are added by hand. Ask for this account to be added:</p>
        <p><code>{session.id}</code></p>
        {out}
      </>
    )
  } else {
    const claim = path.match(/^\/claims\/([^/]+)$/)
    body = claim ? <ClaimPage id={claim[1]} /> : <ClaimList />
  }

  return (
    <main>
      {session?.admin && <div className="bar"><a className="brand" href="#/">Mates Parking admin</a>{out}</div>}
      {error && <p role="alert" className="error">{error}</p>}
      {body}
    </main>
  )
}
