package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	schema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const syntheticPassword = "synthetic-new-pass"

// userUpdateFake answers the calls of a user update and records the PATCH
// bodies, in order.
func userUpdateFake(t *testing.T, refusePassword bool) (*polyfin.Client, *[]map[string]any) {
	t.Helper()
	var patches []map[string]any
	downloads := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		user := func() string { return fmt.Sprintf(`{"id":"u1","name":"svc","downloads":%t}`, downloads) }
		switch r.Method + " " + r.URL.Path {
		case "GET /admin/api/session":
			fmt.Fprint(w, `{"user":{"isAdministrator":true}}`)
		case "GET /admin/api/users":
			fmt.Fprint(w, "["+user()+"]")
		case "PATCH /admin/api/users/u1":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			patches = append(patches, body)
			if _, ok := body["password"]; ok && refusePassword {
				http.Error(w, syntheticPassword, http.StatusBadRequest)
				return
			}
			if v, ok := body["downloads"].(bool); ok {
				downloads = v
			}
			fmt.Fprint(w, user())
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	client, err := polyfin.New(srv.URL, fakeCookieFile(t))
	if err != nil {
		t.Fatal(err)
	}
	return client, &patches
}

// updateUser runs Update from one model to another, the way the framework
// does: the password is in the configuration only.
func updateUser(t *testing.T, client *polyfin.Client, from, to userModel) resource.UpdateResponse {
	t.Helper()
	r := &UserResource{client: client}
	prior := singletonState(t, r, &from)
	plan := singletonState(t, r, &to)
	withPassword := to
	withPassword.PasswordWO = types.StringValue(syntheticPassword)
	config := singletonState(t, r, &withPassword)
	resp := resource.UpdateResponse{State: prior}
	r.Update(context.Background(), resource.UpdateRequest{
		State:  prior,
		Plan:   tfsdk.Plan{Schema: plan.Schema, Raw: plan.Raw},
		Config: tfsdk.Config{Schema: config.Schema, Raw: config.Raw},
	}, &resp)
	return resp
}

func managedUser(version types.Int64, downloads bool) userModel {
	return userModel{
		ID: types.StringValue("u1"), Name: types.StringValue("svc"), PasswordWO: types.StringNull(), PasswordWOVersion: version,
		IsAdministrator: types.BoolValue(false), IsHidden: types.BoolValue(true), EnableContentDownloading: types.BoolValue(downloads),
	}
}

func TestUserSchemaKeepsThePasswordOutOfTheStateAndUpdatesInPlace(t *testing.T) {
	ctx := context.Background()
	var resp resource.SchemaResponse
	NewUserResource().Schema(ctx, resource.SchemaRequest{}, &resp)
	if d := resp.Schema.ValidateImplementation(ctx); d.HasError() {
		t.Fatal(d)
	}
	if pw := resp.Schema.Attributes["password_wo"]; !pw.IsWriteOnly() || !pw.IsSensitive() {
		t.Fatal("the password must be write-only and sensitive")
	}
	version, ok := resp.Schema.Attributes["password_wo_version"].(schema.Int64Attribute)
	if !ok || !version.IsOptional() || version.IsComputed() || version.IsWriteOnly() {
		t.Fatal("the version must be a plain optional number, compared with the state")
	}
	// A RequiresReplace here would recreate the account at each rotation.
	if n := len(version.PlanModifiers); n != 0 {
		t.Fatalf("the version has %d plan modifiers, want none: a rotation is an in-place update", n)
	}
}

func TestUserConfigRefusesAnEmptyPasswordAtPlanTime(t *testing.T) {
	r := &UserResource{}
	for name, tc := range map[string]struct {
		password types.String
		refused  bool
	}{
		"empty":   {types.StringValue(""), true},
		"set":     {types.StringValue(syntheticPassword), false},
		"unknown": {types.StringUnknown(), false},
	} {
		t.Run(name, func(t *testing.T) {
			m := managedUser(types.Int64Value(1), false)
			m.PasswordWO = tc.password
			config := singletonState(t, r, &m)
			var resp resource.ValidateConfigResponse
			r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{
				Config: tfsdk.Config{Schema: config.Schema, Raw: config.Raw},
			}, &resp)
			if resp.Diagnostics.HasError() != tc.refused {
				t.Fatalf("refused %v, want %v: %v", !tc.refused, tc.refused, resp.Diagnostics)
			}
		})
	}
}

func TestUserUpdateSendsThePasswordOnlyWhenItsVersionChanges(t *testing.T) {
	none, one, two := types.Int64Null(), types.Int64Value(1), types.Int64Value(2)
	password := map[string]any{"password": syntheticPassword}
	downloads := map[string]any{"downloads": true}
	for name, tc := range map[string]struct {
		from, to userModel
		want     []map[string]any
	}{
		"version increased":            {managedUser(one, false), managedUser(two, false), []map[string]any{password}},
		"version added":                {managedUser(none, false), managedUser(one, false), []map[string]any{password}},
		"version removed":              {managedUser(one, false), managedUser(none, false), nil},
		"downloads only":               {managedUser(one, false), managedUser(one, true), []map[string]any{downloads}},
		"downloads, without a version": {managedUser(none, false), managedUser(none, true), []map[string]any{downloads}},
		"downloads then password":      {managedUser(one, false), managedUser(two, true), []map[string]any{downloads, password}},
	} {
		t.Run(name, func(t *testing.T) {
			client, patches := userUpdateFake(t, false)
			resp := updateUser(t, client, tc.from, tc.to)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if !reflect.DeepEqual(*patches, tc.want) {
				t.Fatalf("PATCH bodies %v, want %v", *patches, tc.want)
			}
			var got userModel
			if d := resp.State.Get(context.Background(), &got); d.HasError() {
				t.Fatal(d)
			}
			if !reflect.DeepEqual(got, tc.to) {
				t.Fatalf("state %+v, want %+v", got, tc.to)
			}
		})
	}
}

// A refused password keeps the former version, so the next apply retries.
func TestUserUpdateKeepsTheFormerVersionWhenThePasswordIsRefused(t *testing.T) {
	client, _ := userUpdateFake(t, true)
	resp := updateUser(t, client, managedUser(types.Int64Value(1), false), managedUser(types.Int64Value(2), false))
	requireErrorDiagnostic(t, resp.Diagnostics, "Polyfin user password refused")
	if strings.Contains(fmt.Sprint(resp.Diagnostics), syntheticPassword) {
		t.Fatal("the diagnostic holds the password")
	}
	var got userModel
	if d := resp.State.Get(context.Background(), &got); d.HasError() {
		t.Fatal(d)
	}
	if got.PasswordWOVersion.ValueInt64() != 1 {
		t.Fatalf("version %v in the state after a refusal, want 1", got.PasswordWOVersion)
	}
}
