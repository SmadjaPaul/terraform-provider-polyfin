package acceptance

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

const (
	formerPassword = "synthetic-former-password"
	nextPassword   = "synthetic-next-password"
	accountName    = "svc-acceptance"
)

const configuration = `
terraform {
  required_providers {
    polyfin = { source = "registry.terraform.io/smadjapaul/polyfin" }
  }
}
variable "endpoint" { type = string }
variable "password_version" { type = number }
variable "password" {
  type      = string
  ephemeral = true
  sensitive = true
}
provider "polyfin" { endpoint = var.endpoint }
resource "polyfin_user" "account" {
  name                = "` + accountName + `"
  password_wo         = var.password
  password_wo_version = var.password_version
  is_administrator    = false
  is_hidden           = true
}
output "id" { value = polyfin_user.account.id }
`

// TestUserPasswordRotation changes the password of an account through
// OpenTofu. It runs with TF_ACC=1 against a stateful fake server, or against
// the disposable Polyfin named by POLYFIN_ACC_ENDPOINT, on loopback only.
// POLYFIN_ACC_TOFU names the OpenTofu binary (default: tofu).
func TestUserPasswordRotation(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC is not set")
	}
	endpoint := os.Getenv("POLYFIN_ACC_ENDPOINT")
	if endpoint == "" {
		endpoint = fakeServer(t)
	} else if u, err := url.Parse(endpoint); err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("POLYFIN_ACC_ENDPOINT must be a disposable server on 127.0.0.1")
	}
	w := newWorkspace(t, endpoint)

	w.tofu(0, formerPassword, 1, "apply", "-auto-approve")
	id := w.tofu(0, "", 0, "output", "-raw", "id")
	formerToken, status := signIn(t, endpoint, formerPassword)
	if status != http.StatusOK || me(t, endpoint, formerToken) != http.StatusOK {
		t.Fatalf("the created account does not sign in: HTTP %d", status)
	}

	// A new value without a new version is not a change.
	w.tofu(0, nextPassword, 1, "plan", "-detailed-exitcode")

	// A new version plans an in-place update of the version alone.
	w.tofu(2, nextPassword, 2, "plan", "-detailed-exitcode", "-out=rotation.tfplan")
	shown := w.tofu(0, nextPassword, 2, "show", "-json", "rotation.tfplan")
	requireVersionOnlyUpdate(t, shown)
	requireNoPassword(t, "the plan", []byte(shown))
	w.requireCleanPlanFile("rotation.tfplan")

	w.tofu(0, nextPassword, 2, "apply", "rotation.tfplan")
	if got := w.tofu(0, "", 0, "output", "-raw", "id"); got != id {
		t.Fatalf("the account was recreated: %s, was %s", got, id)
	}
	if got := me(t, endpoint, formerToken); got != http.StatusUnauthorized {
		t.Fatalf("the former token answers HTTP %d, want 401", got)
	}
	if _, got := signIn(t, endpoint, formerPassword); got != http.StatusUnauthorized {
		t.Fatalf("the former password answers HTTP %d, want 401", got)
	}
	token, got := signIn(t, endpoint, nextPassword)
	if got != http.StatusOK || me(t, endpoint, token) != http.StatusOK {
		t.Fatalf("the new password answers HTTP %d, want 200", got)
	}

	w.tofu(0, nextPassword, 2, "plan", "-detailed-exitcode")
	for _, name := range []string{"terraform.tfstate", "terraform.tfstate.backup"} {
		content, err := os.ReadFile(filepath.Join(w.dir, name))
		if err != nil {
			t.Fatal(err)
		}
		requireNoPassword(t, name, content)
	}
}

// workspace is a temporary OpenTofu root using the provider built from here.
type workspace struct {
	t             *testing.T
	dir, endpoint string
	env           []string
}

func newWorkspace(t *testing.T, endpoint string) *workspace {
	t.Helper()
	dir, bin := t.TempDir(), t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "terraform-provider-polyfin"), "../..").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	write := func(dir, name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write(dir, "main.tf", configuration)
	cli := write(bin, "tofurc", fmt.Sprintf("provider_installation {\n  dev_overrides { \"registry.terraform.io/smadjapaul/polyfin\" = %q }\n  direct {}\n}\n", bin))
	env := append(os.Environ(), "TF_CLI_CONFIG_FILE="+cli, "TF_IN_AUTOMATION=1", "CHECKPOINT_DISABLE=1")
	if os.Getenv("POLYFIN_ACC_ENDPOINT") == "" {
		env = append(env, "POLYFIN_ADMIN_COOKIE_FILE="+write(bin, "cookie", "polyfin_session=synthetic"))
	}
	w := &workspace{t: t, dir: dir, endpoint: endpoint, env: env}
	// Registered before the first apply: a failed test leaves no account.
	t.Cleanup(func() { w.tofu(0, nextPassword, 2, "destroy", "-auto-approve") })
	return w
}

