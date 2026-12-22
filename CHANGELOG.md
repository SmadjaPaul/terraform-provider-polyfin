# Changelog

## Unreleased

### Added

- `polyfin_user`: new optional attribute `password_wo_version`. Changing it sends
  `password_wo` again and replaces the password in place, without recreating the
  account. The password stays write-only and never enters the state.

### Notes

- Polyfin signs an account out of all its devices when its password changes: its
  apps must sign in again.
- Existing configurations plan no change. Adding `password_wo_version` to an
  existing account sends its `password_wo` once.
