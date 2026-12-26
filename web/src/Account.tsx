import { type FormEvent, useEffect, useState } from 'react'
import { dollars, gql } from './api'
import { NotOpen, type Session, current, register, signIn, signOut, supported } from './passkey'
import { SIZES, usePlans } from './Plans'

const STATES = ['ACT', 'NSW', 'NT', 'QLD', 'SA', 'TAS', 'VIC', 'WA']
const message = (e: unknown) => (e instanceof Error ? e.message : 'Something went wrong')

type Member = { name: string; plate: string; state: string; size: keyof typeof SIZES; parksPerMonth: number; parksUsed: number; claimsUsed: number }
const MEMBER = 'name plate state size parksPerMonth parksUsed claimsUsed'

export function Account() {
  // undefined while loading, null when signed out.
  const [session, setSession] = useState<Session | null>()
  const [closed, setClosed] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    current().then(setSession).catch((e) => (e instanceof NotOpen ? setClosed(true) : setError(message(e))))
  }, [])

  // Runs one thing at a time and shows what went wrong.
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

  let body
  if (closed) body = <p className="lead">Signing in isn’t open yet. It’s coming with the iPhone app.</p>
  else if (session === undefined) body = error ? null : <p className="muted">Loading…</p>
  else if (session === null) body = <SignedOut busy={busy} run={run} />
  else if (!session.member) body = <Join session={session} onJoined={() => setSession({ ...session, member: true })} />
  else body = <Cover />

  return (
    <article className="wrap account">
      <h1>Your account</h1>
      {error && <p role="alert" className="error">{error}</p>}
      {body}
      {session && (
        <p><button disabled={busy} onClick={() => run(() => signOut().then(() => null))}>Sign out</button></p>
      )}
    </article>
  )
}

function SignedOut({ busy, run }: { busy: boolean; run: (what: () => Promise<Session | null>) => void }) {
  if (!supported()) return <p className="lead">This browser can’t use passkeys. Try a newer one, or your phone.</p>
  function join(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    run(() => register(String(form.get('rego')), String(form.get('state'))))
  }
  return (
    <div className="two">
      <form className="plan" onSubmit={join}>
        <h2>New here?</h2>
        <p className="muted">Make a passkey with your face, finger or PIN. No password to remember.</p>
        <div className="row">
          <label>Rego <input name="rego" required size={10} maxLength={12} autoCapitalize="characters" autoComplete="off" /></label>
          <StateSelect />
        </div>
        <button className="go" disabled={busy}>Continue with passkey</button>
      </form>
      <div className="plan">
        <h2>Been here before?</h2>
        <p className="muted">Use the passkey you made last time.</p>
        <button disabled={busy} onClick={() => run(signIn)}>Sign in</button>
      </div>
    </div>
  )
}

function StateSelect() {
  return (
    <label>State
      <select name="state" defaultValue="QLD">{STATES.map((s) => <option key={s}>{s}</option>)}</select>
    </label>
  )
}

function Join({ session, onJoined }: { session: Session; onJoined: () => void }) {
  const { plans, failed } = usePlans()
  const [size, setSize] = useState<keyof typeof SIZES>('MEDIUM')
  const [parks, setParks] = useState(20)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  if (failed) return <p role="alert" className="error">Prices didn’t load. Refresh the page to try again.</p>
  if (!plans) return <p className="muted">Loading prices…</p>
  const price = (s: string) => plans.find((p) => p.size === s)?.prices.find((p) => p.parksPerMonth === parks)?.priceCents

  async function join(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    setBusy(true)
    setError('')
    try {
      await gql('mutation($input: SignUpInput!) { signUp(input: $input) { id } }', {
        // Members aren't asked for a name, so the rego stands in for it.
        input: { name: session.rego, plate: session.rego, state: session.state || form.get('state'), size, parksPerMonth: parks },
      })
      onJoined()
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="join" onSubmit={join}>
      <p className="lead">Rego <strong>{session.rego}</strong>{session.state && ` (${session.state})`}</p>
      {!session.state && <StateSelect />}
      <h2>Pick your cover</h2>
      <div className="row" role="group" aria-label="Size">
        {plans.map((p) => (
          <button type="button" key={p.size} aria-pressed={size === p.size} onClick={() => setSize(p.size)}>
            {SIZES[p.size]} · {dollars(price(p.size) ?? 0)}
          </button>
        ))}
      </div>
      <p id="often" className="ask">How many times do you park a month?</p>
      <div className="row" role="group" aria-labelledby="often">
        {plans[0]?.prices.map((p) => (
          <button type="button" key={p.parksPerMonth} aria-pressed={parks === p.parksPerMonth} onClick={() => setParks(p.parksPerMonth)}>
            Up to {p.parksPerMonth}
          </button>
        ))}
      </div>
      {error && <p role="alert" className="error">{error}</p>}
      <p className="total"><span className="price">{dollars(price(size) ?? 0)}</span> a month</p>
      <button className="button go" disabled={busy}>Join</button>
    </form>
  )
}

function Cover() {
  const [member, setMember] = useState<Member>()
  const [error, setError] = useState('')
  const { plans } = usePlans()
  useEffect(() => {
    gql<{ me: Member }>(`{ me { ${MEMBER} } }`).then((d) => setMember(d.me)).catch((e) => setError(message(e)))
  }, [])
  if (error) return <p role="alert" className="error">{error}</p>
  if (!member) return <p className="muted">Loading your cover…</p>
  const plan = plans?.find((p) => p.size === member.size)
  const rows = [
    ['Rego', `${member.plate} (${member.state})`],
    ['Cover', SIZES[member.size] + (plan ? `, up to ${dollars(plan.limitCents)} each time` : '')],
    ['Parks this month', `${member.parksUsed} of ${member.parksPerMonth}`],
    ['Claims this year', `${member.claimsUsed}${plan ? ` of ${plan.claimsPerYear}` : ''}`],
  ]
  return (
    <>
      <dl className="plan facts">
        {rows.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}
      </dl>
      <p className="muted">Parking and claims are in the iPhone app.</p>
    </>
  )
}
