package polyfin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// SendToSourceChoices mirrors upstream accounts.SendToSourceChoices (Polyfin
// 0.87): the values Settings > Playback > Send apps to the source holds.
var SendToSourceChoices = []string{"owners", "everyone", "none"}

// ValidateSendToSource applies upstream's rule: the choice must be one of
// owners, everyone or none. Upstream refuses any other value with
// invalid_send_to_source, so the provider refuses it before the write.
func ValidateSendToSource(choice string) error {
	if !slices.Contains(SendToSourceChoices, choice) {
		return fmt.Errorf("unknown send to source choice %q, expected one of %s", choice, strings.Join(SendToSourceChoices, ", "))
	}
	return nil
}

// SendToSourceFromLegacySwitch converts the former boolean switch into the
// choice Polyfin holds since 0.87. Upstream's own migration of the setting
// (internal/database/migrations/0276_send_to_source.sql) turns the switch on
// into everyone and off into owners, so a Terraform state written before the
// change is migrated the same way.
func SendToSourceFromLegacySwitch(enabled bool) string {
	if enabled {
		return "everyone"
	}
	return "owners"
}

// GetSendToSource reads Polyfin's server-wide "Send apps to the source"
// setting (Settings > Playback). Since Polyfin 0.87 the former switch
// sendAppsToSource is a choice: owners, the default, sends an app to the
// version's source (the debrid CDN) only when its user owns it; everyone
// sends every app, so the source's address, which may hold the key an addon
// was configured with, is told to every user; none relays every play through
// the server.
func (c *Client) GetSendToSource(ctx context.Context) (string, error) {
	if err := c.CheckAdmin(ctx); err != nil {
		return "", err
	}
	var result struct {
		SendToSource *string `json:"sendToSource"`
	}
	if _, err := c.request(ctx, "GET", "/admin/api/settings", nil, &result); err != nil {
		return "", err
	}
	if result.SendToSource == nil {
		return "", errors.New("Polyfin settings missing sendToSource (requires Polyfin 0.87 or later)")
	}
	return *result.SendToSource, nil
}

// SetSendToSource sends only sendToSource: upstream's settings PUT is
// partial, so every other setting keeps its value. The value is read back.
func (c *Client) SetSendToSource(ctx context.Context, choice string) error {
	if err := ValidateSendToSource(choice); err != nil {
		return err
	}
	if err := c.CheckAdmin(ctx); err != nil {
		return err
	}
	if err := c.putSetting(ctx, map[string]any{"sendToSource": choice}); err != nil {
		return err
	}
	current, err := c.GetSendToSource(ctx)
	if err != nil {
		return err
	}
	if current != choice {
		return fmt.Errorf("Polyfin sendToSource readback mismatch")
	}
	return nil
}

// GetRedirectAndroidRanges reads "Allow redirects for Android TV and Moonfin"
// (Settings > Playback, Polyfin 0.158+). Off, Polyfin relays the HTTPS byte
// ranges of those apps even when sendToSource would redirect them. An older
// server has no such setting: the result is then nil.
func (c *Client) GetRedirectAndroidRanges(ctx context.Context) (*bool, error) {
	if err := c.CheckAdmin(ctx); err != nil {
		return nil, err
	}
	var result struct {
		RedirectAndroidRanges *bool `json:"redirectAndroidRanges"`
	}
	if _, err := c.request(ctx, "GET", "/admin/api/settings", nil, &result); err != nil {
		return nil, err
	}
	return result.RedirectAndroidRanges, nil
}

// SetRedirectAndroidRanges sends only redirectAndroidRanges and reads it back.
// It refuses a server without the setting before any write.
func (c *Client) SetRedirectAndroidRanges(ctx context.Context, enabled bool) error {
	current, err := c.GetRedirectAndroidRanges(ctx)
	if err != nil {
		return err
	}
	if current == nil {
		return errors.New("Polyfin settings missing redirectAndroidRanges (requires Polyfin 0.158 or later)")
	}
	if err := c.putSetting(ctx, map[string]any{"redirectAndroidRanges": enabled}); err != nil {
		return err
	}
	current, err = c.GetRedirectAndroidRanges(ctx)
	if err != nil {
		return err
	}
	if current == nil || *current != enabled {
		return fmt.Errorf("Polyfin redirectAndroidRanges readback mismatch")
	}
	return nil
}
