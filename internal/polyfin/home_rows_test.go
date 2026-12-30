package polyfin

import (
	"encoding/json"
	"testing"
)

func TestHomeRowBodyCarriesTheCatalogForEveryone(t *testing.T) {
	b, err := json.Marshal(homeRowBodyOf(HomeRow{
		Name: "Films populaires", Kind: "catalog", Place: "top", AddonID: "a",
		CatalogType: "movie", CatalogID: "c", Count: 3,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]any{
		"name": "Films populaires", "kind": "catalog", "place": "top", "addonId": "a",
		"catalogType": "movie", "catalogId": "c", "everyone": true, "count": float64(3),
		"collectionId": "", "playlistId": "",
	} {
		if got[k] != want {
			t.Errorf("%s = %v, want %v", k, got[k], want)
		}
	}
	if u, ok := got["users"].([]any); !ok || len(u) != 0 {
		t.Errorf("users = %v, want an empty list", got["users"])
	}
}
