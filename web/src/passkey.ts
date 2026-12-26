// Passkey sign-up and sign-in against the API's /auth/ endpoints. The session
// is a cookie that scripts can't read, so nothing is kept here.

/** rego is what they signed up with. state is '' for people from before regos were asked for. */
export type Session = { id: string; rego: string; state: string; admin: boolean; member: boolean }

/** Thrown when this site has no passkeys set up, as before a domain is chosen. */
export class NotOpen extends Error {}

async function call<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch('/auth/' + path, {
    method: body === undefined ? 'GET' : 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 404) throw new NotOpen('Signing in isn’t open yet.')
  const out = await res.json().catch(() => ({ error: `The server answered ${res.status}` }))
  if (!res.ok) throw new Error(out.error)
  return out
}

/** The person signed in, or null. */
export async function current(): Promise<Session | null> {
  const res = await fetch('/auth/me')
  if (res.status === 404) throw new NotOpen('Signing in isn’t open yet.')
  return res.ok ? res.json() : null
}

type Begun = { id: string; options: { publicKey: unknown } }

// The browser's own way of saying the person closed the prompt.
function friendly(e: unknown): Error {
  if (e instanceof DOMException && e.name === 'NotAllowedError') return new Error('No passkey was used. Try again when you’re ready.')
  return e instanceof Error ? e : new Error('Something went wrong')
}

/** Makes a passkey on this device, labelled with the rego, and signs in with it. */
export async function register(rego: string, state: string): Promise<Session> {
  const { id, options } = await call<Begun>('register/begin', { rego, state })
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey as PublicKeyCredentialCreationOptionsJSON)
  const made = await navigator.credentials.create({ publicKey }).catch((e) => { throw friendly(e) })
  return call<Session>('register/finish?id=' + id, (made as PublicKeyCredential).toJSON())
}

/** Signs in with a passkey the device already has. */
export async function signIn(): Promise<Session> {
  const { id, options } = await call<Begun>('signin/begin', {})
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey as PublicKeyCredentialRequestOptionsJSON)
  const got = await navigator.credentials.get({ publicKey }).catch((e) => { throw friendly(e) })
  return call<Session>('signin/finish?id=' + id, (got as PublicKeyCredential).toJSON())
}

export const signOut = () => call<object>('signout', {})

export const supported = () => typeof PublicKeyCredential !== 'undefined' && 'parseCreationOptionsFromJSON' in PublicKeyCredential
