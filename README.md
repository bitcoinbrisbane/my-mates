# my-mates

Mates Parking: tap when you park, and members share the cost if you get a fine or a tow.

| Folder | What it is |
| --- | --- |
| `ios` | iPhone app, SwiftUI. The Xcode project is made by [XcodeGen](https://github.com/yonaskolb/XcodeGen) |
| `web` | Public website, React and TypeScript |
| `admin` | Admin site for reviewing claims, React and TypeScript |
| `api` | GraphQL API in Go, using [gqlgen](https://gqlgen.com). The schema is `api/graph/schema.graphqls` |

## The iPhone app

These are the design mocks. The app itself is still a plain form.

### Sign up

<p>
  <img src="docs/screens/01-welcome.png" width="180" alt="Welcome">
  <img src="docs/screens/02-passkey.png" width="180" alt="Create a passkey with Face ID">
  <img src="docs/screens/03-your-car.png" width="180" alt="Enter your number plate">
  <img src="docs/screens/04-pick-your-cover.png" width="180" alt="Pick small, medium or large cover">
  <img src="docs/screens/05-apple-pay.png" width="180" alt="Pay monthly with Apple Pay">
</p>

### Park

<p>
  <img src="docs/screens/06-park.png" width="180" alt="Start parking button and parks left">
  <img src="docs/screens/07-start-parking.png" width="180" alt="Check the sign and time limit">
  <img src="docs/screens/08-parked.png" width="180" alt="Parked, with the time to move by">
  <img src="docs/screens/09-lock-screen.png" width="180" alt="Lock Screen reminder">
</p>

### Claim

<p>
  <img src="docs/screens/10-got-a-fine.png" width="180" alt="Scan a fine">
  <img src="docs/screens/11-been-towed.png" width="180" alt="Get help after a tow">
  <img src="docs/screens/12-claim-paid.png" width="180" alt="Claim paid">
  <img src="docs/screens/13-your-cover.png" width="180" alt="Your cover and what you have used">
</p>

## Run it

    make api-setup   # after changing the schema or the Go modules
    make db          # Postgres, needs Docker
    make api         # then, in other terminals:
    make web
    make admin
    make ios

`api/go.sum` and the generated files in `api/graph` are committed. After `make api-setup` changes them, commit the result: CI fails when they are out of date.

## Hosting

One Docker image, built by the `Dockerfile` at the top: nginx serves the website at `/` and the admin site at `/admin`, and passes `/graphql` to the API beside it. It runs on DigitalOcean App Platform in Sydney with a Postgres database, as described by `.do/app.yaml`. CI deploys `main` after every job passes.

    docker build -t my-mates .
    docker run -p 8080:8080 -e DATABASE_URL=postgres://... my-mates

## Signing in

People sign in with a passkey, and there are no passwords. Set `PASSKEY_DOMAIN` to the website's domain before anyone joins: passkeys belong to it, and changing it stops them all working. Until it is set, the API runs but nobody can sign in. `APPLE_APP_ID`, as `<team ID>.<bundle ID>`, lets the iPhone app use them.

Admins are added by hand, once they have made an account:

    SELECT id, name, created_at FROM accounts ORDER BY created_at DESC LIMIT 10;
    UPDATE accounts SET admin = true WHERE id = '...';

## Pricing maths

How a price follows from how often members get fined. The prices in the app are still samples, and nobody has measured the rates yet, so treat every result here as a worked example. An actuary should check the model before anyone pays.

### Inputs

| Symbol | Meaning |
| --- | --- |
| $`s`$ | Size: Small, Medium or Large |
| $`n`$ | Parks a month the member chose: 10, 20 or 40 |
| $`u`$ | Share of those parks they use, from 0 to 1 |
| $`K_s`$ | Kinds of event size $`s`$ covers |
| $`q_k`$ | Chance that one park leads to a payable event of kind $`k`$ |
| $`X_k`$ | Cost of that fine or tow |
| $`L_s`$ | Most paid on one claim: $150, $350 or $800 |
| $`c`$ | Claims allowed a year: 2 |
| $`e`$ | Running cost per member per month |
| $`f`$ | Payment fees, as a share of the price |
| $`\theta`$ | Share of the price kept to build reserves |

### Functions

**Event rate.** Events a member expects in a year:

```math
\lambda(s, n) = 12\,n\,u \sum_{k \in K_s} q_k
```

**Claims paid.** Events are taken as Poisson, $`M \sim \mathrm{Poisson}(\lambda)`$, and only the first two in a year are paid:

```math
g(\lambda) = \mathbb{E}[\min(M, 2)] = 2 - (2 + \lambda)\,e^{-\lambda}
```

**Average payout.** The cost of a claim after the limit:

```math
m(s) = \frac{\sum_{k \in K_s} q_k\,\mathbb{E}[\min(X_k, L_s)]}{\sum_{k \in K_s} q_k}
```

**Yearly claims cost** per member:

```math
C(s, n) = g(\lambda)\,m(s)
```

**Monthly price** that covers claims, costs, fees and reserves:

```math
P(s, n) = \frac{C(s, n)/12 + e}{1 - f - \theta}
```

**Loss ratio.** The share of income paid out in claims. Above $`1 - f - e/P`$ the pool loses money:

```math
\mathrm{LR} = \frac{C}{12\,P}
```

**Break-even rate.** The most events a year a price can carry, found numerically:

```math
\lambda^{*} = g^{-1}\!\left(\frac{12\,\bigl(P(1 - f) - e\bigr)}{m}\right)
```

**Spread.** How much one member's yearly claims vary, where $`J = \min(M, 2)`$ and $`\sigma`$ is the standard deviation of a payout:

```math
V(\lambda) = g(\lambda)\,\sigma^2 + \bigl(\mathbb{E}[J^2] - g(\lambda)^2\bigr)\,m^2
\qquad
\mathbb{E}[J^2] = \lambda e^{-\lambda} + 4\bigl(1 - (1 + \lambda)e^{-\lambda}\bigr)
```

**Starting reserve** for $`N`$ members, to get through a bad year 99 times in 100. Here $`\beta`$ is how much worse than expected the rate turns out, since people may take more risks once covered:

```math
R(N) = \max\!\Bigl(0,\; N\bigl(g(\beta\lambda)\,m + 12e\bigr) + 2.326\sqrt{N\,V(\beta\lambda)} - 12NP(1 - f)\Bigr)
```

**Learning from real claims.** With $`y`$ claims so far, blend the rate we see with the one we guessed. At 1,082 claims the real figures take over:

```math
\hat q = Z\,q_{\text{seen}} + (1 - Z)\,q_{\text{guess}}
\qquad
Z = \min\!\left(1, \sqrt{y / 1082}\right)
```

### What the sample prices can carry

The last column is the most often members can be fined before claims alone use up the price. It assumes every park is used, there are no costs or fees, and an average payout of $110 for Small, $180 for Medium and $300 for Large. Those payouts are guesses.

| Size | Parks a month | Price a month | Price a year | Most paid a year | Break-even events a year | Break-even per park |
| --- | --- | --- | --- | --- | --- | --- |
| Small | 10 | $6 | $72 | $300 | 0.69 | 1 in 173 |
| Small | 20 | $9 | $108 | $300 | 1.12 | 1 in 214 |
| Small | 40 | $14 | $168 | $300 | 2.18 | 1 in 220 |
| Medium | 10 | $11 | $132 | $700 | 0.79 | 1 in 152 |
| Medium | 20 | $16 | $192 | $700 | 1.25 | 1 in 193 |
| Medium | 40 | $24 | $288 | $700 | 2.40 | 1 in 200 |
| Large | 10 | $18 | $216 | $1,600 | 0.77 | 1 in 155 |
| Large | 20 | $26 | $312 | $1,600 | 1.21 | 1 in 199 |
| Large | 40 | $39 | $468 | $1,600 | 2.27 | 1 in 211 |

Heavy parkers get the best deal: going from 10 to 40 parks is four times the exposure for a little over twice the price. The two-claim limit makes up for only part of that.

### Worked example

Large, 20 parks a month, all used, with one event every 400 parks. Payouts average $300 with $`\sigma`$ of $200, $`e`$ is $2, $`f`$ is 2% and $`\theta`$ is 15%.

| Step | Result |
| --- | --- |
| $`\lambda`$ = 240 ÷ 400 | 0.60 events a year |
| $`g(\lambda)`$ | 0.573 claims a year |
| $`C`$ | $171.93 a year |
| $`P`$ | $19.67 a month |
| $`P`$ if the rate is 1.5 times higher | $27.14 a month, above the $26 sample price |
| $`R(1000)`$ with $`\beta`$ = 1.5 | $60,647, or about $61 a member |

### What the model leaves out

- Events aren't independent. A council blitz or a big event can fine many members on one day.
- People who get fined often are the most likely to join.
- The two-claim limit is treated as a calendar year. The API uses a rolling 12 months.
- GST, any stamp duty, fraud and the cost of reviewing claims.

## What's next

See the [open issues](https://github.com/bitcoinbrisbane/my-mates/issues).
