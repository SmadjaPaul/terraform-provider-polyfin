package provider

import (
	"context"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	schema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = (*UserResource)(nil)
var _ resource.ResourceWithConfigure = (*UserResource)(nil)
var _ resource.ResourceWithImportState = (*UserResource)(nil)
var _ resource.ResourceWithValidateConfig = (*UserResource)(nil)

// UserResource manages one local Polyfin account. The name and the
// administrator and hidden flags force a replacement; the download permission
// and the password are updated in place. The password is write-only: it is
// sent at creation and when password_wo_version changes, and never enters the
// state.
type UserResource struct{ client *polyfin.Client }

type userModel struct {
	ID                       types.String `tfsdk:"id"`
	Name                     types.String `tfsdk:"name"`
	PasswordWO               types.String `tfsdk:"password_wo"`
	PasswordWOVersion        types.Int64  `tfsdk:"password_wo_version"`
	IsAdministrator          types.Bool   `tfsdk:"is_administrator"`
	IsHidden                 types.Bool   `tfsdk:"is_hidden"`
	EnableContentDownloading types.Bool   `tfsdk:"enable_content_downloading"`
}

func NewUserResource() resource.Resource { return &UserResource{} }

func (r *UserResource) Metadata(_ context.Context, q resource.MetadataRequest, a *resource.MetadataResponse) {
	a.TypeName = q.ProviderTypeName + "_user"
}

func (r *UserResource) Schema(_ context.Context, _ resource.SchemaRequest, a *resource.SchemaResponse) {
	a.Schema = schema.Schema{
		Description: "A local Polyfin account (for example a service account). Does not manage groups, parental control or identity-provider links. Changing the name, administrator or hidden flag replaces the account; the password (through password_wo_version) and enable_content_downloading are updated in place.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "Polyfin user id.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"name": schema.StringAttribute{Required: true, Description: "Sign-in name.", PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"password_wo": schema.StringAttribute{
				Required: true, WriteOnly: true, Sensitive: true,
				Description: "Password, sent at creation and when password_wo_version is set or changes; never stored in the state (needs OpenTofu 1.11+ or Terraform 1.11+). A new value alone changes nothing.",
			},
			"password_wo_version": schema.Int64Attribute{
				Optional:    true,
				Description: "Non-sensitive rotation counter. Change it to send password_wo again: the password is replaced in place and Polyfin signs the account out of all its devices.",
			},
			"is_administrator": schema.BoolAttribute{Required: true, Description: "Administrator flag. Replaces the account when changed.", PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()}},
			"is_hidden":        schema.BoolAttribute{Required: true, Description: "Hide the account from sign-in screens. Replaces the account when changed.", PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()}},
			"enable_content_downloading": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				Description: "\"Can download\" permission (Jellyfin CanDownload / EnableContentDownloading). Music Assistant marks every track of an account without it as unavailable. Updated in place; only this permission is written, every other setting of the account is left as is.",
			},
		},
	}
}

// ValidateConfig refuses an empty password at plan time. A value that is not
// known yet is left to the apply.
func (r *UserResource) ValidateConfig(ctx context.Context, q resource.ValidateConfigRequest, a *resource.ValidateConfigResponse) {
	var pw types.String
	a.Diagnostics.Append(q.Config.GetAttribute(ctx, path.Root("password_wo"), &pw)...)
	if !pw.IsNull() && !pw.IsUnknown() && pw.ValueString() == "" {
		a.Diagnostics.AddAttributeError(path.Root("password_wo"), "Empty Polyfin user password", "password_wo must not be empty.")
	}
}

func (r *UserResource) Configure(_ context.Context, q resource.ConfigureRequest, a *resource.ConfigureResponse) {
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

func (r *UserResource) Create(ctx context.Context, q resource.CreateRequest, a *resource.CreateResponse) {
	var m userModel
	a.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	var pw types.String
	a.Diagnostics.Append(q.Config.GetAttribute(ctx, path.Root("password_wo"), &pw)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	u, err := r.client.CreateUser(ctx, m.Name.ValueString(), pw.ValueString(), m.IsAdministrator.ValueBool(), m.IsHidden.ValueBool())
	if err != nil {
		a.Diagnostics.AddError("Polyfin user refused", err.Error())
		return
	}
	if u.Downloads != m.EnableContentDownloading.ValueBool() {
		if u, err = r.client.SetUserDownloads(ctx, u.ID, m.EnableContentDownloading.ValueBool()); err != nil {
			a.Diagnostics.AddError("Polyfin user downloads refused", err.Error())
			return
		}
	}
	m.ID = types.StringValue(u.ID)
	m.PasswordWO = types.StringNull()
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *UserResource) Read(ctx context.Context, q resource.ReadRequest, a *resource.ReadResponse) {
	var m userModel
	a.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	u, found, err := r.client.FindUser(ctx, m.ID.ValueString())
	if err != nil {
		a.Diagnostics.AddError("Polyfin user read failed", err.Error())
		return
	}
	if !found {
		a.State.RemoveResource(ctx)
		return
	}
	m.Name = types.StringValue(u.Name)
	m.IsAdministrator = types.BoolValue(u.IsAdministrator)
	m.IsHidden = types.BoolValue(u.IsHidden)
	m.EnableContentDownloading = types.BoolValue(u.Downloads)
	m.PasswordWO = types.StringNull()
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *UserResource) Update(ctx context.Context, q resource.UpdateRequest, a *resource.UpdateResponse) {
	var m, prior userModel
	var pw types.String
	a.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	a.Diagnostics.Append(q.State.Get(ctx, &prior)...)
	a.Diagnostics.Append(q.Config.GetAttribute(ctx, path.Root("password_wo"), &pw)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	if !m.EnableContentDownloading.Equal(prior.EnableContentDownloading) {
		if _, err := r.client.SetUserDownloads(ctx, m.ID.ValueString(), m.EnableContentDownloading.ValueBool()); err != nil {
			a.Diagnostics.AddError("Polyfin user downloads refused", err.Error())
			return
		}
	}
	// The password goes last: a failure keeps the former version in the state,
	// so the next apply sends it again. Removing the version sends nothing.
	if !m.PasswordWOVersion.IsNull() && !m.PasswordWOVersion.Equal(prior.PasswordWOVersion) {
		if err := r.client.SetUserPassword(ctx, m.ID.ValueString(), pw.ValueString()); err != nil {
			a.Diagnostics.AddError("Polyfin user password refused", err.Error())
			return
		}
	}
	m.PasswordWO = types.StringNull()
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *UserResource) Delete(ctx context.Context, q resource.DeleteRequest, a *resource.DeleteResponse) {
	var m userModel
	a.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteUser(ctx, m.ID.ValueString()); err != nil {
		a.Diagnostics.AddError("Polyfin user delete failed", err.Error())
	}
}

func (r *UserResource) ImportState(ctx context.Context, q resource.ImportStateRequest, a *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), q, a)
}
