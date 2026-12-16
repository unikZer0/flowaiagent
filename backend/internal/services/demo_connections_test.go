package services

import (
	"bytes"
	"context"
	"testing"

	"flow-ai-workforce/backend/internal/repositories"
)

type connectionStoreFixture struct {
	DemoConnectionStore
	entry      repositories.DemoConnection
	credential []byte
}

func (s *connectionStoreFixture) Create(_ context.Context, _, id, label, _ string, credential, _ []byte, _ ...string) (repositories.DemoConnection, error) {
	s.entry = repositories.DemoConnection{ID: id, Label: label, Status: "pending"}
	s.credential = credential
	return s.entry, nil
}

func (s *connectionStoreFixture) ConnectionProvider(context.Context, string, string) (string, error) {
	return "gemini", nil
}

func (s *connectionStoreFixture) Credential(context.Context, string, string) ([]byte, error) {
	return s.credential, nil
}

func (s *connectionStoreFixture) RecordTest(_ context.Context, _, _, status string) (repositories.DemoConnection, error) {
	s.entry.Status = status
	return s.entry, nil
}

func TestDemoConnectionProtectsCredential(t *testing.T) {
	store := &connectionStoreFixture{}
	connections, err := NewDemoConnections(store, bytes.Repeat([]byte{42}, 32), "fixture-model")
	if err != nil {
		t.Fatal(err)
	}
	const key = "synthetic-provider-key"
	pending, err := connections.Create(t.Context(), "first-company", "request", "gemini", "Fixture", key)
	if err != nil || pending.Status != "pending" || bytes.Contains(store.credential, []byte(key)) {
		t.Fatalf("create did not persist a pending encrypted credential: %v", err)
	}
	calls := 0
	connections.checkModel = func(_ context.Context, value string) (bool, error) {
		calls++
		return value == key, nil
	}
	if _, err := connections.Test(t.Context(), "second-company", pending.ID); err == nil || calls != 0 {
		t.Fatal("a credential from another company reached the provider")
	}
	connected, err := connections.Test(t.Context(), "first-company", pending.ID)
	if err != nil || connected.Status != "connected" || calls != 1 {
		t.Fatalf("valid connection did not reach connected status: %v", err)
	}
}
