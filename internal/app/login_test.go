package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanupBrowserProfilesOnlyRemovesStaleDedicatedProfiles(t *testing.T) {
	root := t.TempDir()
	oldProfile := filepath.Join(root, "browser-profile-old")
	recentProfile := filepath.Join(root, "browser-profile-recent")
	unrelatedDir := filepath.Join(root, "exports")
	profileFile := filepath.Join(root, "browser-profile-file")
	for _, path := range []string{oldProfile, recentProfile, unrelatedDir} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(oldProfile, "Cookies"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profileFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	oldTime := time.Now().Add(-8 * 24 * time.Hour)
	recentTime := time.Now().Add(-24 * time.Hour)
	for _, path := range []string{oldProfile, unrelatedDir, profileFile} {
		if err := os.Chtimes(path, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(recentProfile, recentTime, recentTime); err != nil {
		t.Fatal(err)
	}

	cleanupBrowserProfiles(root)

	if _, err := os.Stat(oldProfile); !os.IsNotExist(err) {
		t.Fatalf("an expired login profile should be removed, stat error = %v", err)
	}
	for _, path := range []string{recentProfile, unrelatedDir, profileFile} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("cleanup removed %s: %v", filepath.Base(path), err)
		}
	}
}
