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

## Signing in

People sign in with a passkey, on the website at `/account/`. A passkey belongs to a domain, so the API needs to be told which:

    PASSKEY_DOMAIN=matesparking.example
    PASSKEY_ORIGINS=https://matesparking.example

In development these default to `localhost` and the two sites' ports. Anywhere else, signing in is off until both are set. Changing the domain later locks everyone out, because their passkeys stay with the old one.

Admins are added by hand, in the database, and in no other way:

    INSERT INTO admins (user_id) VALUES ('...');

The admin site shows that id to anyone who signs in without being an admin. In development `make admin` skips sign-in and acts as the admin "alex"; run it as `SIGN_IN=1 make admin` to use a passkey there too.

## Hosting

One Docker image, built by the `Dockerfile` at the top: nginx serves the website at `/` and the admin site at `/admin`, and passes `/graphql` to the API beside it. It runs on DigitalOcean App Platform in Sydney with a Postgres database, as described by `.do/app.yaml`. CI deploys `main` after every job passes.

    docker build -t my-mates .
    docker run -p 8080:8080 -e DATABASE_URL=postgres://... my-mates

## What's next

See the [open issues](https://github.com/bitcoinbrisbane/my-mates/issues).
