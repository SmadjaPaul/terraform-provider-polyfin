package polyfin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

const smartListsPath = "/admin/api/scopes/shared/smart-lists"

// SmartCatalog is one catalog a smart list draws from, as the list keeps it.
type SmartCatalog struct {
	AddonID string `json:"addonId"`
	Type    string `json:"type"`
	ID      string `json:"id"`
}

// SmartRule is a rule or a group of rules. A list's rules and exclusions are
// each a group (Field "group"). Only the fields Polyfin documents are carried,
// so that a rule read back has the same canonical form as the one sent.
type SmartRule struct {
	Field string      `json:"field"`
	Not   bool        `json:"not,omitempty"`
	Value string      `json:"value,omitempty"`
	Min   *float64    `json:"min,omitempty"`
	Max   *float64    `json:"max,omitempty"`
	From  string      `json:"from,omitempty"`
	To    string      `json:"to,omitempty"`
	Match string      `json:"match,omitempty"`
	Rules []SmartRule `json:"rules,omitempty"`
}

// SmartList is a server-wide smart list (scope "shared").
type SmartList struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	ShownAs  string         `json:"shownAs"`
	Catalogs []SmartCatalog `json:"catalogs"`
	Rules    SmartRule      `json:"rules"`
	Exclude  *SmartRule     `json:"exclude"`
	Sort     string         `json:"sort"`
	MaxItems *int           `json:"maxItems"`
}

// smartListBody is the request body: the same fields without the id.
type smartListBody struct {
	Name     string         `json:"name"`
	ShownAs  string         `json:"shownAs"`
	Catalogs []SmartCatalog `json:"catalogs"`
	Rules    SmartRule      `json:"rules"`
	Exclude  *SmartRule     `json:"exclude,omitempty"`
	Sort     string         `json:"sort"`
	MaxItems *int           `json:"maxItems"`
}

func bodyOf(l SmartList) smartListBody {
	if l.Catalogs == nil {
		l.Catalogs = []SmartCatalog{}
	}
	return smartListBody{l.Name, l.ShownAs, l.Catalogs, l.Rules, l.Exclude, l.Sort, l.MaxItems}
}

// ListSmartLists reads GET /admin/api/scopes/shared/smart-lists.
func (c *Client) ListSmartLists(ctx context.Context) ([]SmartList, error) {
	if err := c.CheckAdmin(ctx); err != nil {
		return nil, err
	}
	var out []SmartList
	if _, err := c.request(ctx, "GET", smartListsPath, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FindSmartList returns the list with the given id, if any.
func (c *Client) FindSmartList(ctx context.Context, id string) (SmartList, bool, error) {
	lists, err := c.ListSmartLists(ctx)
	if err != nil {
		return SmartList{}, false, err
	}
	for _, l := range lists {
		if l.ID == id {
			return l, true, nil
		}
	}
	return SmartList{}, false, nil
}

// FindSmartListByName returns the only list with the given name. Two lists
// may share a name in Polyfin: that is an error, not a guess.
func (c *Client) FindSmartListByName(ctx context.Context, name string) (SmartList, bool, error) {
	lists, err := c.ListSmartLists(ctx)
	if err != nil {
		return SmartList{}, false, err
	}
	var found []SmartList
	for _, l := range lists {
		if l.Name == name {
			found = append(found, l)
		}
	}
	switch len(found) {
	case 0:
		return SmartList{}, false, nil
	case 1:
		return found[0], true, nil
	}
	return SmartList{}, false, errors.New("several Polyfin smart lists share this name: import one by its id")
}

// CreateSmartList makes a list with POST and reads back the one Polyfin kept.
func (c *Client) CreateSmartList(ctx context.Context, l SmartList) (SmartList, error) {
	if err := c.CheckAdmin(ctx); err != nil {
		return SmartList{}, err
	}
	var out SmartList
	if _, err := c.request(ctx, "POST", smartListsPath, bodyOf(l), &out); err != nil {
		return SmartList{}, err
	}
	if out.ID == "" {
		return SmartList{}, errors.New("Polyfin smart list readback has no id")
	}
	return out, nil
}

// UpdateSmartList replaces a list's settings with PUT.
func (c *Client) UpdateSmartList(ctx context.Context, id string, l SmartList) (SmartList, error) {
	if err := c.CheckAdmin(ctx); err != nil {
		return SmartList{}, err
	}
	var out SmartList
	if _, err := c.request(ctx, "PUT", smartListsPath+"/"+url.PathEscape(id), bodyOf(l), &out); err != nil {
		return SmartList{}, err
	}
	return out, nil
}

// DeleteSmartList removes a list. A 404 means it is already gone.
func (c *Client) DeleteSmartList(ctx context.Context, id string) error {
	if err := c.CheckAdmin(ctx); err != nil {
		return err
	}
	code, err := c.request(ctx, "DELETE", smartListsPath+"/"+url.PathEscape(id), nil, nil)
	if err != nil && code != http.StatusNotFound {
		return err
	}
	return nil
}

// SmartCatalogInfo is a catalog a list may draw from, with the names the
// admin app shows.
type SmartCatalogInfo struct {
	AddonID     string `json:"addonId"`
	AddonName   string `json:"addonName"`
	Shared      bool   `json:"shared"`
	Source      string `json:"source"`
	CatalogType string `json:"catalogType"`
	CatalogID   string `json:"catalogId"`
	CatalogName string `json:"catalogName"`
}

// ListSmartCatalogs reads the catalogs a shared list may draw from.
func (c *Client) ListSmartCatalogs(ctx context.Context) ([]SmartCatalogInfo, error) {
	if err := c.CheckAdmin(ctx); err != nil {
		return nil, err
	}
	var out struct {
		Catalogs []SmartCatalogInfo `json:"catalogs"`
	}
	if _, err := c.request(ctx, "GET", smartListsPath+"/catalogs", nil, &out); err != nil {
		return nil, err
	}
	return out.Catalogs, nil
}

// CanonicalRule returns the JSON of a rule as this provider writes it, so
// that two spellings of the same rules compare equal.
func CanonicalRule(raw string) (string, SmartRule, error) {
	var r SmartRule
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return "", SmartRule{}, errors.New("rules must be a JSON group of rules with documented fields only")
	}
	if r.Field != "group" {
		return "", SmartRule{}, errors.New(`the top-level rule must be a group: {"field":"group","match":"all","rules":[...]}`)
	}
	out, err := json.Marshal(r)
	return string(out), r, err
}

// RuleJSON is the canonical JSON of a rule read from Polyfin.
func RuleJSON(r SmartRule) string {
	out, _ := json.Marshal(r)
	return string(out)
}
