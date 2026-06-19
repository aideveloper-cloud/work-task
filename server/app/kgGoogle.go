// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/calendar/v3"
	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// K-Garden Boards Google integrations.
//
// Each Google service (Calendar sync, Gmail notifications) is connected
// INDEPENDENTLY: connecting "calendar" requests only the calendar scope and
// stores its own token; connecting "gmail" requests only the gmail.send scope
// and stores its own token. This keeps integrations decoupled and makes adding
// a future connector trivial — add its id to GoogleServices and a scope to
// googleServiceScopes, then surface it in the settings menu.
//
// They all reuse the one OAuth client (FOCALBOARD_GOOGLECLIENTID/SECRET) and the
// single callback URL; the OAuth `state` carries which service is being linked.

var kgGoogleMux sync.Mutex

// GoogleServices lists the connectable services (extend to add more).
var GoogleServices = []string{"calendar", "gmail"}

func googleServiceScopes(service string) []string {
	switch service {
	case "calendar":
		return []string{calendar.CalendarScope}
	case "gmail":
		return []string{gmail.GmailSendScope}
	}
	return nil
}

func isGoogleService(service string) bool {
	for _, s := range GoogleServices {
		if s == service {
			return true
		}
	}
	return false
}

// GoogleEnabled reports whether the OAuth client credentials are configured.
func (a *App) GoogleEnabled() bool {
	return a.config.GoogleClientID != "" && a.config.GoogleClientSecret != ""
}

func (a *App) googleOAuthConfig(service string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     a.config.GoogleClientID,
		ClientSecret: a.config.GoogleClientSecret,
		RedirectURL:  a.config.GoogleRedirectURL,
		Scopes:       googleServiceScopes(service),
		Endpoint:     google.Endpoint,
	}
}

func (a *App) googleDir() string {
	dir := filepath.Join(a.config.FilesPath, "kg-google")
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

func (a *App) googleTokenPath(service string) string {
	return filepath.Join(a.googleDir(), "token_"+service+".json")
}
func (a *App) googleMapPath() string { return filepath.Join(a.googleDir(), "events.json") }

func (a *App) serviceConnected(service string) bool {
	_, err := os.Stat(a.googleTokenPath(service))
	return err == nil
}

// GoogleConnections returns, per service id, whether it is currently connected.
func (a *App) GoogleConnections() map[string]bool {
	out := map[string]bool{}
	for _, s := range GoogleServices {
		out[s] = a.serviceConnected(s)
	}
	return out
}

// GoogleAuthURL returns the consent URL for a single service (scopes limited to it).
func (a *App) GoogleAuthURL(service string) string {
	return a.googleOAuthConfig(service).AuthCodeURL(service, oauth2.AccessTypeOffline, oauth2.ApprovalForce)
}

// GoogleExchange exchanges the OAuth code and persists the token for `service`.
func (a *App) GoogleExchange(service, code string) error {
	if !isGoogleService(service) {
		return fmt.Errorf("unknown google service %q", service)
	}
	tok, err := a.googleOAuthConfig(service).Exchange(context.Background(), code)
	if err != nil {
		return err
	}
	b, err := json.Marshal(tok)
	if err != nil {
		return err
	}
	return os.WriteFile(a.googleTokenPath(service), b, 0o600)
}

// googleHTTPClient builds an OAuth2 http client for one service from its stored
// token, persisting a refreshed token when needed.
func (a *App) googleHTTPClient(ctx context.Context, service string) (*http.Client, error) {
	b, err := os.ReadFile(a.googleTokenPath(service))
	if err != nil {
		return nil, err
	}
	var tok oauth2.Token
	if err = json.Unmarshal(b, &tok); err != nil {
		return nil, err
	}
	src := a.googleOAuthConfig(service).TokenSource(ctx, &tok)
	if refreshed, rErr := src.Token(); rErr == nil {
		if nb, mErr := json.Marshal(refreshed); mErr == nil {
			_ = os.WriteFile(a.googleTokenPath(service), nb, 0o600)
		}
	}
	return oauth2.NewClient(ctx, src), nil
}

func (a *App) googleCalendarService(ctx context.Context) (*calendar.Service, error) {
	client, err := a.googleHTTPClient(ctx, "calendar")
	if err != nil {
		return nil, err
	}
	return calendar.NewService(ctx, option.WithHTTPClient(client))
}

// sendGmail sends a plain-text (UTF-8) email via the connected Gmail service.
// No-op if Gmail is not connected or there is no recipient.
func (a *App) sendGmail(to, subject, body string) error {
	if to == "" || !a.serviceConnected("gmail") {
		return nil
	}
	ctx := context.Background()
	client, err := a.googleHTTPClient(ctx, "gmail")
	if err != nil {
		return err
	}
	svc, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return err
	}
	var msg bytes.Buffer
	msg.WriteString("To: " + to + "\r\n")
	msg.WriteString("Subject: =?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?=\r\n")
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n\r\n")
	msg.WriteString(body)
	raw := base64.URLEncoding.EncodeToString(msg.Bytes())
	_, err = svc.Users.Messages.Send("me", &gmail.Message{Raw: raw}).Do()
	return err
}

