# Resource: polyfin_playback_source_policy

Owns only Polyfin's server-wide **Send apps to the source** setting
(Settings > Playback). Requires Polyfin 0.87 or later; the property is absent
on older servers and the resource then fails instead of guessing. Since
Polyfin 0.87 the setting is a choice and not a switch: the former boolean
`sendAppsToSource` is gone upstream, and a server that migrated from it
keeps its meaning (on became **Everyone**, off **Owners only**).

```hcl
resource "polyfin_playback_source_policy" "server" {
  send_to_source          = "everyone"
  redirect_android_ranges = true # optional, Polyfin 0.158+
}
```

`redirect_android_ranges` is **Allow redirects for Android TV and Moonfin**:
Polyfin relays the HTTPS video ranges of those apps since 0.127.0 unless it is
on (0.158.0). Left unset, the server keeps its value.

- `owners` (Polyfin's default): an app is sent to the version's source, the
  debrid CDN, only when its user owns that source. An administrator is sent
  to the server's addons and a user to their own; every other play is relayed
  through the server, which uses its bandwidth.
- `everyone`: every app is sent to the source it can reach, so the video bytes
  skip the server. The stream address, which can hold the key an addon was
  configured with, is then visible to every user's device.
- `none`: every play is relayed through the server, administrators' and addon
  owners' included; a source sees only the server's address.

A version that must be converted or repackaged is read through the server
whatever this value is. An IPTV source is never sent to: Polyfin builds its
addresses from the stored account.

The resource sends only `sendToSource` on upstream's partial
`PUT /admin/api/settings` and re-reads it to verify. It never touches the
public address, OIDC credentials, languages, version order or other settings.
A choice the server does not know is refused before the write. Import with ID
`server`. Deletion intentionally fails.

Upstream contract:
https://github.com/moodiness/polyfin/blob/v0.89.2/docs/playback.md#who-is-sent-to-the-source
and the settings document itself, where `sendToSource` is one of
`accounts.SendToSourceChoices`:
https://github.com/moodiness/polyfin/blob/v0.89.2/internal/admin/users.go

## Migration from the former switch

The resource was published with the boolean switch `send_apps_to_source`,
which is schema version 0. The choice `send_to_source` is schema version 1.
Terraform asks the provider to upgrade a state that is older than the schema
the provider advertises, and the provider migrates it: the switch is
converted the way Polyfin's own migration of the setting converts it, on
becoming `everyone` and off becoming `owners`.

The migration rewrites the state only. It never calls Polyfin, and the
setting the server holds is left untouched.

The configuration must follow the state in the same change:

```hcl
# before, with provider 0.1.9
resource "polyfin_playback_source_policy" "server" {
  send_apps_to_source = true
}

# after
resource "polyfin_playback_source_policy" "server" {
  send_to_source = "everyone"
}
```

The migrated state holds the same meaning as the setting the server already
holds, so the plan is empty when the configuration is updated this way. A
saved state that does not hold the former switch, or that does not hold the
singleton identity, is refused: the provider never guesses a value. Such a
state is recovered by importing the resource with the identifier `server`,
after the configuration has been updated.

### Rollback of the migration

The migration is a state change, so it is rolled back like any other state
change:

1. Stop the plans and applies of the affected root.
2. Restore the state saved before the migration. A state of schema version 1
   is not readable by provider 0.1.9: Terraform refuses a saved state that is
   newer than the schema of the provider, so the previous state file is the
   rollback point, not the provider version alone.
3. Pin the last known-good provider version, restore the former
   `send_apps_to_source` configuration and review the plan.

The native setting is never reset by the rollback: the resource refuses
destruction, and the server keeps the choice it holds.
