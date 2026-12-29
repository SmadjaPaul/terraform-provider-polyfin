package provider

import (
	"context"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	schema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = (*PlaybackSourcePolicyResource)(nil)
var _ resource.ResourceWithConfigure = (*PlaybackSourcePolicyResource)(nil)
var _ resource.ResourceWithImportState = (*PlaybackSourcePolicyResource)(nil)
var _ resource.ResourceWithUpgradeState = (*PlaybackSourcePolicyResource)(nil)

type PlaybackSourcePolicyResource struct{ client *polyfin.Client }

type playbackSourcePolicyModel struct {
	ID           types.String `tfsdk:"id"`
	SendToSource types.String `tfsdk:"send_to_source"`

	RedirectAndroidRanges types.Bool `tfsdk:"redirect_android_ranges"`
}

// playbackSourcePolicyPriorModel is the state of schema version 0: the
// former boolean switch send_apps_to_source.
type playbackSourcePolicyPriorModel struct {
	ID               types.String `tfsdk:"id"`
	SendAppsToSource types.Bool   `tfsdk:"send_apps_to_source"`
}

func NewPlaybackSourcePolicyResource() resource.Resource { return &PlaybackSourcePolicyResource{} }

func (r *PlaybackSourcePolicyResource) Metadata(_ context.Context, q resource.MetadataRequest, a *resource.MetadataResponse) {
	a.TypeName = q.ProviderTypeName + "_playback_source_policy"
}

// playbackSourcePolicyPriorSchema is the schema version 0 of the resource.
// Terraform keeps the state the previous provider release wrote, so the
// upgrader must know the old shape to read it.
var playbackSourcePolicyPriorSchema = schema.Schema{
	Attributes: map[string]schema.Attribute{
		"id": schema.StringAttribute{Computed: true},
		"send_apps_to_source": schema.BoolAttribute{
			Required:    true,
			Description: "Former switch, replaced by the choice send_to_source in schema version 1.",
		},
	},
}

// playbackSourcePolicySchema is the schema version 1 of the resource: the
// choice among owners, everyone and none.
func playbackSourcePolicySchema() schema.Schema {
	return schema.Schema{
		Version:     1,
		Description: "Only Polyfin's server-wide \"Send apps to the source\" playback setting (requires Polyfin 0.87+). Does not change addons, users or other settings.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, Description: "Singleton ID: server"},
			"send_to_source": schema.StringAttribute{
				Required:    true,
				Description: "Who is sent to the source of the version they play: owners (the default) sends an app there only when its user owns the source; everyone sends every app, so the source's address, which may hold addon keys, is told to every user; none relays every play through the server. One of owners, everyone or none.",
			},
			"redirect_android_ranges": schema.BoolAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Whether send_to_source also applies to the HTTPS video ranges of Android TV and Moonfin (Polyfin 0.158+). Off, those are relayed through the server. Left unset, the server's value is kept.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *PlaybackSourcePolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, a *resource.SchemaResponse) {
	a.Schema = playbackSourcePolicySchema()
}

func (r *PlaybackSourcePolicyResource) Configure(_ context.Context, q resource.ConfigureRequest, a *resource.ConfigureResponse) {
	if q.ProviderData == nil {
		return
	}
	c, ok := q.ProviderData.(*polyfin.Client)
	if !ok {
		a.Diagnostics.AddError("Invalid provider", "Polyfin client missing")
		return
	}
	r.client = c
}

func (r *PlaybackSourcePolicyResource) Create(ctx context.Context, q resource.CreateRequest, a *resource.CreateResponse) {
	var m playbackSourcePolicyModel
	a.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	if err := r.client.SetSendToSource(ctx, m.SendToSource.ValueString()); err != nil {
		a.Diagnostics.AddError("Playback source policy refused", err.Error())
		return
	}
	if err := r.applyRedirectAndroidRanges(ctx, &m); err != nil {
		a.Diagnostics.AddError("Playback source policy refused", err.Error())
		return
	}
	m.ID = types.StringValue("server")
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *PlaybackSourcePolicyResource) Read(ctx context.Context, q resource.ReadRequest, a *resource.ReadResponse) {
	var m playbackSourcePolicyModel
	a.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	v, err := r.client.GetSendToSource(ctx)
	if err != nil {
		a.Diagnostics.AddError("Playback source policy read failed", err.Error())
		return
	}
	m.ID = types.StringValue("server")
	m.SendToSource = types.StringValue(v)
	redirect, err := r.client.GetRedirectAndroidRanges(ctx)
	if err != nil {
		a.Diagnostics.AddError("Playback source policy read failed", err.Error())
		return
	}
	m.RedirectAndroidRanges = types.BoolPointerValue(redirect)
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *PlaybackSourcePolicyResource) Update(ctx context.Context, q resource.UpdateRequest, a *resource.UpdateResponse) {
	var m playbackSourcePolicyModel
	a.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	if err := r.client.SetSendToSource(ctx, m.SendToSource.ValueString()); err != nil {
		a.Diagnostics.AddError("Playback source policy update refused", err.Error())
		return
	}
	if err := r.applyRedirectAndroidRanges(ctx, &m); err != nil {
		a.Diagnostics.AddError("Playback source policy update refused", err.Error())
		return
	}
	m.ID = types.StringValue("server")
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

// applyRedirectAndroidRanges writes the switch when the configuration sets it,
// then records what the server holds (null before Polyfin 0.158).
func (r *PlaybackSourcePolicyResource) applyRedirectAndroidRanges(ctx context.Context, m *playbackSourcePolicyModel) error {
	if !m.RedirectAndroidRanges.IsNull() && !m.RedirectAndroidRanges.IsUnknown() {
		if err := r.client.SetRedirectAndroidRanges(ctx, m.RedirectAndroidRanges.ValueBool()); err != nil {
			return err
		}
	}
	v, err := r.client.GetRedirectAndroidRanges(ctx)
	if err != nil {
		return err
	}
	m.RedirectAndroidRanges = types.BoolPointerValue(v)
	return nil
}

func (r *PlaybackSourcePolicyResource) Delete(_ context.Context, _ resource.DeleteRequest, a *resource.DeleteResponse) {
	a.Diagnostics.AddError("Deletion blocked", "The playback source policy remains in Polyfin. Use a reviewed value change; do not reset by destroy.")
}

func (r *PlaybackSourcePolicyResource) ImportState(ctx context.Context, q resource.ImportStateRequest, a *resource.ImportStateResponse) {
	if q.ID != "server" {
		a.Diagnostics.AddError("Invalid import ID", "Use the singleton ID: server")
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), q, a)
}

// UpgradeState migrates the state the previous provider release wrote, which
// held the former boolean switch, to the choice of schema version 1.
// Terraform calls the upgrader when the stored state version is older than
// the current one, so the resource keeps working without a manual state
// edit.
func (r *PlaybackSourcePolicyResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema:   &playbackSourcePolicyPriorSchema,
			StateUpgrader: upgradePlaybackSourcePolicyState,
		},
	}
}

