package services

import (
	"errors"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

type ToolCapability struct {
	ID               string `json:"id"`
	Description      string `json:"description"`
	Provider         string `json:"provider"`
	ActionType       string `json:"action_type"`
	ApprovalRequired bool   `json:"approval_required"`
}

const (
	searchDriveFiles     = "search_drive_files"
	readDriveFile        = "read_drive_file"
	createGoogleDocument = "create_google_document"
	prepareGoogleUpdate  = "prepare_google_update"
)

var googleCapabilities = []ToolCapability{
	{searchDriveFiles, "Find documents within the configured Google Drive read scope.", "google", "read", false},
	{readDriveFile, "Read a Google Doc or plain text file within the configured read scope.", "google", "read", false},
	{createGoogleDocument, "Create and verify a new report in the Google Drive output folder.", "google", "write", false},
	{prepareGoogleUpdate, "Prepare an exact replacement against a specific Google Docs revision.", "google", "internal", false},
}

func googleCapability(id string) (ToolCapability, bool) {
	for _, capability := range googleCapabilities {
		if capability.ID == id {
			return capability, true
		}
	}
	return ToolCapability{}, false
}

// NativeTools registers only the Google capabilities granted by the server for this run.
func (t GoogleTools) NativeTools(granted []string) ([]tool.Tool, error) {
	result := make([]tool.Tool, 0, len(granted))
	for _, id := range granted {
		entry, err := t.nativeTool(id)
		if err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, nil
}

func (t GoogleTools) nativeTool(id string) (tool.Tool, error) {
	capability, ok := googleCapability(id)
	if !ok {
		return nil, ErrAgentGrants
	}
	config := functiontool.Config{Name: id, Description: capability.Description}
	type fileInput struct {
		FileID string `json:"file_id"`
	}
	switch id {
	case searchDriveFiles:
		type input struct {
			Name string `json:"name"`
		}
		type output struct {
			Files []GoogleFileResult `json:"files"`
		}
		return functiontool.New(config, func(ctx agent.Context, input input) (output, error) {
			files, err := t.Search(ctx, input.Name)
			return output{files}, googleToolError(err)
		})
	case readDriveFile:
		type output struct {
			Text string `json:"text"`
		}
		return functiontool.New(config, func(ctx agent.Context, input fileInput) (output, error) {
			text, err := t.Read(ctx, input.FileID)
			return output{text}, googleToolError(err)
		})
	case createGoogleDocument:
		type input struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		}
		return functiontool.New(config, func(ctx agent.Context, input input) (GoogleReport, error) {
			result, err := t.CreateDocument(ctx, input.Title, input.Text)
			return result, googleToolError(err)
		})
	case prepareGoogleUpdate:
		type input struct {
			FileID      string `json:"file_id"`
			ExactText   string `json:"exact_text"`
			Replacement string `json:"replacement"`
		}
		return functiontool.New(config, func(ctx agent.Context, input input) (GoogleEditProposal, error) {
			result, err := t.PrepareUpdate(ctx, input.FileID, input.ExactText, input.Replacement)
			return result, googleToolError(err)
		})
	default:
		return nil, ErrAgentGrants
	}
}

func googleToolError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrGoogleFile), errors.Is(err, ErrGoogleSize), errors.Is(err, ErrGoogleInput),
		errors.Is(err, ErrGoogleEdit), errors.Is(err, ErrGoogleFolder), errors.Is(err, ErrGoogleVerify),
		errors.Is(err, ErrGoogleSearchIncomplete), errors.Is(err, ErrGoogleDocsDisabled):
		return err
	default:
		return ErrGoogleUnavailable
	}
}
