package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := "# comment\n\nTEST_DOTENV_PLAIN=alpha=beta\r\nTEST_DOTENV_QUOTED=\"hello world\"\nTEST_DOTENV_SINGLE='single'\nTEST_DOTENV_EMPTY=\nTEST_DOTENV_PRESET=from_file\nINVALID_LINE\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp env: %v", err)
	}

	t.Setenv("TEST_DOTENV_PLAIN", "")
	_ = os.Unsetenv("TEST_DOTENV_PLAIN")
	t.Setenv("TEST_DOTENV_QUOTED", "")
	_ = os.Unsetenv("TEST_DOTENV_QUOTED")
	t.Setenv("TEST_DOTENV_SINGLE", "")
	_ = os.Unsetenv("TEST_DOTENV_SINGLE")
	t.Setenv("TEST_DOTENV_EMPTY", "")
	_ = os.Unsetenv("TEST_DOTENV_EMPTY")
	t.Setenv("TEST_DOTENV_PRESET", "from_shell")

	loadDotEnv(envPath)
	// Missing file should be ignored cleanly without error.
	loadDotEnv(filepath.Join(dir, "missing.env"))

	if got := os.Getenv("TEST_DOTENV_PLAIN"); got != "alpha=beta" {
		t.Fatalf("TEST_DOTENV_PLAIN = %q, want %q", got, "alpha=beta")
	}
	if got := os.Getenv("TEST_DOTENV_QUOTED"); got != "hello world" {
		t.Fatalf("TEST_DOTENV_QUOTED = %q, want %q", got, "hello world")
	}
	if got := os.Getenv("TEST_DOTENV_SINGLE"); got != "single" {
		t.Fatalf("TEST_DOTENV_SINGLE = %q, want %q", got, "single")
	}
	if got, ok := os.LookupEnv("TEST_DOTENV_EMPTY"); !ok || got != "" {
		t.Fatalf("TEST_DOTENV_EMPTY = (%q, %v), want (\"\", true)", got, ok)
	}
	if got := os.Getenv("TEST_DOTENV_PRESET"); got != "from_shell" {
		t.Fatalf("TEST_DOTENV_PRESET = %q, want %q (preset env should not be overridden)", got, "from_shell")
	}
}
