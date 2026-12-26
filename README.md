# my-mates

Mates Parking: tap when you park, and members share the cost if you get a fine or a tow.

| Folder | What it is |
| --- | --- |
| `ios` | iPhone app, SwiftUI. The Xcode project is made by [XcodeGen](https://github.com/yonaskolb/XcodeGen) |
| `web` | Public website, React and TypeScript |
| `admin` | Admin site for reviewing claims, React and TypeScript |
| `api` | GraphQL API in Go, using [gqlgen](https://gqlgen.com). The schema is `api/graph/schema.graphqls` |

## Run it

    make api-setup   # first time, and after changing the schema
    make api         # then, in other terminals:
    make web
    make admin
    make ios

After the first `make api-setup`, commit `api/go.sum` and the two generated files in `api/graph`.

## Not built yet

- **Passkey sign-in.** In development the apps send an `X-Dev-User` header. The server ignores it unless `APP_ENV=development`, so nobody can sign in to production yet.
- **Apple Pay.** Nothing takes payment.
- **A database.** Data is in memory and resets when the API restarts.
- **Sign and fine photos, reminders and the Lock Screen timer.**

Prices, limits and the two claims a year are samples. They are in `api/internal/cover/cover.go`.
