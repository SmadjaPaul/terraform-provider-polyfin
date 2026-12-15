package journey

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// synthetic answers the journey endpoints with one synthetic account: no network.
func synthetic(t *testing.T, profile *map[string]any) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Users/AuthenticateByName":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["Pw"] != "synthetic-pass" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"AccessToken":"synthetic-token","User":{"Policy":{"IsAdministrator":false}}}`)
		case "/Users/Me":
			fmt.Fprint(w, `{"Policy":{"IsAdministrator":false}}`)
		case "/Sessions/Capabilities/Full":
			var body struct {
				DeviceProfile map[string]any `json:"DeviceProfile"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			*profile = body.DeviceProfile
			w.WriteHeader(http.StatusNoContent)
		case "/Items/item-1/PlaybackInfo":
			fmt.Fprint(w, `{"MediaSources":[{"Id":"source-1"}],"PlaySessionId":"session-1"}`)
		case "/Sessions":
			fmt.Fprint(w, `[{"DeviceName":"Journey TV"}]`)
		case "/Sessions/Playing":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unknown endpoint", http.StatusNotFound)
		}
	}))
}

// status returns the status of the step of that name.
func status(t *testing.T, steps []Step, name string) string {
	t.Helper()
	for _, s := range steps {
		if s.Name == name {
			return s.Status
		}
	}
	t.Fatalf("the report has no step %q", name)
	return ""
}

// The journey walks every step of the onboarding of a non-admin account: it
// signs in, records the playback profile of the television and plays an item.
func TestJourneyWalksEveryStep(t *testing.T) {
	var profile map[string]any
	srv := synthetic(t, &profile)
	defer srv.Close()

	steps := Run(context.Background(), Options{
		Endpoint: srv.URL, Name: "journey-synthetic", Password: "synthetic-pass", ItemID: "item-1",
	})
	for _, name := range []string{"sign-in", "playback profile", "television playback"} {
		if got := status(t, steps, name); got != Pass {
			t.Errorf("step %q: got %s, want PASS", name, got)
		}
	}
	if got := status(t, steps, "OIDC sign-in"); got != Skip {
		t.Errorf("the OIDC step without a token: got %s, want SKIP", got)
	}
	if profile["Name"] != tvName {
		t.Errorf("the television sent no playback profile: %v", profile)
	}
	if strings.Contains(fmt.Sprint(steps), "synthetic-pass") {
		t.Error("the report holds the password")
	}

	// A refused sign-in fails its step and skips the steps that need a session.
	refused := Run(context.Background(), Options{
		Endpoint: srv.URL, Name: "journey-synthetic", Password: "wrong-pass", ItemID: "item-1",
	})
	if got := status(t, refused, "sign-in"); got != Fail {
		t.Errorf("the sign-in step: got %s, want FAIL", got)
	}
	if got := status(t, refused, "playback profile"); got != Skip {
		t.Errorf("the playback profile step: got %s, want SKIP", got)
	}
}

// TestNonAdminJourney walks the onboarding path of a synthetic non-admin
// account on a running Polyfin server, the one behind the tunnel. It is
// skipped when the environment names no server, so it never runs by itself.
// The credentials come from protected files and the report holds none.
func TestNonAdminJourney(t *testing.T) {
	endpoint := os.Getenv("POLYFIN_JOURNEY_ENDPOINT")
	if endpoint == "" {
		t.Skip("POLYFIN_JOURNEY_ENDPOINT is not set: no Polyfin server to walk")
	}
	steps := Run(context.Background(), Options{
		Endpoint:  endpoint,
		Name:      os.Getenv("POLYFIN_JOURNEY_NAME"),
		Password:  secret(t, "POLYFIN_JOURNEY_PASSWORD_FILE"),
		ItemID:    os.Getenv("POLYFIN_JOURNEY_ITEM_ID"),
		OIDCToken: secret(t, "POLYFIN_JOURNEY_OIDC_TOKEN_FILE"),
	})
	for _, s := range steps {
		t.Logf("%s: %s - %s", s.Name, s.Status, s.Detail)
		if s.Status == Fail {
			t.Fatalf("the step %q failed", s.Name)
		}
	}
}

// secret reads a protected file named by the environment: an unset variable skips the step.
func secret(t *testing.T, variable string) string {
	t.Helper()
	path := os.Getenv(variable)
	if path == "" {
		return ""
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s cannot be read", variable)
	}
	return strings.TrimRight(string(content), "\r\n")
}
