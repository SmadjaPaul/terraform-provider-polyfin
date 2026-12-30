# Discover the exact addon and catalog names, then read them in a plan.
data "polyfin_smart_list_catalogs" "all" {}

output "smart_list_catalogs" {
  value = data.polyfin_smart_list_catalogs.all.catalogs
}
