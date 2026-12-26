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
  const [parks, setParks] = useState(20)

  if (failed) return <p role="alert" className="error">Prices didn’t load. Refresh the page to try again.</p>
  if (!plans) return <p className="muted">Loading prices…</p>
  const claims = plans[0]?.claimsPerYear ?? 0
  return (
    <>
      <p id="often" className="ask">How many times do you park a month?</p>
      <div className="row" role="group" aria-labelledby="often">
        {plans[0]?.prices.map((p) => (
          <button key={p.parksPerMonth} aria-pressed={parks === p.parksPerMonth} onClick={() => setParks(p.parksPerMonth)}>
            Up to {p.parksPerMonth}
          </button>
        ))}
      </div>
      <div className="plans">
        {plans.map((plan) => {
          const price = plan.prices.find((p) => p.parksPerMonth === parks)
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
      <p className="muted">{NUMBERS[claims] ?? claims} claim{claims === 1 ? '' : 's'} a year on every size.</p>
    </>
  )
}
