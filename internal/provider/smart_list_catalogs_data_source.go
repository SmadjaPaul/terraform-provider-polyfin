package provider

import (
	"context"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*SmartListCatalogsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*SmartListCatalogsDataSource)(nil)

// SmartListCatalogsDataSource lists every catalog a server smart list may
// draw from, with the names the admin app shows. It exists to discover the
// exact names that polyfin_smart_list_catalog expects.
type SmartListCatalogsDataSource struct{ client *polyfin.Client }

type smartListCatalogsModel struct {
	Catalogs []smartListCatalogRow `tfsdk:"catalogs"`
}

type smartListCatalogRow struct {
	AddonName   types.String `tfsdk:"addon_name"`
	CatalogName types.String `tfsdk:"catalog_name"`
	Type        types.String `tfsdk:"type"`
	AddonID     types.String `tfsdk:"addon_id"`
	CatalogID   types.String `tfsdk:"catalog_id"`
}

func NewSmartListCatalogsDataSource() datasource.DataSource { return &SmartListCatalogsDataSource{} }

func (d *SmartListCatalogsDataSource) Metadata(_ context.Context, q datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_smart_list_catalogs"
}

func (d *SmartListCatalogsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	str := func(desc string) dschema.StringAttribute {
		return dschema.StringAttribute{Computed: true, Description: desc}
	}
	r.Schema = dschema.Schema{
		Description: "Every catalog a server smart list may draw from, with the addon and catalog names of the admin app. Read-only; holds no secret, no manifest address.",
		Attributes: map[string]dschema.Attribute{
			"catalogs": dschema.ListNestedAttribute{
				Computed: true,
				NestedObject: dschema.NestedAttributeObject{Attributes: map[string]dschema.Attribute{
					"addon_name":   str("Name of the addon, local folder or IPTV source."),
					"catalog_name": str("Name of the catalog."),
					"type":         str("`movie` or `series`."),
					"addon_id":     str("Source id for polyfin_smart_list."),
					"catalog_id":   str("Catalog id for polyfin_smart_list."),
				}},
			},
		},
	}
}

func (d *SmartListCatalogsDataSource) Configure(_ context.Context, q datasource.ConfigureRequest, r *datasource.ConfigureResponse) {
	if q.ProviderData == nil {
		return
	}
	c, ok := q.ProviderData.(*polyfin.Client)
	if !ok {
		r.Diagnostics.AddError("Invalid provider", "Provider client missing")
		return
	}
	d.client = c
}

func (d *SmartListCatalogsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, r *datasource.ReadResponse) {
	if d.client == nil {
		r.Diagnostics.AddError("Missing client", "Configure Polyfin provider.")
		return
	}
	all, err := d.client.ListSmartCatalogs(ctx)
	if err != nil {
		r.Diagnostics.AddError("Unable to list smart list catalogs", err.Error())
		return
	}
	m := smartListCatalogsModel{Catalogs: []smartListCatalogRow{}}
	for _, c := range all {
		m.Catalogs = append(m.Catalogs, smartListCatalogRow{
			AddonName: types.StringValue(c.AddonName), CatalogName: types.StringValue(c.CatalogName),
			Type: types.StringValue(c.CatalogType), AddonID: types.StringValue(c.AddonID), CatalogID: types.StringValue(c.CatalogID),
		})
	}
	r.Diagnostics.Append(r.State.Set(ctx, &m)...)
}
