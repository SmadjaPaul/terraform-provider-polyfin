# terraform-provider-polyfin

A security-first OpenTofu/Terraform provider for the native **Polyfin v0.60**
administration API, published as `SmadjaPaul/polyfin` after the first qualified
GPG-signed Registry release.

## Initial scope

- `polyfin_addon`: declarative Stremio/Eclipse source with a write-only
  manifest URL, non-secret rotation counter and explicit enabled flag.
  Import uses Polyfin's **installation UUID**, not the manifest ID.
- Private AIOStreams integration: `polyfin_addon.manifest_url_wo` accepts
  `http://service.namespace.svc.cluster.local/…/manifest.json` exclusively
  on Kubernetes Service DNS; public HTTP and arbitrary LAN/IP addresses
  remain rejected. Use a dedicated service/identity NetworkPolicy. This is a
  source-level capability, not an AIOStreams deployment or live import.
- `polyfin_public_address` singleton resource: declarative HTTPS canonical origin for OIDC redirect and links. Updates only the `publicAddress` key on upstream's partial admin settings API; prevents destroy/reset and does not own other settings.
- `polyfin_playback_source_policy` singleton resource: the server-wide "Send apps to the source" setting (Polyfin 0.87+), a choice among `owners`, `everyone` and `none`, sent as a partial `sendToSource` update and read back; destroy is blocked. The state of the former boolean switch is migrated by the provider itself (on becomes `everyone`, off becomes `owners`).
- `polyfin_known_proxies` singleton resource: Settings > Security > Known proxies, canonical entries only, partial `knownProxies` update read back; destroy is blocked.
- `polyfin_version_order` singleton resource: the server-wide version order (for example `language` first to rank the preferred audio language), partial `versionOrder` update read back; destroy is blocked.
- `polyfin_identity_provider` singleton resource: Settings > Security > Identity provider (OIDC issuer, client ID, write-only client secret, claims), partial update read back; destroy is blocked.
- `polyfin_user`: one local account, for example a service account, with a write-only password (`password_wo`) changed in place when `password_wo_version` changes.
- `polyfin_addons` data source: JSON summaries of only
  `id,name,kind,enabled`, never raw manifest URLs.

The provider refuses implicit addon deletion and refuses creation when
another installed source has the same display name. It does not access
playback history, profile data, family accounts or existing databases.

## Authentication

Set either `POLYFIN_ADMIN_COOKIE_FILE` to a protected session cookie,
or both `POLYFIN_ADMIN_USERNAME_FILE` and `POLYFIN_ADMIN_PASSWORD_FILE`
for native noninteractive login from Atlantis. Never pass these as Terraform
provider attributes, shell command arguments or checked-in variables.

## Local development

```sh
go test -race ./...
go vet ./...
```

See [architecture](docs/architecture.md) and [release checklist](docs/release.md).
Production Atlantis configuration and a Registry release are **not** part of
this bootstrap. No Polyfin admin cookie, TorBox key or manifest address is
included here.

The [non-admin onboarding journey](docs/journey-non-admin.md) walks the path
of a plain user, from the sign-in of a synthetic account to the playback.

Registry documentation is available in [docs/index.md](docs/index.md),
including the write-only manifest contract, import identity and rollback
procedure.
