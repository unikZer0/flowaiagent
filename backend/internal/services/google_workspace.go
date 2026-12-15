package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
	"github.com/google/uuid"
)

const workspaceScopes = "openid email " + googleReadScope + " " + googleWriteScope + " " + gmailFullScope + " " + calendarScope

type WorkspaceConnections struct {
	DriveID         string `json:"drive_id"`
	GmailID         string `json:"gmail_id"`
	CalendarEnabled bool   `json:"calendar_enabled"`
	WorkerID        string `json:"worker_id,omitempty"`
}

type workspaceConnectionStore interface {
	SaveGoogleWorkspace(context.Context, string, string, string, []byte, []byte, []string) (string, error)
}

func (g *GoogleOAuth) saveWorkspace(ctx context.Context, company, subject, verifiedEmail string, token googleToken) (*WorkspaceConnections, error) {
	store, ok := g.store.(workspaceConnectionStore)
	if !ok {
		return nil, ErrGoogleUnavailable
	}
	scopes := strings.Fields(token.Scope)
	if token.RefreshToken == "" || !containsGoogleScope(scopes, googleReadScope) || !containsGoogleScope(scopes, googleWriteScope) {
		return nil, ErrGoogleScope
	}
	if !containsGoogleScope(scopes, gmailFullScope) {
		return nil, ErrGmailScope
	}
	mailbox, err := g.gmailProfile(ctx, token.AccessToken)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(mailbox, verifiedEmail) {
		return nil, ErrDemoUnauthorized
	}
	namespace := uuid.NewSHA1(uuid.NameSpaceOID, []byte("flow:workspace:"+company+":"+subject))
	pair := WorkspaceConnections{
		CalendarEnabled: containsGoogleScope(scopes, calendarScope),
		DriveID:         uuid.NewSHA1(namespace, []byte("drive")).String(),
		GmailID:         uuid.NewSHA1(namespace, []byte("gmail")).String(),
	}
	driveConfig := *g
	if driveConfig.config.OutputFolderID == "" {
		previous, err := g.getCredential(ctx, company, pair.DriveID, true)
		if err == nil {
			driveConfig.config.OutputFolderID = previous.OutputFolder
		} else if !errors.Is(err, repositories.ErrConnectionNotFound) {
			return nil, err
		}
	}
	output, err := driveConfig.prepareFolders(ctx, token.AccessToken, "")
	if err != nil {
		return nil, err
	}
	drive, err := g.sealWorkspaceCredential(company, pair.DriveID, googleCredential{
		RefreshToken: token.RefreshToken, OutputFolder: output, DriveAccess: googleAllDriveAccess, SharedGrant: true, CalendarGrant: pair.CalendarEnabled,
	})
	if err != nil {
		return nil, err
	}
	gmail, err := g.sealWorkspaceCredential(company, pair.GmailID, gmailCredential{RefreshToken: token.RefreshToken, Mailbox: mailbox})
	if err != nil {
		return nil, err
	}
	grants := []string{searchDriveFiles, readDriveFile, createGoogleDocument, models.SearchGmailMessages, models.ReadGmailMessage}
	if pair.CalendarEnabled {
		grants = append(grants, models.CreateCalendarEvent)
	}
	pair.WorkerID, err = store.SaveGoogleWorkspace(ctx, company, pair.DriveID, pair.GmailID, drive, gmail, grants)
	if err != nil {
		return nil, err
	}
	return &pair, nil
}

func (g *GoogleOAuth) sealWorkspaceCredential(company, id string, credential any) ([]byte, error) {
	raw, err := json.Marshal(credential)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	return g.cipher.Seal(nil, nil, raw, googleAAD(company, id)), nil
}
