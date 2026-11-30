package ai

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestConnectionKeyLifecycle(t *testing.T) {
	t.Setenv("XYGO_AI_CONFIG_FILE", filepath.Join(t.TempDir(), "connection.json"))
	ctx := context.Background()
	if _, err := loadConfig(ctx); err == nil {
		t.Fatal("new installation must be disabled")
	}
	settings := Settings{Enabled: true, BaseURL: "https://one.example/v1", Model: "example", TimeoutSeconds: 30}
	if err := SaveConnection(settings, "test-secret", false); err != nil {
		t.Fatal(err)
	}
	info, err := Connection()
	if err != nil || !info.HasAPIKey {
		t.Fatalf("config: %v %v", info, err)
	}
	public, err := json.Marshal(info)
	if err != nil || strings.Contains(string(public), "test-secret") {
		t.Fatal("public config exposed key")
	}
	settings.Model = "other"
	if err := SaveConnection(settings, "", false); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadConfig(ctx)
	if err != nil || loaded.APIKey != "test-secret" || loaded.Model != "other" {
		t.Fatal("saved key or model not preserved")
	}
	settings.BaseURL = "https://two.example/v1"
	if err := SaveConnection(settings, "", false); err == nil {
		t.Fatal("sent old key to a new destination")
	}
	if err := SaveConnection(settings, "", true); err != nil {
		t.Fatal(err)
	}
	info, err = Connection()
	if err != nil || info.HasAPIKey {
		t.Fatal("clear did not persist")
	}
}

func TestInvalidConnectionDestinations(t *testing.T) {
	for _, destination := range []string{"http://untrusted.example", "https://u:p@example.com", "file:///foo", "https://example.com/?key=value"} {
		s := Settings{BaseURL: destination, TimeoutSeconds: 30}
		if validateSettings(s) == nil {
			t.Errorf("accepted invalid endpoint %q", destination)
		}
	}
}
