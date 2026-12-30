package polyfin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

const homeRowsPath = "/admin/api/home-rows"

// HomeRow is one row of the web player's home page (Settings > Web player >
// Home rows) that an administrator adds for every user. Only the fields this
// provider owns are carried; the schedule, note and per-user options keep the
// defaults Polyfin gives a new row.
type HomeRow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Place       string `json:"place"`
	AddonID     string `json:"addonId"`
	CatalogType string `json:"catalogType"`
	CatalogID   string `json:"catalogId"`
	Count       int    `json:"count"`
	Everyone    bool   `json:"everyone"`
}

// homeRowBody is the request body: the row without its id.
type homeRowBody struct {
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Place        string   `json:"place"`
	AddonID      string   `json:"addonId"`
	CatalogType  string   `json:"catalogType"`
	CatalogID    string   `json:"catalogId"`
	CollectionID string   `json:"collectionId"`
	PlaylistID   string   `json:"playlistId"`
	Count        int      `json:"count"`
	Everyone     bool     `json:"everyone"`
	Users        []string `json:"users"`
}

func homeRowBodyOf(r HomeRow) homeRowBody {
	return homeRowBody{
		Name: r.Name, Kind: r.Kind, Place: r.Place, AddonID: r.AddonID,
		CatalogType: r.CatalogType, CatalogID: r.CatalogID, Count: r.Count,
		Everyone: true, Users: []string{},
	}
}

// ListHomeRows reads GET /admin/api/home-rows, in the order Polyfin shows them.
func (c *Client) ListHomeRows(ctx context.Context) ([]HomeRow, error) {
	if err := c.CheckAdmin(ctx); err != nil {
		return nil, err
	}
	var out struct {
		Rows []HomeRow `json:"rows"`
	}
	if _, err := c.request(ctx, "GET", homeRowsPath, nil, &out); err != nil {
		return nil, err
	}
	return out.Rows, nil
}

// FindHomeRow returns the row with the given id, if any.
func (c *Client) FindHomeRow(ctx context.Context, id string) (HomeRow, bool, error) {
	rows, err := c.ListHomeRows(ctx)
	if err != nil {
		return HomeRow{}, false, err
	}
	for _, r := range rows {
		if r.ID == id {
			return r, true, nil
		}
	}
	return HomeRow{}, false, nil
}

// FindHomeRowByName returns the only row with the given name. Two rows may
// share a name in Polyfin: that is an error, not a guess.
func (c *Client) FindHomeRowByName(ctx context.Context, name string) (HomeRow, bool, error) {
	rows, err := c.ListHomeRows(ctx)
	if err != nil {
		return HomeRow{}, false, err
	}
	var found []HomeRow
	for _, r := range rows {
		if r.Name == name {
			found = append(found, r)
		}
	}
	switch len(found) {
	case 0:
		return HomeRow{}, false, nil
	case 1:
		return found[0], true, nil
	}
	return HomeRow{}, false, errors.New("several Polyfin home rows share this name: import one by its id")
}

// CreateHomeRow adds a row with POST. When the answer carries no id, the row is
// found again by its name.
func (c *Client) CreateHomeRow(ctx context.Context, r HomeRow) (HomeRow, error) {
	if err := c.CheckAdmin(ctx); err != nil {
		return HomeRow{}, err
	}
	var out HomeRow
	if _, err := c.request(ctx, "POST", homeRowsPath, homeRowBodyOf(r), &out); err != nil {
		return HomeRow{}, err
	}
	if out.ID != "" {
		return out, nil
	}
	found, ok, err := c.FindHomeRowByName(ctx, r.Name)
	if err != nil {
		return HomeRow{}, err
	}
	if !ok || found.ID == "" {
		return HomeRow{}, errors.New("Polyfin home row readback has no id")
	}
	return found, nil
}

// UpdateHomeRow changes a row with PATCH.
func (c *Client) UpdateHomeRow(ctx context.Context, id string, r HomeRow) error {
	if err := c.CheckAdmin(ctx); err != nil {
		return err
	}
	_, err := c.request(ctx, "PATCH", homeRowsPath+"/"+url.PathEscape(id), homeRowBodyOf(r), nil)
	return err
}

// DeleteHomeRow removes a row. A 404 means it is already gone.
func (c *Client) DeleteHomeRow(ctx context.Context, id string) error {
	if err := c.CheckAdmin(ctx); err != nil {
		return err
	}
	code, err := c.request(ctx, "DELETE", homeRowsPath+"/"+url.PathEscape(id), nil, nil)
	if err != nil && code != http.StatusNotFound {
		return err
	}
	return nil
}