// upgradePlaybackSourcePolicyState converts the former switch the way
// upstream's own migration of the setting does: on becomes everyone, off
// becomes owners. The identity is preserved and the server is never called:
// the migration only rewrites the state. A state that does not hold the
// switch, or that does not hold the singleton identity, is refused instead
// of being guessed.
func upgradePlaybackSourcePolicyState(ctx context.Context, q resource.UpgradeStateRequest, a *resource.UpgradeStateResponse) {
	if q.State == nil {
		a.Diagnostics.AddError(
			"Unable to Upgrade Resource State",
			"The saved state of polyfin_playback_source_policy could not be read: the provider supplied no schema for the prior state version.",
		)
		return
	}
	var prior playbackSourcePolicyPriorModel
	a.Diagnostics.Append(q.State.Get(ctx, &prior)...)
	if a.Diagnostics.HasError() {
		return
	}
	if prior.SendAppsToSource.IsNull() || prior.SendAppsToSource.IsUnknown() {
		a.Diagnostics.AddError(
			"Unable to Upgrade Resource State",
			"The saved state of polyfin_playback_source_policy does not hold the former boolean attribute send_apps_to_source, so the choice send_to_source cannot be derived from it. Import the resource with the identifier server instead of guessing the value.",
		)
		return
	}
	if prior.ID.IsNull() || prior.ID.IsUnknown() || prior.ID.ValueString() != "server" {
		a.Diagnostics.AddError(
			"Unable to Upgrade Resource State",
			"The saved state of polyfin_playback_source_policy does not hold the singleton identifier server, so it cannot be migrated. Import the resource with the identifier server instead.",
		)
		return
	}
	a.State = tfsdk.State{Schema: playbackSourcePolicySchema()}
	a.Diagnostics.Append(a.State.Set(ctx, &playbackSourcePolicyModel{
		ID:                    prior.ID,
		SendToSource:          types.StringValue(polyfin.SendToSourceFromLegacySwitch(prior.SendAppsToSource.ValueBool())),
		RedirectAndroidRanges: types.BoolNull(),
	})...)
}
