# Changelog

## 0.1.12

### Added

- `polyfin_playback_source_policy`: new optional attribute
  `redirect_android_ranges` ("Allow redirects for Android TV and Moonfin",
  Polyfin 0.158+). Existing configurations plan no change.

## 0.1.11

### Added

- `polyfin_user`: new optional attribute `password_wo_version`. Changing it sends
  `password_wo` again and replaces the password in place, without recreating the
  account. The password stays write-only and never enters the state.

### Notes

- Polyfin signs an account out of all its devices when its password changes: its
  apps must sign in again.
- Existing configurations plan no change. Adding `password_wo_version` to an
  existing account sends its `password_wo` once.
