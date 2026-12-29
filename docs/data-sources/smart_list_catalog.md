# Data source: polyfin_smart_list_catalog

Finds one catalog a server smart list may draw from, by the addon name and the
catalog name the list editor shows (Content > Libraries > Add a smart list).
It returns the two ids a `polyfin_smart_list` needs, so a configuration never
holds an addon id.

```hcl
data "polyfin_smart_list_catalog" "films" {
  addon_name   = "Cinemeta"
  catalog_name = "Popular"
  type         = "movie"
}
```

- `addon_name`, `catalog_name`: required, exact names.
- `type`: `movie` or `series`. Give it when the name exists for both.
- `addon_id`, `catalog_id`: results.
- It fails when no catalog, or more than one, matches: it never picks one.
- Read-only: it needs an administrator session and writes nothing.
