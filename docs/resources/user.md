# Resource: polyfin_user

Creates one local Polyfin account through `POST /admin/api/users` (administrator
session required). Intended for service accounts such as `svc-music-assistant`.

The provider does not manage groups, parental control, devices or
identity-provider links. The name, administrator and hidden flags force a
replacement. The password and `enable_content_downloading` are updated in place.

The password is **write-only** (`password_wo`): it is sent at creation and each
time `password_wo_version` changes, and this resource never stores it in the plan
or the state. It needs OpenTofu 1.11+ or Terraform 1.11+. Never put it in Git.

## Changing the password

Give the new value to `password_wo` **and** change `password_wo_version` in the
same apply. The plan shows an in-place update of the version only, and the
provider sends `PATCH /admin/api/users/{id}` with `{"password": ...}`: the account
keeps its id, its history and its other settings.

- A new `password_wo` without a new version changes nothing: a write-only value
  cannot be compared with the former one.
- Adding `password_wo_version` to an account that had none (created by an earlier
  provider release, or imported) sends the password once. Removing it sends
  nothing.
- **Polyfin signs the account out of all its devices** when an administrator
  changes its password. Every app of the account must sign in again with the new
  one, even when the value sent is the same as before.
- Polyfin takes passwords of 8 characters at least and 256 bytes at most.
- When the change fails, the former version stays in the state and the next apply
  sends the password again.
- Do not manage the account the provider itself signs in with: its credential
  files would hold the former password at the next run.

An `ephemeral` variable keeps the value out of every state and plan. A
`random_password` resource is simpler, but **that resource stores its result in
the state**: only `polyfin_user` keeps it out.

## Example Usage

See `examples/resources/polyfin_user/resource.tf`.

## Argument Reference

- `name` (Required) Sign-in name.
- `password_wo` (Required, Write-only, Sensitive) Password, sent at creation and when
  `password_wo_version` changes.
- `password_wo_version` (Optional) Non-sensitive rotation counter. Change it to
  send `password_wo` again.
- `is_administrator` (Required) Administrator flag.
- `is_hidden` (Required) Hide the account from sign-in screens.
- `enable_content_downloading` (Optional, default `false`) The "Can download"
  permission (`PATCH /admin/api/users/{id}` with `{"downloads": ...}`; Jellyfin
  `CanDownload` / `EnableContentDownloading`). Music Assistant 2.10 marks every
  track of an account without it as unavailable (`No playable items found`), so
  a Music Assistant service account needs `true`. Only this permission is
  written: every other setting of the account is left as is. A change is an
  in-place update; drift made in the Polyfin interface is detected and reverted.

## Attribute Reference

- `id` Polyfin user id. Import: `tofu import polyfin_user.name <id>` (the password and its
  version are then unknown).

Destroying the resource deletes the account (`DELETE /admin/api/users/{id}`).
