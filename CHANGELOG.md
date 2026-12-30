# Changelog

## 0.1.16

### Changed

- `polyfin_smart_list_catalog`: the error now lists only the catalogs whose name contains the
  requested name, in a terse form that fits a CI log (PLT-1164).

## 0.1.15

### Changed

- `polyfin_smart_list_catalog`: a lookup that matches nothing, or several, now lists the
  available catalog names (names and types only) (PLT-1164).

## 0.1.14

### Added

- `polyfin_smart_list_catalogs` data source: every catalog a smart list may use, by name (PLT-1164).

## 0.1.13

### Added

- `polyfin_smart_list` resource and `polyfin_smart_list_catalog` data source (PLT-1164):
  server-wide smart lists (libraries made of catalogs, rules and exclusions).
  Import by id or `name:<name>`; creating a name that exists is refused.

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
