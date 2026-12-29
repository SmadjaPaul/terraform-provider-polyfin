package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	schema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = (*SmartListResource)(nil)
var _ resource.ResourceWithConfigure = (*SmartListResource)(nil)
var _ resource.ResourceWithImportState = (*SmartListResource)(nil)
var _ resource.ResourceWithValidateConfig = (*SmartListResource)(nil)

// SmartListResource manages one server-wide Polyfin smart list (Content >
// Libraries > Add a smart list). Creating a list whose name is already taken
// is refused: import it instead, so that a list made by hand is never doubled.
type SmartListResource struct{ client *polyfin.Client }

type smartListCatalogModel struct {
	AddonID types.String `tfsdk:"addon_id"`
	Type    types.String `tfsdk:"type"`
	ID      types.String `tfsdk:"catalog_id"`
}

type smartListModel struct {
	ID          types.String            `tfsdk:"id"`
	Name        types.String            `tfsdk:"name"`
	ShownAs     types.String            `tfsdk:"shown_as"`
	Catalogs    []smartListCatalogModel `tfsdk:"catalogs"`
	RulesJSON   types.String            `tfsdk:"rules_json"`
	ExcludeJSON types.String            `tfsdk:"exclude_json"`
	Sort        types.String            `tfsdk:"sort"`
	MaxItems    types.Int64             `tfsdk:"max_items"`
}

func NewSmartListResource() resource.Resource { return &SmartListResource{} }

var smartListShownAs = map[string]bool{"library": true, "collection": true}
var smartListSorts = map[string]bool{
	"catalog": true, "premiere": true, "latestEpisode": true, "seasonPremiere": true,
	"rating": true, "name": true, "random": true, "datePlayed": true,
}

func (r *SmartListResource) Metadata(_ context.Context, q resource.MetadataRequest, a *resource.MetadataResponse) {
	a.TypeName = q.ProviderTypeName + "_smart_list"
}

func (r *SmartListResource) Schema(_ context.Context, _ resource.SchemaRequest, a *resource.SchemaResponse) {
	a.Schema = schema.Schema{
		Description: "A server-wide Polyfin smart list (Content > Libraries > Add a smart list) that gathers titles from catalogs, optionally shown as a library. Owns only the list itself: it never touches users, their visible libraries or the original libraries. Needs Polyfin >= 0.157 for genre, year and tag filters in the apps.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "Polyfin smart list id.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"name": schema.StringAttribute{Required: true, Description: "Name of the list, as the apps show it. Must be unique among the server's lists: creating a list whose name exists is refused, import it instead."},
			"shown_as": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("library"),
				Description: "`library` or `collection`.",
			},
			"catalogs": schema.ListNestedAttribute{
				Required:    true,
				Description: "Catalogs the list draws from, in order. Read them with the polyfin_smart_list_catalog data source.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"addon_id":   schema.StringAttribute{Required: true, Description: "Id of the addon, local folder or IPTV source that holds the catalog."},
					"type":       schema.StringAttribute{Required: true, Description: "Catalog type: `movie` or `series`."},
					"catalog_id": schema.StringAttribute{Required: true, Description: "Catalog id inside its source."},
				}},
			},
			"rules_json": schema.StringAttribute{
				Optional:    true,
				Description: "Rules of the list as a JSON group: `{\"field\":\"group\",\"match\":\"all\",\"rules\":[{\"field\":\"genre\",\"value\":\"Animation\"}]}`. `match` is `all` or `any`; a group may hold groups; `not` negates a rule. Left out, the list keeps every title of its catalogs. Use `jsonencode`.",
			},
			"exclude_json": schema.StringAttribute{
				Optional:    true,
				Description: "Exclusions as a JSON group, same shape as rules_json. A title they match is left out. Left out, nothing is excluded.",
			},
			"sort": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("catalog"),
				Description: "`catalog`, `premiere`, `latestEpisode`, `seasonPremiere`, `rating`, `name`, `random` or `datePlayed`.",
			},
			"max_items": schema.Int64Attribute{
				Optional: true, Description: "Maximum titles, 1 to 20000. Left out, no maximum but the catalogs'.",
			},
		},
	}
}

