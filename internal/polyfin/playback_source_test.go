package polyfin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A Polyfin 0.87+ server names the setting sendToSource and holds a choice
// among owners, everyone and none. The former switch sendAppsToSource is
// gone, so the resource sends only the new key and reads only the new key.
func TestSendToSourceIsPartialAndVerified(t *testing.T) {
	settings := map[string]any{
		"sendToSource":            "owners",
		"defaultAudioLanguage":    "fre",
		"publicAddress":           "https://tv.smadja.dev",
		"providerClientSecretSet": true,
		"versionOrder":            []string{"resolution-high", "source"},
		"serverName":              "Polyfin Media", "language": "fr", "quickConnectEnabled": true, "legacyAuthorization": false,
	}
	puts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/admin/api/session" && r.Method == "GET":
			fmt.Fprint(w, `{"user":{"isAdministrator":true}}`)
		case r.URL.Path == "/admin/api/settings" && r.Method == "GET":
			_ = json.NewEncoder(w).Encode(settings)
		case r.URL.Path == "/admin/api/settings" && r.Method == "PUT":
			puts++
			var data map[string]any
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
				t.Error(err)
			}
			if len(data) != 5 {
				t.Errorf("unwanted settings update: %v", data)
			}
			if _, ok := data["sendAppsToSource"]; ok {
				t.Error("the removed sendAppsToSource key was sent")
			}
			if v, ok := data["sendToSource"]; ok {
				settings["sendToSource"] = v.(string)
			}
			_ = json.NewEncoder(w).Encode(settings)
		default:
			http.Error(w, "not found", 404)
		}
	}))
	defer srv.Close()
	c, err := New(srv.URL, cookie(t))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.GetSendToSource(context.Background()); err != nil || got != "owners" {
		t.Fatalf("initial read %v %v", got, err)
	}
	if err := c.SetSendToSource(context.Background(), "everyone"); err != nil {
		t.Fatal(err)
	}
	if puts != 1 {
		t.Fatalf("expected 1 partial PUT, got %d", puts)
	}
	if settings["publicAddress"] != "https://tv.smadja.dev" || settings["providerClientSecretSet"] != true || settings["defaultAudioLanguage"] != "fre" {
		t.Fatal("unrelated settings changed")
	}
	if got, err := c.GetSendToSource(context.Background()); err != nil || got != "everyone" {
		t.Fatalf("readback %v %v", got, err)
	}
}

// The former switch sendAppsToSource is not the setting any more: a server
// that only holds it is refused, and a server that holds both answers with
// the choice.
func TestSendToSourceIgnoresTheRemovedSwitch(t *testing.T) {
	for _, tc := range []struct {
		name    string
		answer  string
		want    string
		wantErr bool
	}{
		{name: "the removed switch alone", answer: `{"sendAppsToSource":true}`, wantErr: true},
		{name: "the removed switch and the choice", answer: `{"sendAppsToSource":true,"sendToSource":"none"}`, want: "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/admin/api/session" {
					fmt.Fprint(w, `{"user":{"isAdministrator":true}}`)
					return
				}
				fmt.Fprint(w, tc.answer)
			}))
			defer srv.Close()
			c, err := New(srv.URL, cookie(t))
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.GetSendToSource(context.Background())
			if tc.wantErr {
				if err == nil {
					t.Fatalf("the removed switch was read as the setting: %q", got)
				}
				if !strings.Contains(err.Error(), "sendToSource") {
					t.Fatalf("the error does not name the setting: %v", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("read %q %v, want %q", got, err, tc.want)
			}
		})
	}
}

// A choice the server does not know is refused before the write: upstream
// answers 400 invalid_send_to_source, so the provider sends nothing.
func TestSendToSourceRefusesAnUnknownChoice(t *testing.T) {
	puts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/admin/api/session" && r.Method == "GET":
			fmt.Fprint(w, `{"user":{"isAdministrator":true}}`)
		case r.URL.Path == "/admin/api/settings" && r.Method == "GET":
			fmt.Fprint(w, `{"sendToSource":"owners"}`)
		case r.URL.Path == "/admin/api/settings" && r.Method == "PUT":
			puts++
			http.Error(w, `{"error":"invalid_send_to_source"}`, 400)
		default:
			http.Error(w, "not found", 404)
		}
	}))
	defer srv.Close()
	c, err := New(srv.URL, cookie(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetSendToSource(context.Background(), "admins"); err == nil {
		t.Fatal("an unknown choice was accepted")
	}
	if puts != 0 {
		t.Fatalf("an unknown choice was sent to Polyfin %d times", puts)
	}
}

// The setting is absent before Polyfin 0.87: the resource then fails
// instead of guessing, and the error names the version it needs.
func TestSendToSourceRequiresANewServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/admin/api/session" {
			fmt.Fprint(w, `{"user":{"isAdministrator":true}}`)
			return
		}
		fmt.Fprint(w, `{"defaultAudioLanguage":""}`)
	}))
	defer srv.Close()
	c, err := New(srv.URL, cookie(t))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetSendToSource(context.Background())
	if err == nil {
		t.Fatal("missing property accepted")
	}
	if !strings.Contains(err.Error(), "0.87") {
		t.Fatalf("the error does not name the required version: %v", err)
	}
}

// The former boolean switch is converted the way upstream's own migration
// converts it (internal/database/migrations/0276_send_to_source.sql): on
// becomes everyone, off becomes owners.
func TestSendToSourceFromLegacySwitch(t *testing.T) {
	if got := SendToSourceFromLegacySwitch(true); got != "everyone" {
		t.Fatalf("the switch on became %q, want %q", got, "everyone")
	}
	if got := SendToSourceFromLegacySwitch(false); got != "owners" {
		t.Fatalf("the switch off became %q, want %q", got, "owners")
	}
}

// The Android TV and Moonfin switch is written alone and read back. A server
// older than 0.158 has no such setting: nothing is written.
func TestRedirectAndroidRanges(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings map[string]any
		wantPuts int
		wantErr  bool
	}{
		{name: "0.158 and later", settings: map[string]any{"redirectAndroidRanges": false, "serverName": "Polyfin", "language": "fr"}, wantPuts: 1},
		{name: "before 0.158", settings: map[string]any{"serverName": "Polyfin", "language": "fr"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			puts := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.URL.Path == "/admin/api/session":
					fmt.Fprint(w, `{"user":{"isAdministrator":true}}`)
				case r.Method == "PUT":
					puts++
					var data map[string]any
					if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
						t.Error(err)
					}
					tc.settings["redirectAndroidRanges"] = data["redirectAndroidRanges"]
				default:
					_ = json.NewEncoder(w).Encode(tc.settings)
				}
			}))
			defer srv.Close()
			c, err := New(srv.URL, cookie(t))
			if err != nil {
				t.Fatal(err)
			}
			err = c.SetRedirectAndroidRanges(context.Background(), true)
			if (err != nil) != tc.wantErr || puts != tc.wantPuts {
				t.Fatalf("err %v, puts %d", err, puts)
			}
		})
	}
}
