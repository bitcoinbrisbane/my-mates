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

## What's next

See the [open issues](https://github.com/bitcoinbrisbane/my-mates/issues).