func (a *App) loadGoogleEventMap() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(a.googleMapPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func (a *App) saveGoogleEventMap(m map[string]string) {
	if b, err := json.Marshal(m); err == nil {
		_ = os.WriteFile(a.googleMapPath(), b, 0o600)
	}
}

// boardDatePropertyID returns the id of the first date-type card property.
func boardDatePropertyID(board *model.Board) string {
	for _, p := range board.CardProperties {
		if t, _ := p["type"].(string); t == "date" {
			if id, ok := p["id"].(string); ok {
				return id
			}
		}
	}
	return ""
}

// syncCardToGoogle mirrors a card with a due date to Google Calendar. No-op
// unless the Calendar service is connected and the block is a card with a date.
func (a *App) syncCardToGoogle(block *model.Block, board *model.Board) {
	if block == nil || board == nil || block.Type != model.TypeCard {
		return
	}
	if !a.GoogleEnabled() || !a.serviceConnected("calendar") {
		return
	}

	datePropID := boardDatePropertyID(board)
	if datePropID == "" {
		return
	}
	props, _ := block.Fields["properties"].(map[string]interface{})
	if props == nil {
		return
	}
	rawStr, _ := props[datePropID].(string)

	kgGoogleMux.Lock()
	defer kgGoogleMux.Unlock()

	ctx := context.Background()
	svc, err := a.googleCalendarService(ctx)
	if err != nil {
		a.logger.Error("kg google: calendar service", mlog.Err(err))
		return
	}
	calID := a.config.GoogleCalendarID
	if calID == "" {
		calID = "primary"
	}
	eventMap := a.loadGoogleEventMap()
	existingID := eventMap[block.ID]

	if rawStr == "" {
		if existingID != "" {
			_ = svc.Events.Delete(calID, existingID).Do()
			delete(eventMap, block.ID)
			a.saveGoogleEventMap(eventMap)
		}
		return
	}

	var d struct {
		From int64 `json:"from"`
	}
	if err = json.Unmarshal([]byte(rawStr), &d); err != nil || d.From == 0 {
		return
	}
	date := time.UnixMilli(d.From).UTC().Format("2006-01-02")
	title := block.Title
	if title == "" {
		title = "(ไม่มีชื่อ)"
	}
	event := &calendar.Event{
		Summary:     fmt.Sprintf("[%s] %s", board.Title, title),
		Description: "ซิงค์จาก K-Garden Boards",
		Start:       &calendar.EventDateTime{Date: date},
		End:         &calendar.EventDateTime{Date: date},
	}

	if existingID != "" {
		if _, err = svc.Events.Update(calID, existingID, event).Do(); err == nil {
			return
		}
	}
	created, err := svc.Events.Insert(calID, event).Do()
	if err != nil {
		a.logger.Error("kg google: insert event", mlog.Err(err))
		return
	}
	eventMap[block.ID] = created.Id
	a.saveGoogleEventMap(eventMap)
}
