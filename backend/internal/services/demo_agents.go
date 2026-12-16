package services

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"flow-ai-workforce/backend/internal/models"

	"github.com/google/uuid"
)

var (
	ErrAgentInput  = errors.New("provide a valid name, instructions, and model connection ID")
	ErrAgentModel  = errors.New("select the model configured for the selected provider")
	ErrAgentGrants = errors.New("select available tools and a connected account for each tool provider")
)

type DemoAgentStore interface {
	Create(context.Context, string, string, []byte, models.AgentInput, int) (models.Agent, error)
	Get(context.Context, string, string) (models.Agent, error)
	List(context.Context, string, int, int) ([]models.Agent, int, error)
	Update(context.Context, string, string, int64, models.AgentInput) (models.Agent, error)
	Activate(context.Context, string, string, int64, bool, string) (models.Agent, error)
	HasToolConnection(context.Context, string, string) (bool, error)
}

type DemoAgents struct {
	store         DemoAgentStore
	model         string
	quota         int
	googleEnabled bool
}

func NewDemoAgents(store DemoAgentStore, model string, quota int, googleEnabled bool) *DemoAgents {
	return &DemoAgents{store: store, model: model, quota: quota, googleEnabled: googleEnabled}
}

func (s *DemoAgents) validate(input *models.AgentInput) error {
	input.Name = strings.TrimSpace(input.Name)
	input.Instructions = strings.TrimSpace(input.Instructions)
	id, err := uuid.Parse(input.ModelConnectionID)
	if err != nil || len(input.ModelConnectionID) != 36 || input.Name == "" || input.Instructions == "" ||
		utf8.RuneCountInString(input.Name) > 200 || utf8.RuneCountInString(input.Instructions) > 20000 ||
		strings.ContainsRune(input.Name, 0) || strings.ContainsRune(input.Instructions, 0) {
		return ErrAgentInput
	}
	input.ModelConnectionID = id.String()
	if input.Model != s.model && input.Model != openAIModelName {
		return ErrAgentModel
	}
	if input.ToolIDs == nil || input.ConnectionIDs == nil || len(input.ConnectionIDs) > 2 ||
		(len(input.ToolIDs) > 0 && len(input.ConnectionIDs) == 0) ||
		(!s.googleEnabled && (len(input.ToolIDs) > 0 || len(input.ConnectionIDs) > 0)) {
		return ErrAgentGrants
	}
	for i, id := range input.ConnectionIDs {
		connection, err := uuid.Parse(id)
		if err != nil || len(id) != 36 {
			return ErrAgentGrants
		}
		input.ConnectionIDs[i] = connection.String()
	}
	seen := make(map[string]bool, len(input.ToolIDs))
	for _, tool := range input.ToolIDs {
		_, googleTool := googleCapability(tool)
		if (!googleTool && !models.IsGmailTool(tool)) || seen[tool] {
			return ErrAgentGrants
		}
		seen[tool] = true
	}
	return nil
}

func (s *DemoAgents) Tools(ctx context.Context, company string) ([]ToolCapability, error) {
	if !s.googleEnabled {
		return []ToolCapability{}, nil
	}
	available := []ToolCapability{}
	for _, entry := range []struct {
		provider string
		tools    []ToolCapability
	}{{"google", googleCapabilities}, {"gmail", gmailCapabilities}} {
		connected, err := s.store.HasToolConnection(ctx, company, entry.provider)
		if err != nil {
			return nil, err
		}
		if connected {
			if entry.provider == "gmail" {
				drive, err := s.store.HasToolConnection(ctx, company, "google")
				if err != nil {
					return nil, err
				}
				if !drive {
					available = append(available, entry.tools[:2]...)
					continue
				}
			}
			available = append(available, entry.tools...)
		}
	}
	return available, nil
}

func (s *DemoAgents) Create(ctx context.Context, company, key string, input models.AgentInput) (models.Agent, error) {
	if err := s.validate(&input); err != nil {
		return models.Agent{}, err
	}
	data, err := json.Marshal(input)
	if err != nil {
		return models.Agent{}, err
	}
	digest := sha256.Sum256(data)
	return s.store.Create(ctx, company, key, digest[:], input, s.quota)
}

func (s *DemoAgents) Update(ctx context.Context, company, id string, version int64, input models.AgentInput) (models.Agent, error) {
	if err := s.validate(&input); err != nil {
		return models.Agent{}, err
	}
	return s.store.Update(ctx, company, id, version, input)
}

func (s *DemoAgents) Activate(ctx context.Context, company, id string, version int64, active bool) (models.Agent, error) {
	return s.store.Activate(ctx, company, id, version, active, s.model)
}

func (s *DemoAgents) Get(ctx context.Context, company, id string) (models.Agent, error) {
	return s.store.Get(ctx, company, id)
}

func (s *DemoAgents) List(ctx context.Context, company string, page, limit int) ([]models.Agent, int, error) {
	return s.store.List(ctx, company, limit, (page-1)*limit)
}
