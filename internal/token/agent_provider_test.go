package token

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAgentProvider(t *testing.T) {
	valid := &TokenData{AccessToken: "stored", ExpiresAt: time.Now().Add(24 * time.Hour)}
	expiring := &TokenData{AccessToken: "stored", ExpiresAt: time.Now().Add(time.Minute)}
	expired := &TokenData{AccessToken: "stored", ExpiresAt: time.Now().Add(-time.Minute)}

	tests := []struct {
		name     string
		stored   *TokenData
		fetchErr error
		call     func(*AgentProvider) (string, error)
		want     string
		wantErr  bool
		fetches  int
	}{
		{"uses a valid stored token", valid, nil, (*AgentProvider).GetToken, "stored", false, 0},
		{"gets the first token", nil, nil, (*AgentProvider).GetToken, "fresh", false, 1},
		{"renews an expired token", expired, nil, (*AgentProvider).GetToken, "fresh", false, 1},
		{"renews before expiry", expiring, nil, (*AgentProvider).GetToken, "fresh", false, 1},
		{"keeps a working token when renewal fails", expiring, errors.New("offline"), (*AgentProvider).GetToken, "stored", false, 1},
		{"fails when expired and renewal fails", expired, errors.New("offline"), (*AgentProvider).GetToken, "", true, 1},
		{"renews a refused token", valid, nil, func(p *AgentProvider) (string, error) { return p.RefreshIfNeeded("stored") }, "fresh", false, 1},
		{"uses a token that another session renewed", valid, nil, func(p *AgentProvider) (string, error) { return p.RefreshIfNeeded("older") }, "stored", false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := NewStorage(filepath.Join(t.TempDir(), "agents", "builder", "token"))
			if tt.stored != nil {
				if err := storage.SaveTokenData(tt.stored); err != nil {
					t.Fatal(err)
				}
			}
			fetches := 0
			provider := NewAgentProvider(storage, func() (*TokenData, error) {
				fetches++
				if tt.fetchErr != nil {
					return nil, tt.fetchErr
				}
				return &TokenData{AccessToken: "fresh", ExpiresAt: time.Now().Add(720 * time.Hour)}, nil
			})
			got, err := tt.call(provider)
			if (err != nil) != tt.wantErr || got != tt.want || fetches != tt.fetches {
				t.Fatalf("got %q, %v after %d fetches; want %q, error=%v, %d fetches", got, err, fetches, tt.want, tt.wantErr, tt.fetches)
			}
			if got == "fresh" {
				saved, err := storage.LoadTokenData()
				if err != nil || saved.AccessToken != "fresh" || saved.AuthMode != "agent" {
					t.Errorf("new token was not saved: %+v, %v", saved, err)
				}
			}
		})
	}
}

func TestSaveTokenData_LeavesNoTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	for i := 0; i < 2; i++ {
		if err := NewStorage(path).SaveTokenData(&TokenData{AccessToken: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(dir)
	info, _ := os.Stat(path)
	if len(entries) != 1 || info.Mode().Perm() != 0600 {
		t.Errorf("entries = %v, mode = %v", entries, info.Mode().Perm())
	}
}
