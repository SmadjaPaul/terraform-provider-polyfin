package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// recordingPolyfin is a simulated Polyfin server that records the requests
// it receives. No real Polyfin is involved: a test can prove that a code
// path (the state migration, for instance) did or did not reach the server.
type recordingPolyfin struct {
	*httptest.Server
	mu       sync.Mutex
	requests []string
}

// newRecordingPolyfin serves the settings document of a server that holds
// the given sendToSource choice.
func newRecordingPolyfin(t *testing.T, choice string) *recordingPolyfin {
	t.Helper()
	f := &recordingPolyfin{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/admin/api/session":
			fmt.Fprint(w, `{"user":{"isAdministrator":true}}`)
		case r.URL.Path == "/admin/api/settings" && r.Method == "GET":
			fmt.Fprintf(w, `{"sendToSource":%q}`, choice)
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

// calls returns the requests the simulated server received so far.
func (f *recordingPolyfin) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...)
}

// configureWithClient gives the resource a client wired to the simulated
// server and checks that the provider data was accepted.
func configureWithClient(t *testing.T, r resource.Resource, endpoint string) {
	t.Helper()
	client, err := polyfin.New(endpoint, fakeCookieFile(t))
	if err != nil {
		t.Fatal(err)
	}
	configurable, ok := r.(resource.ResourceWithConfigure)
	if !ok {
		t.Fatal("the resource does not accept a provider client")
	}
	var resp resource.ConfigureResponse
	configurable.Configure(context.Background(), resource.ConfigureRequest{ProviderData: client}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
}

// priorPlaybackSourcePolicyState builds the state the previous provider
// release wrote: the boolean switch of schema version 0. It is synthetic,
// no real state is read here.
func priorPlaybackSourcePolicyState(t *testing.T, id types.String, enabled types.Bool) tfsdk.State {
	t.Helper()
	state := tfsdk.State{Schema: playbackSourcePolicyPriorSchema}
	if diags := state.Set(context.Background(), &playbackSourcePolicyPriorModel{ID: id, SendAppsToSource: enabled}); diags.HasError() {
		t.Fatal(diags)
	}
	return state
}

// upgradePlaybackSourcePolicy runs the upgrader the resource registers for
// the prior state version, the way the framework does.
func upgradePlaybackSourcePolicy(t *testing.T, r resource.Resource, prior tfsdk.State) resource.UpgradeStateResponse {
	t.Helper()
	upgrader, ok := r.(resource.ResourceWithUpgradeState)
	if !ok {
		t.Fatal("the resource does not upgrade its state")
	}
	upgraders := upgrader.UpgradeState(context.Background())
	previous, ok := upgraders[0]
	if !ok {
		t.Fatal("the resource registers no upgrader for the prior state version 0")
	}
	if previous.StateUpgrader == nil {
		t.Fatal("the upgrader of the prior state version 0 is empty")
	}
	if previous.PriorSchema == nil {
		t.Fatal("the upgrader of the prior state version 0 declares no prior schema")
	}
	resp := resource.UpgradeStateResponse{}
	previous.StateUpgrader(context.Background(), resource.UpgradeStateRequest{State: &prior}, &resp)
	return resp
}

// The state written by the previous provider release holds the former
// boolean switch. The upgrade converts it the way upstream's own migration
// does: on becomes everyone, off becomes owners. The identity is preserved
// and the server is never called: the migration only rewrites the state.
func TestPlaybackSourcePolicyUpgradeConvertsTheFormerSwitch(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enabled bool
		want    string
	}{
		{name: "the switch was on", enabled: true, want: "everyone"},
		{name: "the switch was off", enabled: false, want: "owners"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			fake := newRecordingPolyfin(t, tc.want)
			r := NewPlaybackSourcePolicyResource()
			configureWithClient(t, r, fake.URL)

			prior := priorPlaybackSourcePolicyState(t, types.StringValue("server"), types.BoolValue(tc.enabled))
			resp := upgradePlaybackSourcePolicy(t, r, prior)
			if resp.Diagnostics.HasError() {
				t.Fatalf("the upgrade failed: %v", resp.Diagnostics)
			}
			var got playbackSourcePolicyModel
			if diags := resp.State.Get(ctx, &got); diags.HasError() {
				t.Fatal(diags)
			}
			if got.SendToSource.ValueString() != tc.want {
				t.Fatalf("upgraded choice %q, want %q", got.SendToSource.ValueString(), tc.want)
			}
			if got.ID.ValueString() != "server" {
				t.Fatalf("upgraded identity %q, want %q", got.ID.ValueString(), "server")
			}
			if calls := fake.calls(); len(calls) != 0 {
				t.Fatalf("the upgrade called the Polyfin API: %v", calls)
			}
		})
	}
}

// A state that does not hold the former switch, or that does not hold the
// singleton identity, is refused: the migration never guesses a value and
// never writes a state of its own.
func TestPlaybackSourcePolicyUpgradeRefusesAnInvalidState(t *testing.T) {
	for _, tc := range []struct {
		name    string
		id      types.String
		enabled types.Bool
	}{
		{name: "the former switch is absent", id: types.StringValue("server"), enabled: types.BoolNull()},
		{name: "the former switch is unknown", id: types.StringValue("server"), enabled: types.BoolUnknown()},
		{name: "the identity is absent", id: types.StringNull(), enabled: types.BoolValue(true)},
		{name: "the identity is not the server", id: types.StringValue("polyfin"), enabled: types.BoolValue(true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewPlaybackSourcePolicyResource()
			prior := priorPlaybackSourcePolicyState(t, tc.id, tc.enabled)
			resp := upgradePlaybackSourcePolicy(t, r, prior)
			requireErrorDiagnostic(t, resp.Diagnostics, "Unable to Upgrade Resource State")
			if !resp.State.Raw.IsNull() {
				t.Fatal("the refused state was written anyway")
			}
		})
	}
}

