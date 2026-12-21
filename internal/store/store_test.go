package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAddRecentMovesToTopAndCaps(t *testing.T) {
	var s State
	for i := 0; i < 10; i++ {
		s.AddRecent(Recent{AccountID: string(rune('a' + i)), Role: "Dev"})
	}
	if len(s.Recents) != maxRecents {
		t.Fatalf("len = %d, want %d", len(s.Recents), maxRecents)
	}
	s.AddRecent(Recent{AccountID: "e", Role: "Dev"})
	if s.Recents[0].AccountID != "e" {
		t.Errorf("most recent should be first, got %q", s.Recents[0].AccountID)
	}
	seen := 0
	for _, r := range s.Recents {
		if r.AccountID == "e" {
			seen++
		}
	}
	if seen != 1 {
		t.Errorf("duplicate recent entries: %d", seen)
	}
}

func isolateStateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	t.Setenv("APPDATA", filepath.Join(dir, "AppData", "Roaming"))
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	stateDirPath, err := stateDir()
	if err != nil {
		t.Fatal(err)
	}
	return stateDirPath
}

func TestLoadStateRejectsUnknownKey(t *testing.T) {
	dir := isolateStateDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := []byte(`{"favorites":[],"unknownKey":true}` + "\n")
	if err := os.WriteFile(filepath.Join(dir, "state.json"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	// An older rejected copy is overwritten.
	if err := os.WriteFile(filepath.Join(dir, "state.json.rejected"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(); err == nil {
		t.Fatal("an unknown key in state.json should return an error")
	}
	got, err := os.ReadFile(filepath.Join(dir, "state.json.rejected"))
	if err != nil {
		t.Fatalf("state.json.rejected should exist: %v", err)
	}
	if string(got) != string(content) {
		t.Errorf("rejected copy = %q, want the original %q", got, content)
	}
}

func TestStateRoundTripsECR(t *testing.T) {
	dir := isolateStateDir(t)
	exp := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s := State{Active: &Active{
		AccountID: "123456789012", Role: "Developer",
		ECR: true, ECRExpiresAt: exp, ECRError: "ecr.login_failed",
	}}
	s.SetECRAccess("123456789012", "Developer", true)
	if err := SaveState(s); err != nil {
		t.Fatal(err)
	}
	_ = dir
	got, err := LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if got.Active == nil || !got.Active.ECR || !got.Active.ECRExpiresAt.Equal(exp) || got.Active.ECRError != "ecr.login_failed" {
		t.Errorf("active = %+v", got.Active)
	}
	if !got.ECRAccess["123456789012/Developer"] {
		t.Errorf("ecrAccess = %v", got.ECRAccess)
	}
}

func TestToggleFavorite(t *testing.T) {
	var s State
	s.ToggleFavorite("1")
	s.ToggleFavorite("2")
	s.ToggleFavorite("1")
	if len(s.Favorites) != 1 || s.Favorites[0] != "2" {
		t.Errorf("favorites = %v", s.Favorites)
	}
}
