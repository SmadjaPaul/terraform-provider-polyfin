// Package journey walks the onboarding path of a non-admin account on a
// Polyfin server: the sign-in, the playback profile of a television and the
// playback on it. It is an acceptance harness: it keeps no credential and
// touches no Terraform state.
package journey

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SmadjaPaul/terraform-provider-polyfin/internal/polyfin"
)

const (
	// Pass is a step that ended as expected, Fail a step the server
	// refused, Skip a step that could not run.
	Pass = "PASS"
	Fail = "FAIL"
	Skip = "SKIP"
)

// Step is one step of the journey and what came of it.
type Step struct {
	Name   string
	Status string
	Detail string
}

// Options describes the synthetic account and what the television plays.
type Options struct {
	Endpoint  string
	Name      string
	Password  string
	ItemID    string
	OIDCToken string
}

// The synthetic television of the journey: a Jellyfin application on a
// living-room device.
const (
	tvID      = "polyfin-journey-tv"
	tvName    = "Journey TV"
	tvClient  = "Polyfin journey"
	tvVersion = "1.0"
)

// tvProfile is the playback profile the television declares: it plays H.264
// in MP4 as it is, and lets the server convert anything else.
func tvProfile() map[string]any {
	return map[string]any{
		"Name":                tvName,
		"DirectPlayProfiles":  []map[string]any{{"Type": "Video", "Container": "mp4,m4v", "VideoCodec": "h264", "AudioCodec": "aac"}},
		"TranscodingProfiles": []map[string]any{{"Type": "Video", "Container": "ts", "Protocol": "http", "Context": "Streaming", "VideoCodec": "h264", "AudioCodec": "aac"}},
	}
}

// journeyHTTP never follows a redirect: the token must not reach another host.
var journeyHTTP = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// call sends one request as the television, with the token of the account,
// and decodes the answer into out when out is not nil.
func call(ctx context.Context, endpoint, method, path, token string, body, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return errors.New("could not encode the request")
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint+path, reader)
	if err != nil {
		return errors.New("could not build the request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("MediaBrowser Client=%q, Device=%q, DeviceId=%q, Version=%q, Token=%q", tvClient, tvName, tvID, tvVersion, token))
	res, err := journeyHTTP.Do(req)
	if err != nil {
		return errors.New("Polyfin did not answer (details suppressed)")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		return fmt.Errorf("%s %s returned HTTP %d", method, path, res.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out); err != nil && err != io.EOF {
			return errors.New("Polyfin answered invalid JSON")
		}
	}
	return nil
}

// account is what the server tells of an account.
type account struct {
	Policy struct {
		IsAdministrator bool `json:"IsAdministrator"`
		IsDisabled      bool `json:"IsDisabled"`
	} `json:"Policy"`
}

// signIn signs the synthetic account in and gives the token of its session.
// The account must not be an administrator.
func signIn(ctx context.Context, endpoint, name, password string) (string, error) {
	var answer struct {
		AccessToken string  `json:"AccessToken"`
		User        account `json:"User"`
	}
	body := map[string]string{"Username": name, "Pw": password}
	if err := call(ctx, endpoint, http.MethodPost, "/Users/AuthenticateByName", "", body, &answer); err != nil {
		return "", err
	}
	if answer.AccessToken == "" {
		return "", errors.New("the sign-in returned no access token")
	}
	if answer.User.Policy.IsAdministrator {
		return "", errors.New("the signed-in account is an administrator")
	}
	return answer.AccessToken, nil
}

// registerProfile records the playback profile of the television.
func registerProfile(ctx context.Context, endpoint, token string) error {
	body := map[string]any{"PlayableMediaTypes": []string{"Video", "Audio"}, "SupportedCommands": []string{"PlayState", "Play"}, "DeviceProfile": tvProfile()}
	return call(ctx, endpoint, http.MethodPost, "/Sessions/Capabilities/Full", token, body, nil)
}

// play starts a playback on the television and checks the session it opens.
func play(ctx context.Context, endpoint, token, itemID string) error {
	var info struct {
		MediaSources []struct {
			Id string `json:"Id"`
		} `json:"MediaSources"`
		PlaySessionId string `json:"PlaySessionId"`
	}
	body := map[string]any{"DeviceProfile": tvProfile()}
	if err := call(ctx, endpoint, http.MethodPost, "/Items/"+url.PathEscape(itemID)+"/PlaybackInfo", token, body, &info); err != nil {
		return err
	}
	if len(info.MediaSources) == 0 {
		return errors.New("Polyfin offered no media source to play")
	}
	report := map[string]any{"ItemId": itemID, "MediaSourceId": info.MediaSources[0].Id, "PlaySessionId": info.PlaySessionId, "PlayMethod": "DirectPlay", "PositionTicks": 0}
	if err := call(ctx, endpoint, http.MethodPost, "/Sessions/Playing", token, report, nil); err != nil {
		return err
	}
	var sessions []struct {
		DeviceName string `json:"DeviceName"`
	}
	if err := call(ctx, endpoint, http.MethodGet, "/Sessions", token, nil, &sessions); err != nil {
		return err
	}
	for _, s := range sessions {
		if s.DeviceName == tvName {
			return nil
		}
	}
	return errors.New("Polyfin lists no session of the television")
}

// checkOIDC reads the account an identity provider signed in.
func checkOIDC(ctx context.Context, endpoint, token string) error {
	var user account
	if err := call(ctx, endpoint, http.MethodGet, "/Users/Me", token, nil, &user); err != nil {
		return err
	}
	if user.Policy.IsAdministrator || user.Policy.IsDisabled {
		return errors.New("the account the identity provider signed in is not a plain account")
	}
	return nil
}

// step records the outcome of one step of the journey.
func step(name, done, skip string, run func() error) Step {
	if skip != "" {
		return Step{Name: name, Status: Skip, Detail: skip}
	}
	if err := run(); err != nil {
		return Step{Name: name, Status: Fail, Detail: err.Error()}
	}
	return Step{Name: name, Status: Pass, Detail: done}
}

// Run walks every step of the journey and gives the result of each of them.
func Run(ctx context.Context, opts Options) []Step {
	endpoint := strings.TrimRight(opts.Endpoint, "/")
	// The journey reaches exactly the endpoints the provider accepts.
	if _, err := polyfin.NewForLogin(endpoint); err != nil {
		refused := []Step{}
		for _, name := range []string{"sign-in", "playback profile", "television playback", "OIDC sign-in"} {
			refused = append(refused, Step{Name: name, Status: Fail, Detail: err.Error()})
		}
		return refused
	}
	token, err := signIn(ctx, endpoint, opts.Name, opts.Password)
	noSession := ""
	if err != nil {
		noSession = "no session: the sign-in failed"
	}
	noItem := noSession
	if noItem == "" && opts.ItemID == "" {
		noItem = "no item named: the playback was not tried"
	}
	noToken := noSession
	if noToken == "" && opts.OIDCToken == "" {
		noToken = "no token of an identity provider was given"
	}
	return []Step{
		step("sign-in", "the synthetic account signed in and is not an administrator", "", func() error { return err }),
		step("playback profile", "the playback profile of the television is recorded", noSession, func() error { return registerProfile(ctx, endpoint, token) }),
		step("television playback", "the television plays the item and its session is listed", noItem, func() error { return play(ctx, endpoint, token, opts.ItemID) }),
		step("OIDC sign-in", "the account of the identity provider is not an administrator", noToken, func() error { return checkOIDC(ctx, endpoint, opts.OIDCToken) }),
	}
}
