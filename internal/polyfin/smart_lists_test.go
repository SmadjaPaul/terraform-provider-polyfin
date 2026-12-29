package polyfin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSmartListLifecycleWithoutProduction(t *testing.T) {
	lists := map[string]SmartList{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		const base = "/admin/api/scopes/shared/smart-lists"
		switch {
		case r.URL.Path == "/admin/api/session":
			fmt.Fprint(w, `{"user":{"isAdministrator":true}}`)
		case r.URL.Path == base && r.Method == "GET":
			out := []SmartList{}
			for _, l := range lists {
				out = append(out, l)
			}
			json.NewEncoder(w).Encode(out)
		case r.URL.Path == base && r.Method == "POST":
			var l SmartList
			if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
				t.Error(err)
			}
			if l.Exclude != nil {
				t.Errorf("exclusions must be left out when unset")
			}
			l.ID = "l1"
			lists[l.ID] = l
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(l)
		case r.URL.Path == base+"/l1" && r.Method == "DELETE":
			delete(lists, "l1")
			w.WriteHeader(204)
		default:
			http.Error(w, "unknown endpoint", 404)
		}
	}))
	defer srv.Close()
	c, err := New(srv.URL, cookie(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	in := SmartList{Name: "Films", ShownAs: "library", Sort: "catalog",
		Catalogs: []SmartCatalog{{AddonID: "a", Type: "movie", ID: "c"}},
		Rules:    SmartRule{Field: "group", Match: "all"}}
	out, err := c.CreateSmartList(ctx, in)
	if err != nil || out.ID != "l1" {
		t.Fatalf("create: %v %+v", err, out)
	}
	if l, ok, err := c.FindSmartListByName(ctx, "Films"); err != nil || !ok || l.ID != "l1" {
		t.Fatalf("find by name: %v %v %+v", err, ok, l)
	}
	if _, ok, _ := c.FindSmartListByName(ctx, "Séries"); ok {
		t.Fatal("an absent name must not be found")
	}
	if err := c.DeleteSmartList(ctx, "l1"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteSmartList(ctx, "l1"); err != nil {
		t.Fatalf("a missing list is already gone: %v", err)
	}
}

func TestCanonicalRuleIsStableAndStrict(t *testing.T) {
	a, _, err := CanonicalRule(`{"match":"any","field":"group","rules":[{"value":"Japan","field":"country"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := CanonicalRule(`{"field":"group","match":"any","rules":[{"field":"country","value":"Japan"}]}`)
	if a != b {
		t.Fatalf("two spellings must compare equal: %s vs %s", a, b)
	}
	for _, bad := range []string{`{"field":"genre","value":"x"}`, `{"field":"group","nope":1}`, `not json`} {
		if _, _, err := CanonicalRule(bad); err == nil {
			t.Fatalf("%s must be refused", bad)
		}
	}
}
