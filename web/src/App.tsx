import { useEffect, useState } from 'react'
import { dollars, gql } from './api'

type Plan = {
  size: 'SMALL' | 'MEDIUM' | 'LARGE'
  limitCents: number
  claimsPerYear: number
  covers: (keyof typeof KINDS)[]
  prices: { parksPerMonth: number; priceCents: number }[]
}

const SIZES = { SMALL: 'Small', MEDIUM: 'Medium', LARGE: 'Large' }
const KINDS = {
  EXPIRED_METER: 'Expired meter fines',
  OVERSTAY: 'Overstay fines',
  LOADING_ZONE: 'Loading zone fines',
  NO_STOPPING: 'No-stopping fines',
  TOWING: 'Towing and holding yard fees',
}

export function App() {
  const [plans, setPlans] = useState<Plan[]>()
  const [failed, setFailed] = useState(false)
  const [parks, setParks] = useState(20)

  useEffect(() => {
    gql<{ plans: Plan[] }>('{ plans { size limitCents claimsPerYear covers prices { parksPerMonth priceCents } } }')
      .then((d) => setPlans(d.plans))
      .catch(() => setFailed(true))
  }, [])

  return (
    <main>
      <h1>Mates Parking</h1>
      <p>Tap when you park. Get a ticket while you’re covered and your mates chip in to pay it.</p>
      {failed && <p role="alert" className="error">Prices didn’t load. Refresh the page to try again.</p>}
      {!plans && !failed && <p className="muted">Loading prices…</p>}
      {plans && (
        <>
          <p id="often"><strong>How many times do you park a month?</strong></p>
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
                  <h2>{SIZES[plan.size]}</h2>
                  {price && <p><span className="price">{dollars(price.priceCents)}</span> a month</p>}
                  <ul>{plan.covers.map((k) => <li key={k}>{KINDS[k]}</li>)}</ul>
                  <p className="muted">Up to {dollars(plan.limitCents)} a claim, {plan.claimsPerYear} claims a year</p>
                </section>
              )
            })}
          </div>
        </>
      )}
    </main>
  )
}
