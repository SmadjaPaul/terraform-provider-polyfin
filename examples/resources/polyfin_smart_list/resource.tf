data "polyfin_smart_list_catalog" "kitsu_anime" {
  addon_name   = "Kitsu"
  catalog_name = "Top Anime"
  type         = "series"
}

# Series in Korean or Japanese, anime left out: the countries are an
# alternative (match "any") inside the group that also asks for series.
resource "polyfin_smart_list" "drama" {
  name     = "Drama"
  shown_as = "library"
  catalogs = [{
    addon_id   = data.polyfin_smart_list_catalog.kitsu_anime.addon_id
    type       = "series"
    catalog_id = data.polyfin_smart_list_catalog.kitsu_anime.catalog_id
  }]
  rules_json = jsonencode({
    field = "group", match = "all", rules = [
      { field = "type", value = "series" },
      { field = "group", match = "any", rules = [
        { field = "country", value = "South Korea" },
        { field = "country", value = "Japan" },
      ] },
    ]
  })
  exclude_json = jsonencode({
    field = "group", match = "any", rules = [{ field = "genre", value = "Animation" }]
  })
}
