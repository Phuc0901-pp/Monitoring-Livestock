package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaxFileLines(t *testing.T) {
	const maxLines = 800
	root := filepath.Join("..", "..")
	exts := map[string]bool{
		".go":   true,
		".js":   true,
		".css":  true,
		".html": true,
		".sql":  true,
	}

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "bin" || name == "data" || name == "caddy_data" || name == "caddy_config" {
				return filepath.SkipDir
			}
			return nil
		}
		if !exts[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		lines := bytes.Count(raw, []byte{'\n'})
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			lines++
		}
		if lines >= maxLines {
			rel, _ := filepath.Rel(root, p)
			t.Errorf("file %s has %d lines (must be strictly < %d lines)", rel, lines, maxLines)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}
