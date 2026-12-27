import { useEffect, useState } from 'react'
import { dollars, gql } from './api'

export type Plan = {
  size: 'SMALL' | 'MEDIUM' | 'LARGE'
  limitCents: number
  claimsPerYear: number
  covers: (keyof typeof KINDS)[]
  prices: { parksPerMonth: number; priceCents: number }[]
}

export const SIZES = { SMALL: 'Small', MEDIUM: 'Medium', LARGE: 'Large' }
const KINDS = {
  EXPIRED_METER: 'Expired meter fines',
  OVERSTAY: 'Overstay fines',
  LOADING_ZONE: 'Loading zone fines',
  NO_STOPPING: 'No-stopping fines',
  TOWING: 'Towing and holding yard fees',
}
// The website offers one price for each size: the one for this many parks a
// month. The API has prices for other allowances too.
export const PARKS = 20

const NUMBERS = ['No', 'One', 'Two', 'Three', 'Four', 'Five']

// Prices and limits come from the API, so the site can't drift from the app.
export function usePlans() {
  const [plans, setPlans] = useState<Plan[]>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    gql<{ plans: Plan[] }>('{ plans { size limitCents claimsPerYear covers prices { parksPerMonth priceCents } } }')
      .then((d) => setPlans(d.plans))
      .catch(() => setFailed(true))
  }, [])
  return { plans, failed }
}

export function Plans() {
  const { plans, failed } = usePlans()

  if (failed) return <p role="alert" className="error">Prices didn’t load. Refresh the page to try again.</p>
  if (!plans) return <p className="muted">Loading prices…</p>
  const claims = plans[0]?.claimsPerYear ?? 0
  return (
    <>
      <div className="plans">
        {plans.map((plan) => {
          const price = plan.prices.find((p) => p.parksPerMonth === PARKS)
          return (
            <section className="plan" key={plan.size}>
              <div className="plan-top">
                <h3>{SIZES[plan.size]}</h3>
                {price && <p className="price">{dollars(price.priceCents)}<span> a month</span></p>}
              </div>
              <ul>{plan.covers.map((k) => <li key={k}>{KINDS[k]}</li>)}</ul>
              <p className="muted">Up to {dollars(plan.limitCents)} each time</p>
            </section>
          )
        })}
      </div>
      <p className="muted">Up to {PARKS} parks a month and {(NUMBERS[claims] ?? String(claims)).toLowerCase()} claim{claims === 1 ? '' : 's'} a year on every size.</p>
    </>
  )
}
