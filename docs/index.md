# Polyfin Provider

The Polyfin provider manages the native Polyfin 0.60 administration API.
The first release focuses on server-scoped Stremio and Eclipse addons while
keeping addon removal explicit and irreversible operations outside Terraform.

## Requirements

| Name | Version |
|------|---------|
| OpenTofu | 1.11 or later; Atlantis is qualified with 1.13.1 |
| Terraform | 1.14 or later when using Terraform instead of OpenTofu |
| Polyfin | 0.60.x native administration API; `polyfin_playback_source_policy` needs 0.87 or later |

## Authentication

The provider uses native administrator authentication. Configure either a
protected cookie file or protected username and password files in the process
environment:

```text
POLYFIN_ENDPOINT=https://polyfin.example.invalid
POLYFIN_ADMIN_USERNAME_FILE=/run/secrets/polyfin-admin-username
POLYFIN_ADMIN_PASSWORD_FILE=/run/secrets/polyfin-admin-password
```

The provider never accepts credentials as Terraform attributes. Do not put
credentials, cookies, or tokenized manifest URLs in Git, variables committed
to a repository, state, plans, or logs. Atlantis should receive these files
through its approved Doppler projection.

## Provider configuration

```terraform
terraform {
  required_providers {
    polyfin = {
      source  = "registry.terraform.io/SmadjaPaul/polyfin"
      version = "~> 0.1"
    }
  }
}

provider "polyfin" {
  endpoint = var.polyfin_endpoint
}
```

## Resources and data sources

- [`polyfin_addon`](resources/addon.md) installs and updates one native addon.
- [`polyfin_public_address`](resources/public_address.md) owns the canonical
  public origin used for OIDC redirects and links.
- [`polyfin_playback_languages`](resources/playback_languages.md) owns the
  server-wide default audio and subtitle languages.
- [`polyfin_playback_source_policy`](resources/playback_source_policy.md) owns
  the server-wide **Send apps to the source** setting (Polyfin 0.87 or later):
  `owners`, `everyone` or `none`. The state of the former boolean switch is
  migrated by the provider, on becoming `everyone` and off becoming `owners`:
  see [migration](resources/playback_source_policy.md#migration-from-the-former-switch).
- [`polyfin_identity_provider`](resources/identity_provider.md) owns Settings >
  Security > Identity provider (OIDC single sign-on).
- [`polyfin_known_proxies`](resources/known_proxies.md) owns Settings >
  Security > Known proxies.
- [`polyfin_version_order`](resources/version_order.md) owns the server-wide
  version order (preferred audio language first, for example).
- [`polyfin_user`](resources/user.md) owns one local account, for example a
  service account, and [changes its password](resources/user.md#changing-the-password)
  in place.
- [`polyfin_addons`](data-sources/addons.md) reads redacted addon summaries.

The provider refuses implicit destruction. Removing `polyfin_addon` from
configuration produces a diagnostic and leaves the native addon untouched.

## Acceptance

- [Non-admin onboarding journey](journey-non-admin.md): the path of a plain
  user, from the sign-in of a synthetic account to the playback on a television.

## Versioning and rollback

Provider releases are immutable, signed GoReleaser GitHub releases. Pin an
explicit version in each root and regenerate the lock file only after the
published version is visible in the Registry. If a release must be rolled
back, stop the affected plan/apply, pin the last known-good provider version,
run a plan, and restore the previous configuration. Do not delete or replace a
published tag or release, and do not remove the native addon through
Terraform.

A schema change that renames or retypes an attribute migrates the saved
state through the provider's state upgrader, so the state of a previous
provider release is read and rewritten by the provider itself. The
configuration of the root follows the new attribute in the same change, and
the rollback of such a migration restores the state saved before it, because
Terraform refuses a saved state that is newer than the schema of the
provider.

