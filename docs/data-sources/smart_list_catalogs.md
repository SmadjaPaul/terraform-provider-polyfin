# Data source: polyfin_smart_list_catalogs

Lists every catalog a server smart list may draw from, with the addon and
catalog names the list editor shows. Use it once to learn the exact names that
`polyfin_smart_list_catalog` expects.

```hcl
data "polyfin_smart_list_catalogs" "all" {}

output "smart_list_catalogs" {
  value = data.polyfin_smart_list_catalogs.all.catalogs
}
```

- `catalogs`: each entry has `addon_name`, `catalog_name`, `type` (`movie` or
  `series`), `addon_id` and `catalog_id`.
- Read-only, administrator session needed. It holds no manifest address, key or
  cookie.
