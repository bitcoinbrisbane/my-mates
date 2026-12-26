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
