export async function gql<T>(query: string, variables: Record<string, unknown> = {}): Promise<T> {
  const res = await fetch('/graphql', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ query, variables }),
  })
  if (!res.ok) throw new Error(`The server answered ${res.status}`)
  const body: { data?: T; errors?: { message: string }[] } = await res.json()
  if (body.errors?.length) throw new Error(body.errors[0].message)
  if (!body.data) throw new Error('The server sent no data')
  return body.data
}

export const dollars = (cents: number) =>
  new Intl.NumberFormat('en-AU', { style: 'currency', currency: 'AUD', minimumFractionDigits: cents % 100 ? 2 : 0 }).format(cents / 100)

// Signing in, against the API's /auth/ endpoints. The session is a cookie that
// scripts can't read. Accounts are made on the public website, not here.

export type Session = { id: string; rego: string; admin: boolean }

/** Thrown when the API has no passkeys set up, as before a domain is chosen. */
export class NotOpen extends Error {}

async function auth<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(import.meta.env.BASE_URL.replace(/\/admin\/$/, '/') + 'auth/' + path, {
    method: body === undefined ? 'GET' : 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 404) throw new NotOpen('Signing in isn’t set up on this server yet.')
  const out = await res.json().catch(() => ({ error: `The server answered ${res.status}` }))
  if (!res.ok) throw new Error(out.error)
  return out
}

/** The person signed in, or null. */
export const current = () => auth<Session>('me').catch((e) => { if (e instanceof NotOpen) throw e; return null })

export async function signIn(): Promise<Session> {
  const { id, options } = await auth<{ id: string; options: { publicKey: PublicKeyCredentialRequestOptionsJSON } }>('signin/begin', {})
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey)
  const got = await navigator.credentials.get({ publicKey }).catch((e) => {
    throw e instanceof DOMException && e.name === 'NotAllowedError' ? new Error('No passkey was used. Try again when you’re ready.') : e
  })
  return auth<Session>('signin/finish?id=' + id, (got as PublicKeyCredential).toJSON())
}

export const signOut = () => auth<object>('signout', {})
