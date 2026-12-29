data "polyfin_smart_list_catalog" "films" {
  addon_name   = "Cinemeta"
  catalog_name = "Popular"
  type         = "movie"
}
