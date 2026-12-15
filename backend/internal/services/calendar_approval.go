package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

const calendarScope = "https://www.googleapis.com/auth/calendar.events.owned"
const calendarEvents = "https://www.googleapis.com/calendar/v3/calendars/primary/events"

var errCalendarInput = errors.New("provide a title, start and end with their offsets, an IANA timezone, and explicit guest email addresses if invited")
var errCalendarConsent = errors.New("sign in with Google again and allow Calendar access")

type calendarProposal struct {
	Event        models.CalendarEvent
	DriveID      string
	AgentVersion int64
}

func validateCalendarEvent(event models.CalendarEvent) error {
	if strings.TrimSpace(event.Title) == "" || len(event.Title) > 240 || strings.ContainsFunc(event.Title, unicode.IsControl) ||
		len(event.Guests) > 10 || len(event.Timezone) > 100 || event.Timezone == "" || event.Timezone == "Local" {
		return errCalendarInput
	}
	location, err := time.LoadLocation(event.Timezone)
	if err != nil {
		return errCalendarInput
	}
	start, err := time.Parse(time.RFC3339, event.Start)
	if err != nil {
		return errCalendarInput
	}
	end, err := time.Parse(time.RFC3339, event.End)
	if err != nil || !start.Before(end) {
		return errCalendarInput
	}
	for _, instant := range []time.Time{start, end} {
		_, offset := instant.Zone()
		_, localOffset := instant.In(location).Zone()
		if offset != localOffset {
			return errCalendarInput
		}
	}
	seen := map[string]bool{}
	for _, guest := range event.Guests {
		address, err := mail.ParseAddress(guest)
		key := strings.ToLower(guest)
		if err != nil || address.Address != guest || len(guest) > 254 || seen[key] {
			return errCalendarInput
		}
		seen[key] = true
	}
	return nil
}

func (g *GoogleOAuth) calendarTool(company, connection string, propose func(string, models.CalendarEvent) error) (tool.Tool, error) {
	return functiontool.New(functiontool.Config{Name: models.CreateCalendarEvent, Description: "Prepare a Calendar event for approval. Supply start and end as RFC3339 strings with offsets, an IANA timezone, and an array of explicit guest email addresses (empty for no guests)."},
		func(ctx agent.Context, event models.CalendarEvent) (map[string]string, error) {
			if err := validateCalendarEvent(event); err != nil {
				return map[string]string{"error": err.Error()}, nil
			}
			credential, err := g.getCredential(ctx, company, connection, true)
			if err != nil || !credential.SharedGrant || !credential.CalendarGrant {
				return map[string]string{"error": errCalendarConsent.Error()}, nil
			}
			if err := propose(connection, event); err != nil {
				return map[string]string{"error": "Only one proposal is allowed per message."}, nil
			}
			return map[string]string{"status": "awaiting_human_approval"}, nil
		})
}

func (t GoogleTools) calendarToken(ctx context.Context) (string, error) {
	credential, err := t.oauth.getCredential(ctx, t.company, t.connection, true)
	if err != nil {
		return "", err
	}
	if !credential.SharedGrant || !credential.CalendarGrant {
		return "", errCalendarConsent
	}
	token, err := t.oauth.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {credential.RefreshToken}})
	if err != nil {
		return "", err
	}
	if token.Scope != "" && !containsGoogleScope(strings.Fields(token.Scope), calendarScope) {
		return "", errCalendarConsent
	}
	return token.AccessToken, nil
}

func (s *DemoChat) calendarPreview(ctx context.Context, approval models.GmailApproval) (models.CalendarEvent, error) {
	var event models.CalendarEvent
	raw, err := s.approvalPayload(ctx, approval)
	if err != nil {
		return event, err
	}
	defer clear(raw)
	if json.Unmarshal(raw, &event) != nil || validateCalendarEvent(event) != nil {
		return models.CalendarEvent{}, repositories.ErrApprovalUnavailable
	}
	return event, nil
}

type calendarDateTime struct {
	DateTime time.Time `json:"dateTime"`
	Timezone string    `json:"timeZone"`
}
type calendarAttendee struct {
	Email string `json:"email"`
}
type calendarResource struct {
	ID        string             `json:"id"`
	Summary   string             `json:"summary"`
	Start     calendarDateTime   `json:"start"`
	End       calendarDateTime   `json:"end"`
	Attendees []calendarAttendee `json:"attendees,omitempty"`
	Link      string             `json:"htmlLink,omitempty"`
	Status    string             `json:"status,omitempty"`
}

func (s *DemoChat) createApprovedCalendarEvent(ctx context.Context, item repositories.ClaimedExecution, approval models.GmailApproval) (string, bool, error) {
	if _, err := s.auth.activeMember(ctx, item.MemberID, true); err != nil {
		return "", false, err
	}
	if err := s.engine.checkLineAccess(ctx, item); err != nil {
		return "", false, err
	}
	event, err := s.calendarPreview(ctx, approval)
	if err != nil {
		return "", false, err
	}
	g := s.engine.google
	token, err := g.Tools(item.CompanyID, approval.DriveID).calendarToken(ctx)
	if err != nil {
		return "", false, err
	}
	start, _ := time.Parse(time.RFC3339, event.Start)
	end, _ := time.Parse(time.RFC3339, event.End)
	body := calendarResource{ID: strings.ReplaceAll(item.ID, "-", ""), Summary: event.Title,
		Start: calendarDateTime{start, event.Timezone}, End: calendarDateTime{end, event.Timezone}}
	for _, guest := range event.Guests {
		body.Attendees = append(body.Attendees, calendarAttendee{Email: guest})
	}
	if err := s.store.ConsumeGmailApproval(ctx, approval); err != nil {
		return "", false, err
	}

	// Google sends invitations only to the recipients in the approved payload.
	writeErr := g.googleJSON(ctx, http.MethodPost, calendarEvents+"?sendUpdates=all", token, body, nil)
	var provider googleHTTPError
	if errors.As(writeErr, &provider) && (provider.status == 400 || provider.status == 401 || provider.status == 403 || provider.status == 404) {
		return "", false, writeErr
	}
	var verified calendarResource
	if err := g.googleJSON(ctx, http.MethodGet, calendarEvents+"/"+body.ID, token, nil, &verified); err != nil {
		if writeErr != nil {
			return "", true, writeErr
		}
		return "", true, err
	}
	guests := make([]string, 0, len(verified.Attendees))
	for _, guest := range verified.Attendees {
		guests = append(guests, strings.ToLower(guest.Email))
	}
	expected := make([]string, 0, len(event.Guests))
	for _, guest := range event.Guests {
		expected = append(expected, strings.ToLower(guest))
	}
	slices.Sort(guests)
	slices.Sort(expected)
	link, err := url.Parse(verified.Link)
	if err != nil || link.Scheme != "https" || !(link.Host == "calendar.google.com" || (link.Host == "www.google.com" && strings.HasPrefix(link.Path, "/calendar/"))) || link.User != nil ||
		verified.Status == "cancelled" || verified.ID != body.ID || verified.Summary != body.Summary ||
		!verified.Start.DateTime.Equal(start) || !verified.End.DateTime.Equal(end) || !slices.Equal(guests, expected) {
		return "", true, ErrGoogleVerify
	}
	return link.String(), true, nil
}
