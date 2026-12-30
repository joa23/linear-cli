package linear

import (
	"testing"
)

func TestResolvedUserStruct(t *testing.T) {
	// Test that ResolvedUser struct works correctly
	t.Run("human user", func(t *testing.T) {
		user := &ResolvedUser{
			ID:            "uuid-123",
			IsApplication: false,
		}
		if user.ID != "uuid-123" {
			t.Errorf("ID = %q, want %q", user.ID, "uuid-123")
		}
		if user.IsApplication {
			t.Error("IsApplication should be false for human user")
		}
	})

	t.Run("OAuth application", func(t *testing.T) {
		user := &ResolvedUser{
			ID:            "app-uuid-456",
			IsApplication: true,
		}
		if user.ID != "app-uuid-456" {
			t.Errorf("ID = %q, want %q", user.ID, "app-uuid-456")
		}
		if !user.IsApplication {
			t.Error("IsApplication should be true for OAuth application")
		}
	})
}
