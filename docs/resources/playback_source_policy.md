# Resource: polyfin_playback_source_policy

Owns only Polyfin's server-wide **Send apps to the source** setting
(Settings > Playback). Requires Polyfin 0.87 or later; the property is absent
on older servers and the resource then fails instead of guessing. Since
Polyfin 0.87 the setting is a choice and not a switch: the former boolean
`sendAppsToSource` is gone upstream, and a server that migrated from it
keeps its meaning (on became **Everyone**, off **Owners only**).

```hcl
resource "polyfin_playback_source_policy" "server" {
  send_to_source = "owners"
}
```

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