// The resource declares the state migration: the current schema is version 1
// and the upgrader of version 0 knows the former boolean attribute.
func TestPlaybackSourcePolicyDeclaresTheStateMigration(t *testing.T) {
	ctx := context.Background()
	r := NewPlaybackSourcePolicyResource()

	var resp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if resp.Schema.Version != 1 {
		t.Fatalf("schema version %d, want 1", resp.Schema.Version)
	}
	if _, ok := resp.Schema.Attributes["send_apps_to_source"]; ok {
		t.Fatal("the current schema still holds the former switch")
	}
	if _, ok := resp.Schema.Attributes["send_to_source"]; !ok {
		t.Fatal("the current schema does not hold the choice")
	}

	upgrader, ok := r.(resource.ResourceWithUpgradeState)
	if !ok {
		t.Fatal("the resource does not upgrade its state")
	}
	previous, ok := upgrader.UpgradeState(ctx)[0]
	if !ok {
		t.Fatal("the resource registers no upgrader for the prior state version 0")
	}
	if previous.PriorSchema == nil {
		t.Fatal("the upgrader of the prior state version 0 declares no prior schema")
	}
	switchAttribute, ok := previous.PriorSchema.Attributes["send_apps_to_source"]
	if !ok {
		t.Fatal("the prior schema does not hold the former switch")
	}
	if switchAttribute.GetType() != types.BoolType {
		t.Fatalf("the former switch is not a boolean: %v", switchAttribute.GetType())
	}
	idAttribute, ok := previous.PriorSchema.Attributes["id"]
	if !ok {
		t.Fatal("the prior schema does not hold the identity")
	}
	if idAttribute.GetType() != types.StringType {
		t.Fatalf("the identity is not a string: %v", idAttribute.GetType())
	}
}

// The migrated state is an ordinary state of the resource: the simulated
// server holds the same choice, so a read keeps it and no drift appears.
func TestPlaybackSourcePolicyMigratedStateIsAcceptedByTheServer(t *testing.T) {
	ctx := context.Background()
	fake := newRecordingPolyfin(t, "everyone")
	r := NewPlaybackSourcePolicyResource()
	configureWithClient(t, r, fake.URL)

	prior := priorPlaybackSourcePolicyState(t, types.StringValue("server"), types.BoolValue(true))
	resp := upgradePlaybackSourcePolicy(t, r, prior)
	if resp.Diagnostics.HasError() {
		t.Fatalf("the upgrade failed: %v", resp.Diagnostics)
	}

	var read resource.ReadResponse
	read.State = resp.State
	r.Read(ctx, resource.ReadRequest{State: resp.State}, &read)
	if read.Diagnostics.HasError() {
		t.Fatalf("the migrated state was refused by the server: %v", read.Diagnostics)
	}
	var got playbackSourcePolicyModel
	if diags := read.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if got.SendToSource.ValueString() != "everyone" {
		t.Fatalf("read choice %q, want %q", got.SendToSource.ValueString(), "everyone")
	}
	if got.ID.ValueString() != "server" {
		t.Fatalf("read identity %q, want %q", got.ID.ValueString(), "server")
	}
	if calls := fake.calls(); len(calls) == 0 {
		t.Fatal("the resource never reached the simulated server")
	}
}

// The migration runs the way Terraform runs it: the provider advertises the
// schema version 1, and the framework decodes the state the previous
// release wrote before the upgrader converts it. The stored state here is
// synthetic: no real state is read.
func TestPlaybackSourcePolicyUpgradesAStoredStateThroughTheFramework(t *testing.T) {
	ctx := context.Background()
	server := providerserver.NewProtocol6(New("test")())()

	schemaResp, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	published, ok := schemaResp.ResourceSchemas["polyfin_playback_source_policy"]
	if !ok {
		t.Fatal("the provider publishes no schema for polyfin_playback_source_policy")
	}
	if published.Version != 1 {
		t.Fatalf("published schema version %d, want 1", published.Version)
	}

	resp, err := server.UpgradeResourceState(ctx, &tfprotov6.UpgradeResourceStateRequest{
		TypeName: "polyfin_playback_source_policy",
		Version:  0,
		RawState: &tfprotov6.RawState{JSON: []byte(`{"id":"server","send_apps_to_source":true}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("the stored state was refused: %s: %s", d.Summary, d.Detail)
		}
	}
	if resp.UpgradedState == nil {
		t.Fatal("the framework returned no upgraded state")
	}
	value, err := resp.UpgradedState.Unmarshal(playbackSourcePolicySchema().Type().TerraformType(ctx))
	if err != nil {
		t.Fatal(err)
	}
	state := tfsdk.State{Schema: playbackSourcePolicySchema(), Raw: value}
	var got playbackSourcePolicyModel
	if diags := state.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if got.SendToSource.ValueString() != "everyone" {
		t.Fatalf("upgraded choice %q, want %q", got.SendToSource.ValueString(), "everyone")
	}
	if got.ID.ValueString() != "server" {
		t.Fatalf("upgraded identity %q, want %q", got.ID.ValueString(), "server")
	}
}
