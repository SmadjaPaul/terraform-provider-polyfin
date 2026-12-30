package provider

import (
	"strings"
	"testing"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
)

func TestAvailableCatalogsFiltersByTheRequestedName(t *testing.T) {
	all := []polyfin.SmartCatalogInfo{
		{AddonID: "a1", AddonName: "Kitsu", CatalogName: "Top Films", CatalogType: "movie", CatalogID: "secret-id-1"},
		{AddonID: "a1", AddonName: "Kitsu", CatalogName: "Popular", CatalogType: "series", CatalogID: "secret-id-2"},
		{AddonID: "a2", AddonName: "TMDB", CatalogName: "Korean", CatalogType: "series", CatalogID: "secret-id-3"},
	}
	got := availableCatalogs(all, "Kitsu", "FILM")
	if !strings.Contains(got, "1/2") || !strings.Contains(got, "Top Films~M") || strings.Contains(got, "Popular") {
		t.Fatalf("match filter: %s", got)
	}
	got = availableCatalogs(all, "Kitsu", "?")
	if !strings.Contains(got, "0/2") || !strings.Contains(got, "Popular~S") {
		t.Fatalf("no match lists the first ones: %s", got)
	}
	got = availableCatalogs(all, "Nope", "x")
	if !strings.Contains(got, `"Kitsu"`) || !strings.Contains(got, `"TMDB"`) {
		t.Fatalf("unknown addon lists sources: %s", got)
	}
	for _, s := range []string{availableCatalogs(all, "Kitsu", "film"), got} {
		if strings.Contains(s, "secret-id") || strings.Contains(s, "a1") {
			t.Fatal("ids must never appear")
		}
	}
}
