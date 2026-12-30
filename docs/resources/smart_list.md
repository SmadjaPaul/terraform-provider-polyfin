# Resource: polyfin_smart_list

Owns one server-wide smart list (Content > Libraries > Add a smart list):
the catalogs it draws from, its rules and exclusions, its sort and maximum,
and whether apps show it as a library or a collection. It owns nothing else:
not the original libraries, not users, not their visible libraries.

```hcl
resource "polyfin_smart_list" "films" {
  name     = "Films"
  shown_as = "library"
  catalogs = [
    { addon_id = "…", type = "movie", catalog_id = "…" },
  ]
}
```

- `name`: unique among the server's lists. Creating a list whose name exists
  is refused instead of adding a second one.
- `catalogs`: at least one. Read the ids with `polyfin_smart_list_catalog`.
- `rules_json`, `exclude_json`: a JSON group `{"field":"group","match":"all|any","rules":[…]}`
  (use `jsonencode`). Fields are those Polyfin documents (`genre`, `country` (ISO 3166-1 alpha-2 code, e.g. `KR`),
  `type`, `year`, `tag`, …); `not` negates a rule; groups nest. An unknown JSON
  key is refused at plan time. Left out, the list keeps every title of its
  catalogs, and nothing is excluded. Alternatives (Korea or Japan: ISO codes `KR` and `JP`) are a nested
  group with `match = "any"`, not two rules of an `all` group.
- `shown_as`: `library` (default) or `collection`. `sort`: `catalog` (default),
  `premiere`, `latestEpisode`, `seasonPremiere`, `rating`, `name`, `random`,
  `datePlayed`. `max_items`: 1 to 20000.
- Needs Polyfin >= 0.157 so that the apps' genre, year and tag filters work on
  lists.
- **Import** a list made by hand with its id, or with `name:<name>`, for example
  `tofu import polyfin_smart_list.films name:Films`. Run the plan after the import:
  a rule the configuration spells differently shows as a change.
- Destroy deletes the list (an explicit plan line); it touches no title, no
  user and no original library.
