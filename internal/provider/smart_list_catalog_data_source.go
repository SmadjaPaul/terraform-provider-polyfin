package provider

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*SmartListCatalogDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*SmartListCatalogDataSource)(nil)

// SmartListCatalogDataSource finds one catalog a smart list may draw from by
// the names the admin app shows, so that a configuration never hard-codes the
// ids of addons.
type SmartListCatalogDataSource struct{ client *polyfin.Client }

type smartListCatalogModel2 struct {
	AddonName   types.String `tfsdk:"addon_name"`
	CatalogName types.String `tfsdk:"catalog_name"`
	Type        types.String `tfsdk:"type"`
	AddonID     types.String `tfsdk:"addon_id"`
	CatalogID   types.String `tfsdk:"catalog_id"`
}

func NewSmartListCatalogDataSource() datasource.DataSource { return &SmartListCatalogDataSource{} }

func (d *SmartListCatalogDataSource) Metadata(_ context.Context, q datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_smart_list_catalog"
}

func (d *SmartListCatalogDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	r.Schema = dschema.Schema{
		Description: "One catalog a server smart list may draw from, found by the addon and catalog names of the admin app. Fails when no catalog, or several, match.",
		Attributes: map[string]dschema.Attribute{
			"addon_name":   dschema.StringAttribute{Required: true, Description: "Name of the addon, local folder or IPTV source."},
			"catalog_name": dschema.StringAttribute{Required: true, Description: "Name of the catalog, as the list editor shows it."},
			"type":         dschema.StringAttribute{Optional: true, Computed: true, Description: "`movie` or `series`. Give it when the catalog name exists for both."},
			"addon_id":     dschema.StringAttribute{Computed: true, Description: "Id to give to the `addon_id` of a polyfin_smart_list catalog."},
			"catalog_id":   dschema.StringAttribute{Computed: true, Description: "Id to give to the `catalog_id` of a polyfin_smart_list catalog."},
		},
	}
}

func (d *SmartListCatalogDataSource) Configure(_ context.Context, q datasource.ConfigureRequest, r *datasource.ConfigureResponse) {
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

func (d *SmartListCatalogDataSource) Read(ctx context.Context, q datasource.ReadRequest, r *datasource.ReadResponse) {
	var m smartListCatalogModel2
	r.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if r.Diagnostics.HasError() {
		return
	}
	if d.client == nil {
		r.Diagnostics.AddError("Missing client", "Configure Polyfin provider.")
		return
	}
	all, err := d.client.ListSmartCatalogs(ctx)
	if err != nil {
		r.Diagnostics.AddError("Unable to list smart list catalogs", err.Error())
		return
	}
	var hits []polyfin.SmartCatalogInfo
	for _, c := range all {
		if c.AddonName != m.AddonName.ValueString() || c.CatalogName != m.CatalogName.ValueString() {
			continue
		}
		if !m.Type.IsNull() && !m.Type.IsUnknown() && c.CatalogType != m.Type.ValueString() {
			continue
		}
		hits = append(hits, c)
	}
	if len(hits) != 1 {
		r.Diagnostics.AddError("Catalog not found or ambiguous",
			fmt.Sprintf("%d catalogs match addon %q and catalog %q: name the type, or fix the names. Available: %s",
				len(hits), m.AddonName.ValueString(), m.CatalogName.ValueString(), availableCatalogs(all, m.AddonName.ValueString(), m.CatalogName.ValueString())))
		return
	}
	m.Type = types.StringValue(hits[0].CatalogType)
	m.AddonID = types.StringValue(hits[0].AddonID)
	m.CatalogID = types.StringValue(hits[0].CatalogID)
	r.Diagnostics.Append(r.State.Set(ctx, &m)...)
}

// availableCatalogs names what a lookup could have meant. When the addon
// exists it lists the catalogs of that addon whose name contains the requested
// catalog name (any case); with no such catalog it says how many the addon has
// and lists the first few. When the addon does not exist it lists the sources.
// Names and one-letter types only, never an id, so the message can be shown in
// a log. The output is deliberately terse: CI logs keep about 300 characters.
func availableCatalogs(all []polyfin.SmartCatalogInfo, addon, needle string) string {
	var inAddon, matching, sources []string
	seen := map[string]bool{}
	needle = strings.ToLower(strings.TrimSpace(needle))
	for _, c := range all {
		if !seen[c.AddonName] {
			seen[c.AddonName] = true
			sources = append(sources, fmt.Sprintf("%q", c.AddonName))
		}
		if c.AddonName != addon {
			continue
		}
		item := fmt.Sprintf("%s~%s", c.CatalogName, typeLetter(c.CatalogType))
		inAddon = append(inAddon, item)
		if needle != "" && strings.Contains(strings.ToLower(c.CatalogName), needle) {
			matching = append(matching, item)
		}
	}
	sort.Strings(inAddon)
	sort.Strings(matching)
	var out string
	switch {
	case len(inAddon) == 0:
		sort.Strings(sources)
		out = "no such addon, sources: " + strings.Join(sources, ", ")
	case len(matching) > 0:
		out = fmt.Sprintf("%d/%d contain %q: %s", len(matching), len(inAddon), needle, strings.Join(matching, "|"))
	default:
		first := inAddon
		if len(first) > 8 {
			first = first[:8]
		}
		out = fmt.Sprintf("0/%d contain %q; first: %s", len(inAddon), needle, strings.Join(first, "|"))
	}
	if len(out) > 1800 {
		out = out[:1800] + "…"
	}
	return out
}

func typeLetter(t string) string {
	if t == "" {
		return "?"
	}
	return strings.ToUpper(t[:1])
}
