package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	schema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = (*HomeRowResource)(nil)
var _ resource.ResourceWithConfigure = (*HomeRowResource)(nil)
var _ resource.ResourceWithImportState = (*HomeRowResource)(nil)

// HomeRowResource manages one catalog row of the web player's home page for
// every user (Settings > Web player > Home rows). Creating a row whose name is
// already taken is refused: import it instead, so that a row made by hand is
// never doubled. Other kinds of row (Top picks, playlists, collections) and the
// order of the rows stay in the Polyfin interface.
type HomeRowResource struct{ client *polyfin.Client }

type homeRowModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Place       types.String `tfsdk:"place"`
	AddonID     types.String `tfsdk:"addon_id"`
	CatalogType types.String `tfsdk:"catalog_type"`
	CatalogID   types.String `tfsdk:"catalog_id"`
	Count       types.Int64  `tfsdk:"titles"`
}

func NewHomeRowResource() resource.Resource { return &HomeRowResource{} }

var homeRowPlaces = map[string]bool{"top": true}

func (r *HomeRowResource) Metadata(_ context.Context, q resource.MetadataRequest, a *resource.MetadataResponse) {
	a.TypeName = q.ProviderTypeName + "_home_row"
}

func (r *HomeRowResource) Schema(_ context.Context, _ resource.SchemaRequest, a *resource.SchemaResponse) {
	a.Schema = schema.Schema{
		Description: "A catalog row on the home page of the Polyfin web player, shown to every user (Settings > Web player > Home rows). Owns only the row itself: it never touches users, libraries or the other rows. Read the addon and catalog ids with the polyfin_smart_list_catalogs data source.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "Polyfin home row id.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"name": schema.StringAttribute{Required: true, Description: "Title of the row. Must be unique among the home rows: creating a row whose name exists is refused, import it instead."},
			"place": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("top"),
				Description: "Where the row goes. Only `top` (at the top of the home page) is supported.",
			},
			"addon_id":     schema.StringAttribute{Required: true, Description: "Id of the addon that holds the catalog."},
			"catalog_type": schema.StringAttribute{Required: true, Description: "`movie` or `series`: a catalog has one row per type."},
			"catalog_id":   schema.StringAttribute{Required: true, Description: "Id of the catalog in the addon."},
			"titles": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(3),
				Description: "Number of titles the row asks for. Defaults to 3, the value Polyfin gives a new row.",
			},
		},
	}
}

func (r *HomeRowResource) ValidateConfig(ctx context.Context, q resource.ValidateConfigRequest, a *resource.ValidateConfigResponse) {
	var m homeRowModel
	a.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if !m.Place.IsNull() && !m.Place.IsUnknown() && !homeRowPlaces[m.Place.ValueString()] {
		a.Diagnostics.AddAttributeError(path.Root("place"), "Unsupported place", "Only `top` is supported.")
	}
	if !m.CatalogType.IsNull() && !m.CatalogType.IsUnknown() {
		if t := m.CatalogType.ValueString(); t != "movie" && t != "series" {
			a.Diagnostics.AddAttributeError(path.Root("catalog_type"), "Unsupported catalog type", "Use `movie` or `series`.")
		}
	}
}

func (r *HomeRowResource) Configure(_ context.Context, q resource.ConfigureRequest, a *resource.ConfigureResponse) {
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

func (m homeRowModel) toRow() polyfin.HomeRow {
	return polyfin.HomeRow{
		ID: m.ID.ValueString(), Name: m.Name.ValueString(), Kind: "catalog",
		Place: m.Place.ValueString(), AddonID: m.AddonID.ValueString(),
		CatalogType: m.CatalogType.ValueString(), CatalogID: m.CatalogID.ValueString(),
		Count: int(m.Count.ValueInt64()), Everyone: true,
	}
}

func (m *homeRowModel) fromRow(row polyfin.HomeRow) {
	m.ID = types.StringValue(row.ID)
	m.Name = types.StringValue(row.Name)
	m.Place = types.StringValue(row.Place)
	m.AddonID = types.StringValue(row.AddonID)
	m.CatalogType = types.StringValue(row.CatalogType)
	m.CatalogID = types.StringValue(row.CatalogID)
	m.Count = types.Int64Value(int64(row.Count))
}

func (r *HomeRowResource) Create(ctx context.Context, q resource.CreateRequest, a *resource.CreateResponse) {
	var m homeRowModel
	a.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	if _, found, err := r.client.FindHomeRowByName(ctx, m.Name.ValueString()); err != nil {
		a.Diagnostics.AddError("Polyfin home row read failed", err.Error())
		return
	} else if found {
		a.Diagnostics.AddError("Polyfin home row already exists",
			fmt.Sprintf("A home row named %q exists. Import it instead of creating a second one: `tofu import <address> name:%s`.", m.Name.ValueString(), m.Name.ValueString()))
		return
	}
	created, err := r.client.CreateHomeRow(ctx, m.toRow())
	if err != nil {
		a.Diagnostics.AddError("Polyfin home row refused", err.Error())
		return
	}
	m.ID = types.StringValue(created.ID)
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *HomeRowResource) Read(ctx context.Context, q resource.ReadRequest, a *resource.ReadResponse) {
	var m homeRowModel
	a.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	row, found, err := r.client.FindHomeRow(ctx, m.ID.ValueString())
	if err != nil {
		a.Diagnostics.AddError("Polyfin home row read failed", err.Error())
		return
	}
	if !found {
		a.State.RemoveResource(ctx)
		return
	}
	m.fromRow(row)
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *HomeRowResource) Update(ctx context.Context, q resource.UpdateRequest, a *resource.UpdateResponse) {
	var m homeRowModel
	a.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	var state homeRowModel
	a.Diagnostics.Append(q.State.Get(ctx, &state)...)
	m.ID = state.ID
	if err := r.client.UpdateHomeRow(ctx, m.ID.ValueString(), m.toRow()); err != nil {
		a.Diagnostics.AddError("Polyfin home row refused", err.Error())
		return
	}
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *HomeRowResource) Delete(ctx context.Context, q resource.DeleteRequest, a *resource.DeleteResponse) {
	var m homeRowModel
	a.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteHomeRow(ctx, m.ID.ValueString()); err != nil {
		a.Diagnostics.AddError("Polyfin home row delete failed", err.Error())
	}
}

// ImportState takes the row id, or `name:<name>` for a row made by hand.
func (r *HomeRowResource) ImportState(ctx context.Context, q resource.ImportStateRequest, a *resource.ImportStateResponse) {
	id := q.ID
	if name, ok := strings.CutPrefix(id, "name:"); ok {
		if r.client == nil {
			a.Diagnostics.AddError("Missing client", "Configure provider")
			return
		}
		row, found, err := r.client.FindHomeRowByName(ctx, name)
		if err != nil {
			a.Diagnostics.AddError("Polyfin home row read failed", err.Error())
			return
		}
		if !found {
			a.Diagnostics.AddError("Polyfin home row not found", fmt.Sprintf("No home row is named %q.", name))
			return
		}
		id = row.ID
	}
	a.Diagnostics.Append(a.State.SetAttribute(ctx, path.Root("id"), id)...)
}
