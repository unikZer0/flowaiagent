package services

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"flow-ai-workforce/backend/internal/repositories"

	"github.com/google/uuid"
	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

var (
	ErrConnectionInput       = errors.New("provide a supported model API key and a label of 1–200 characters")
	ErrConnectionUnavailable = errors.New("The model provider could not verify the connection")
)

type Connection struct {
	ID           string   `json:"id"`
	Provider     string   `json:"provider"`
	Label        string   `json:"label"`
	Status       string   `json:"status"`
	Capabilities []string `json:"capabilities"`
}

type DemoConnectionStore interface {
	ConnectionProvider(context.Context, string, string) (string, error)
	ConnectedModelCredential(context.Context, string, string) ([]byte, error)
	Create(context.Context, string, string, string, string, []byte, []byte, ...string) (repositories.DemoConnection, error)
	List(context.Context, string, int, int) ([]repositories.DemoConnection, int, error)
	Credential(context.Context, string, string) ([]byte, error)
	RecordTest(context.Context, string, string, string) (repositories.DemoConnection, error)
	Revoke(context.Context, string, string) error
}

type DemoConnections struct {
	store       DemoConnectionStore
	credentials cipher.AEAD
	requestKey  []byte
	checkModel  func(context.Context, string) (bool, error)
}

func NewDemoConnections(store DemoConnectionStore, key []byte, model string) (*DemoConnections, error) {
	if len(key) != 32 || strings.TrimSpace(model) == "" {
		return nil, errors.New("connections require a 32-byte key and a Gemini model")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	sealer, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	requestKey, err := hkdf.Key(sha256.New, key, nil, "flow:connection-request-digest", 32)
	if err != nil {
		return nil, err
	}
	return &DemoConnections{store, sealer, requestKey, func(ctx context.Context, key string) (bool, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		client, err := genai.NewClient(ctx, &genai.ClientConfig{Backend: genai.BackendGeminiAPI, APIKey: key})
		if err != nil {
			return false, ErrConnectionUnavailable
		}
		result, err := client.Models.GenerateContent(ctx, model,
			[]*genai.Content{genai.NewContentFromText("Reply with OK.", genai.RoleUser)},
			&genai.GenerateContentConfig{MaxOutputTokens: 64})
		if err == nil && result != nil && len(result.Candidates) > 0 {
			return true, nil
		}
		var providerError genai.APIError
		if errors.As(err, &providerError) {
			if providerError.Code == 401 || providerError.Code == 403 || providerError.Code == 404 {
				return false, nil
			}
			for _, detail := range providerError.Details {
				if detail["reason"] == "API_KEY_INVALID" {
					return false, nil
				}
			}
		}
		return false, ErrConnectionUnavailable
	}}, nil
}

func (s *DemoConnections) Create(ctx context.Context, company, requestKey, provider, label, key string) (Connection, error) {
	label = strings.TrimSpace(label)
	if (provider != "gemini" && provider != "openai") || label == "" || utf8.RuneCountInString(label) > 200 ||
		key == "" || len(key) > 4096 || key != strings.TrimSpace(key) {
		return Connection{}, ErrConnectionInput
	}
	payload, err := json.Marshal([2]string{label, key})
	if err != nil {
		return Connection{}, err
	}
	digest := hmac.New(sha256.New, s.requestKey)
	digest.Write(payload)
	id := uuid.NewString()
	credential := s.credentials.Seal(nil, nil, []byte(key), []byte(company+":"+id))
	entry, err := s.store.Create(ctx, company, id, label, requestKey, credential, digest.Sum(nil), provider)
	return connectionMetadata(entry), err
}

func (s *DemoConnections) List(ctx context.Context, company string, page, limit int) ([]Connection, int, error) {
	entries, total, err := s.store.List(ctx, company, limit, (page-1)*limit)
	result := make([]Connection, 0, len(entries))
	for _, entry := range entries {
		result = append(result, connectionMetadata(entry))
	}
	return result, total, err
}

func (s *DemoConnections) Test(ctx context.Context, company, id string) (Connection, error) {
	credential, err := s.store.Credential(ctx, company, id)
	if err != nil {
		return Connection{}, err
	}
	key, err := s.credentials.Open(nil, nil, credential, []byte(company+":"+id))
	if err != nil {
		return Connection{}, err
	}
	defer clear(key)
	provider, err := s.store.ConnectionProvider(ctx, company, id)
	if err != nil {
		return Connection{}, err
	}
	var valid bool
	if provider == "openai" {
		testCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_, callErr := newOpenAIModel(string(key)).complete(testCtx, &model.LLMRequest{
			Contents: []*genai.Content{genai.NewContentFromText("Reply with OK.", genai.RoleUser)},
			Config:   &genai.GenerateContentConfig{MaxOutputTokens: 64},
		})
		valid = callErr == nil
		if callErr != nil {
			code := modelHTTPStatus(callErr)
			if code != 401 && code != 403 && code != 404 {
				return Connection{}, ErrConnectionUnavailable
			}
		}
	} else {
		valid, err = s.checkModel(ctx, string(key))
	}
	if err != nil {
		return Connection{}, err
	}
	status := "invalid"
	if valid {
		status = "connected"
	}
	entry, err := s.store.RecordTest(ctx, company, id, status)
	return connectionMetadata(entry), err
}

func (s *DemoConnections) Revoke(ctx context.Context, company, id string) error {
	return s.store.Revoke(ctx, company, id)
}

func (s *DemoConnections) runtimeKey(ctx context.Context, company, id string) ([]byte, error) {
	credential, err := s.store.ConnectedModelCredential(ctx, company, id)
	if err != nil {
		return nil, err
	}
	return s.credentials.Open(nil, nil, credential, []byte(company+":"+id))
}

func connectionMetadata(entry repositories.DemoConnection) Connection {
	provider := entry.Provider
	if provider == "" {
		provider = "gemini"
	}
	capabilities := []string{}
	if entry.Status == "connected" {
		if provider == "google" {
			capabilities = append(capabilities, "drive.search", "drive.read", "docs.create", "docs.prepare_update")
		} else if provider == "line" {
			capabilities = append(capabilities, "line.message")
		} else if provider == "gmail" {
			capabilities = append(capabilities, "gmail.read", "gmail.write")
		} else {
			capabilities = append(capabilities, "model")
		}
	}
	return Connection{entry.ID, provider, entry.Label, entry.Status, capabilities}
}
