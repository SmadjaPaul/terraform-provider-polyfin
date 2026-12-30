package provider

import (
	"strings"
	"testing"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
)

func TestAvailableCatalogsNamesTheAddonsCatalogsOrTheSources(t *testing.T) {
	all := []polyfin.SmartCatalogInfo{
		{AddonID: "a1", AddonName: "Kitsu", CatalogName: "Top", CatalogType: "series", CatalogID: "secret-id-1"},
		{AddonID: "a2", AddonName: "TMDB", CatalogName: "Korean", CatalogType: "series", CatalogID: "secret-id-2"},
	}
	got := availableCatalogs(all, "Kitsu")
	if !strings.Contains(got, `"Top" (series)`) || strings.Contains(got, "TMDB") {
		t.Fatalf("known addon: %s", got)
	}
	got = availableCatalogs(all, "Nope")
	if !strings.Contains(got, `"Kitsu"`) || !strings.Contains(got, `"TMDB"`) {
		t.Fatalf("unknown addon must list the sources: %s", got)
	}
	if strings.Contains(got, "secret-id") || strings.Contains(availableCatalogs(all, "Kitsu"), "a1") {
		t.Fatal("ids must never appear in the message")
	}
}
