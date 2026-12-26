# my-mates

Mates Parking: tap when you park, and members share the cost if you get a fine or a tow.

| Folder | What it is |
| --- | --- |
| `ios` | iPhone app, SwiftUI. The Xcode project is made by [XcodeGen](https://github.com/yonaskolb/XcodeGen) |
| `web` | Public website, React and TypeScript |
| `admin` | Admin site for reviewing claims, React and TypeScript |
| `deploy` | Runs the API and Postgres in Docker on a VM. See [its README](deploy/README.md) |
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

    make api-setup   # first time, and after changing the schema
    make db          # Postgres, needs Docker
    make api         # then, in other terminals:
    make web
    make admin
    make ios

After the first `make api-setup`, commit `api/go.sum` and the two generated files in `api/graph`.

## Not built yet

- **Passkeys in the apps.** The API has sign-up and sign-in, but the iPhone app and admin site don't use them yet. In development they send an `X-Dev-User` header, which the server ignores unless `APP_ENV=development`.
- **Apple Pay.** Nothing takes payment.
- **Sign and fine photos, reminders and the Lock Screen timer.**

Prices, limits and the two claims a year are samples. They are in `api/internal/cover/cover.go`.