func (r *SmartListResource) ValidateConfig(ctx context.Context, q resource.ValidateConfigRequest, a *resource.ValidateConfigResponse) {
	var m smartListModel
	a.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if !m.Name.IsUnknown() && strings.TrimSpace(m.Name.ValueString()) == "" {
		a.Diagnostics.AddAttributeError(path.Root("name"), "Empty smart list name", "name must not be empty.")
	}
	if !m.ShownAs.IsNull() && !m.ShownAs.IsUnknown() && !smartListShownAs[m.ShownAs.ValueString()] {
		a.Diagnostics.AddAttributeError(path.Root("shown_as"), "Invalid shown_as", "Use library or collection.")
	}
	if !m.Sort.IsNull() && !m.Sort.IsUnknown() && !smartListSorts[m.Sort.ValueString()] {
		a.Diagnostics.AddAttributeError(path.Root("sort"), "Invalid sort", "Use a sort Polyfin documents: catalog, premiere, latestEpisode, seasonPremiere, rating, name, random or datePlayed.")
	}
	if !m.MaxItems.IsNull() && !m.MaxItems.IsUnknown() && (m.MaxItems.ValueInt64() < 1 || m.MaxItems.ValueInt64() > 20000) {
		a.Diagnostics.AddAttributeError(path.Root("max_items"), "Invalid max_items", "max_items is from 1 to 20000.")
	}
	if len(m.Catalogs) == 0 && m.Catalogs != nil {
		a.Diagnostics.AddAttributeError(path.Root("catalogs"), "No catalog", "A list needs at least one catalog.")
	}
	for name, v := range map[string]types.String{"rules_json": m.RulesJSON, "exclude_json": m.ExcludeJSON} {
		if v.IsNull() || v.IsUnknown() {
			continue
		}
		if _, _, err := polyfin.CanonicalRule(v.ValueString()); err != nil {
			a.Diagnostics.AddAttributeError(path.Root(name), "Invalid rules", err.Error())
		}
	}
}

