# Non-admin onboarding journey (PLT-900)

The harness of `internal/journey` walks the onboarding of a **synthetic**
non-admin account, from the sign-in to the playback on a television. The
account is a `polyfin_user` with `is_administrator = false`; the password
and the identity provider token are read from protected files.

| Step | What it proves | Result on the synthetic server |
|------|----------------|-------------------------------|
| sign-in | the account signs in and is not an administrator | PASS |
| playback profile | the server records the profile of the television | PASS |
| television playback | the item plays and the session of the device is listed | PASS |
| OIDC sign-in | the account of the identity provider is not an administrator | SKIP: no token given |

The results come from the synthetic server of the test, not from a Polyfin
server. The calls are `POST /Users/AuthenticateByName`, `POST
/Sessions/Capabilities/Full`, `POST /Items/{id}/PlaybackInfo`, `POST
/Sessions/Playing`, `GET /Sessions` and `GET /Users/Me`.

Run it against a Polyfin server, the sandbox of `testdata/acceptance`:

```sh
export POLYFIN_JOURNEY_ENDPOINT=http://127.0.0.1:18096
export POLYFIN_JOURNEY_NAME=polyfin-journey
export POLYFIN_JOURNEY_PASSWORD_FILE="$HOME/.config/polyfin-provider-acceptance/journey.password"
export POLYFIN_JOURNEY_ITEM_ID=<item-id>
export POLYFIN_JOURNEY_OIDC_TOKEN_FILE="$HOME/.config/polyfin-provider-acceptance/journey.oidc"
go test -run TestNonAdminJourney -v ./internal/journey/
```

The test prints the result of every step and fails when one of them fails.
The run against a real Polyfin is the acceptance of this ticket: it did not
run in the agent pod, which has no Docker.
