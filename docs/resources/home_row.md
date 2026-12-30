# Resource: polyfin_home_row

Owns one catalog row of the web player's home page, shown to every user
(Settings > Web player > Home rows). It owns nothing else: not the other rows,
not the libraries, not users.

```hcl
resource "polyfin_home_row" "popular_movies" {
  name         = "Films populaires"
  addon_id     = "…"
  catalog_type = "movie"
  catalog_id   = "…"
}
```

- `name`: title of the row, unique among the home rows. Creating a row whose name
  exists is refused instead of adding a second one: import it with
  `tofu import polyfin_home_row.popular_movies name:Films populaires`, or by id.
- `addon_id`, `catalog_type` (`movie` or `series`), `catalog_id`: the catalog the
  row shows. Read them with the `polyfin_smart_list_catalogs` data source.
- `place`: only `top` (default), at the top of the home page.
- `titles`: number of titles the row asks for, 3 by default (the value Polyfin
  gives a new row).

Limits: this resource covers catalog rows shown to every user. Other kinds of row
(Top picks, playlists, collections), per-user rows, schedules and the order of the
rows stay in the Polyfin interface. Rows are added after the existing ones; reorder
them there if needed.

Destroying the resource deletes the row (`DELETE /admin/api/home-rows/{id}`), never
the catalog it showed.