// tofu runs OpenTofu, requires its exit status and gives its standard output.
// The password goes through the environment, never on the command line.
func (w *workspace) tofu(want int, password string, version int, args ...string) string {
	w.t.Helper()
	bin := os.Getenv("POLYFIN_ACC_TOFU")
	if bin == "" {
		bin = "tofu"
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = w.dir
	cmd.Env = append(append([]string(nil), w.env...), "TF_VAR_endpoint="+w.endpoint, "TF_VAR_password="+password, fmt.Sprintf("TF_VAR_password_version=%d", version))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		w.t.Fatal(err)
	}
	requireNoPassword(w.t, "the output of tofu "+args[0], append(stdout.Bytes(), stderr.Bytes()...))
	if got := cmd.ProcessState.ExitCode(); got != want {
		w.t.Fatalf("tofu %s: exit %d, want %d\n%s%s", args[0], got, want, stdout.String(), stderr.String())
	}
	return stdout.String()
}

// requireCleanPlanFile looks for the passwords in every file of a saved plan.
func (w *workspace) requireCleanPlanFile(name string) {
	w.t.Helper()
	z, err := zip.OpenReader(filepath.Join(w.dir, name))
	if err != nil {
		w.t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			w.t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			w.t.Fatal(err)
		}
		requireNoPassword(w.t, "the saved plan", content)
	}
}

func requireNoPassword(t *testing.T, where string, content []byte) {
	t.Helper()
	for _, password := range []string{formerPassword, nextPassword} {
		if bytes.Contains(content, []byte(password)) {
			t.Fatalf("%s holds a password", where)
		}
	}
}

func requireVersionOnlyUpdate(t *testing.T, plan string) {
	t.Helper()
	var p struct {
		Changes []struct {
			Change struct {
				Actions       []string
				Before, After map[string]any
			}
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal([]byte(plan), &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Changes) != 1 || !reflect.DeepEqual(p.Changes[0].Change.Actions, []string{"update"}) {
		t.Fatalf("the plan is not a single in-place update: %+v", p.Changes)
	}
	before, after := p.Changes[0].Change.Before, p.Changes[0].Change.After
	if before["password_wo_version"] != 1.0 || after["password_wo_version"] != 2.0 {
		t.Fatalf("version %v to %v, want 1 to 2", before["password_wo_version"], after["password_wo_version"])
	}
	delete(before, "password_wo_version")
	delete(after, "password_wo_version")
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("the plan changes more than the version: %v to %v", before, after)
	}
}

const client = `MediaBrowser Client="acceptance", Device="acceptance", DeviceId="acceptance", Version="1"`

// signIn signs the account in as a Jellyfin app does.
func signIn(t *testing.T, endpoint, password string) (string, int) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"Username": accountName, "Pw": password})
	req, err := http.NewRequest("POST", endpoint+"/Users/AuthenticateByName", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", client)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var answer struct{ AccessToken string }
	_ = json.NewDecoder(res.Body).Decode(&answer)
	return answer.AccessToken, res.StatusCode
}

// me gives the status the server answers to a token.
func me(t *testing.T, endpoint, token string) int {
	t.Helper()
	req, err := http.NewRequest("GET", endpoint+"/Users/Me", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", client+`, Token="`+token+`"`)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// fakeServer keeps one account in memory and, as Polyfin does, drops its
// tokens when its password changes.
func fakeServer(t *testing.T) string {
	t.Helper()
	var (
		mu       sync.Mutex
		user     map[string]any
		password string
		tokens   = map[string]bool{}
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/admin/") && r.Header.Get("Cookie") != "polyfin_session=synthetic" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		answer := func(status int, v any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(v)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /admin/api/session":
			answer(200, map[string]any{"user": map[string]any{"isAdministrator": true}})
		case "GET /admin/api/users":
			users := []any{}
			if user != nil {
				users = append(users, user)
			}
			answer(200, users)
		case "POST /admin/api/users":
			password, _ = body["password"].(string)
			user = map[string]any{"id": "u1", "name": body["name"], "isAdministrator": body["isAdministrator"], "isHidden": body["isHidden"], "downloads": false}
			answer(201, user)
		case "PATCH /admin/api/users/u1":
			if next, ok := body["password"].(string); ok {
				password = next
				clear(tokens)
			}
			answer(200, user)
		case "DELETE /admin/api/users/u1":
			user = nil
			w.WriteHeader(http.StatusNoContent)
		case "POST /Users/AuthenticateByName":
			if user == nil || body["Username"] != user["name"] || body["Pw"] != password {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			token := fmt.Sprintf("synthetic-token-%d", len(password))
			tokens[token] = true
			answer(200, map[string]any{"AccessToken": token})
		case "GET /Users/Me":
			for token := range tokens {
				if strings.Contains(r.Header.Get("Authorization"), `Token="`+token+`"`) {
					answer(200, map[string]any{})
					return
				}
			}
			w.WriteHeader(http.StatusUnauthorized)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}