func (r *SmartListResource) Configure(_ context.Context, q resource.ConfigureRequest, a *resource.ConfigureResponse) {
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

// toList turns a planned model into the list sent to Polyfin.
func (m smartListModel) toList() polyfin.SmartList {
	l := polyfin.SmartList{
		Name: m.Name.ValueString(), ShownAs: m.ShownAs.ValueString(), Sort: m.Sort.ValueString(),
		Rules: polyfin.SmartRule{Field: "group", Match: "all"},
	}
	for _, c := range m.Catalogs {
		l.Catalogs = append(l.Catalogs, polyfin.SmartCatalog{AddonID: c.AddonID.ValueString(), Type: c.Type.ValueString(), ID: c.ID.ValueString()})
	}
	if !m.RulesJSON.IsNull() {
		_, l.Rules, _ = polyfin.CanonicalRule(m.RulesJSON.ValueString())
	}
	if !m.ExcludeJSON.IsNull() {
		_, ex, _ := polyfin.CanonicalRule(m.ExcludeJSON.ValueString())
		l.Exclude = &ex
	}
	if !m.MaxItems.IsNull() {
		n := int(m.MaxItems.ValueInt64())
		l.MaxItems = &n
	}
	return l
}

// keepRule returns the state's spelling of a rule when Polyfin holds the same
// rules, so that a refresh never shows a diff on spacing or key order.
func keepRule(state types.String, server polyfin.SmartRule, emptyIsNull bool) types.String {
	if emptyIsNull && len(server.Rules) == 0 {
		return types.StringNull()
	}
	if !state.IsNull() && !state.IsUnknown() {
		if canon, _, err := polyfin.CanonicalRule(state.ValueString()); err == nil && canon == polyfin.RuleJSON(server) {
			return state
		}
	}
	return types.StringValue(polyfin.RuleJSON(server))
}

// fromList copies what Polyfin holds into the model, keeping the spelling of
// the rules the state already has when they mean the same.
func (m *smartListModel) fromList(l polyfin.SmartList) {
	m.ID = types.StringValue(l.ID)
	m.Name = types.StringValue(l.Name)
	m.ShownAs = types.StringValue(l.ShownAs)
	m.Sort = types.StringValue(l.Sort)
	m.Catalogs = nil
	for _, c := range l.Catalogs {
		m.Catalogs = append(m.Catalogs, smartListCatalogModel{types.StringValue(c.AddonID), types.StringValue(c.Type), types.StringValue(c.ID)})
	}
	if l.Rules.Match == "" {
		l.Rules.Match = "all"
	}
	// Rules left out in the configuration mean an empty group: null when empty.
	m.RulesJSON = keepRule(m.RulesJSON, l.Rules, true)
	if l.Exclude == nil || len(l.Exclude.Rules) == 0 {
		m.ExcludeJSON = types.StringNull()
	} else {
		m.ExcludeJSON = keepRule(m.ExcludeJSON, *l.Exclude, false)
	}
	if l.MaxItems == nil {
		m.MaxItems = types.Int64Null()
	} else {
		m.MaxItems = types.Int64Value(int64(*l.MaxItems))
	}
}

func (r *SmartListResource) Create(ctx context.Context, q resource.CreateRequest, a *resource.CreateResponse) {
	var m smartListModel
	a.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	if _, found, err := r.client.FindSmartListByName(ctx, m.Name.ValueString()); err != nil {
		a.Diagnostics.AddError("Polyfin smart list read failed", err.Error())
		return
	} else if found {
		a.Diagnostics.AddError("Polyfin smart list already exists",
			fmt.Sprintf("A smart list named %q exists. Import it instead of creating a second one: `tofu import <address> name:%s`.", m.Name.ValueString(), m.Name.ValueString()))
		return
	}
	created, err := r.client.CreateSmartList(ctx, m.toList())
	if err != nil {
		a.Diagnostics.AddError("Polyfin smart list refused", err.Error())
		return
	}
	m.ID = types.StringValue(created.ID)
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *SmartListResource) Read(ctx context.Context, q resource.ReadRequest, a *resource.ReadResponse) {
	var m smartListModel
	a.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	l, found, err := r.client.FindSmartList(ctx, m.ID.ValueString())
	if err != nil {
		a.Diagnostics.AddError("Polyfin smart list read failed", err.Error())
		return
	}
	if !found {
		a.State.RemoveResource(ctx)
		return
	}
	m.fromList(l)
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *SmartListResource) Update(ctx context.Context, q resource.UpdateRequest, a *resource.UpdateResponse) {
	var m smartListModel
	a.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if r.client == nil {
		a.Diagnostics.AddError("Missing client", "Configure provider")
		return
	}
	if _, err := r.client.UpdateSmartList(ctx, m.ID.ValueString(), m.toList()); err != nil {
		a.Diagnostics.AddError("Polyfin smart list refused", err.Error())
		return
	}
	a.Diagnostics.Append(a.State.Set(ctx, &m)...)
}

func (r *SmartListResource) Delete(ctx context.Context, q resource.DeleteRequest, a *resource.DeleteResponse) {
	var m smartListModel
	a.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if a.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteSmartList(ctx, m.ID.ValueString()); err != nil {
		a.Diagnostics.AddError("Polyfin smart list delete failed", err.Error())
	}
}

// ImportState takes the list id, or `name:<name>` for a list made by hand.
func (r *SmartListResource) ImportState(ctx context.Context, q resource.ImportStateRequest, a *resource.ImportStateResponse) {
	id := q.ID
	if name, ok := strings.CutPrefix(id, "name:"); ok {
		if r.client == nil {
			a.Diagnostics.AddError("Missing client", "Configure provider")
			return
		}
		l, found, err := r.client.FindSmartListByName(ctx, name)
		if err != nil {
			a.Diagnostics.AddError("Polyfin smart list read failed", err.Error())
			return
		}
		if !found {
			a.Diagnostics.AddError("Polyfin smart list not found", fmt.Sprintf("No smart list is named %q.", name))
			return
		}
		id = l.ID
	}
	a.Diagnostics.Append(a.State.SetAttribute(ctx, path.Root("id"), id)...)
}
