package policy

import (
	"os"
	"path/filepath"
	"testing"
)

func writePolicy(t *testing.T, root, name, version, displayName string) {
	t.Helper()
	dir := filepath.Join(root, name, version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create policy directory: %v", err)
	}
	metadata := `{"name":"` + name + `","displayName":"` + displayName + `","version":"` + version + `","provider":"Test","categories":["Test"],"description":"test policy"}`
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), []byte(metadata), 0o644); err != nil {
		t.Fatalf("write metadata: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "policy-definition.yaml"), []byte("name: "+name+"\nversion: "+version+"\n"), 0o644); err != nil {
		t.Fatalf("write definition: %v", err)
	}
}

func TestListDiscoversPoliciesAndMarksLatestVersion(t *testing.T) {
	root := t.TempDir()
	writePolicy(t, root, "alpha", "1.9", "Alpha 1.9")
	writePolicy(t, root, "alpha", "1.10", "Alpha 1.10")
	writePolicy(t, root, "beta_policy", "2.0", "Beta")

	repo := NewFilesystemRepository(root)
	got, err := repo.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("List() returned %d policies, want 3", len(got))
	}

	if got[0].Name != "alpha" || got[0].Version != "1.10" || !got[0].IsLatest {
		t.Errorf("first item = %#v, want alpha 1.10 marked latest", got[0])
	}
	if got[1].Name != "alpha" || got[1].Version != "1.9" || got[1].IsLatest {
		t.Errorf("second item = %#v, want alpha 1.9 not latest", got[1])
	}
	if got[2].Name != "beta_policy" || !got[2].IsLatest {
		t.Errorf("third item = %#v, want beta_policy marked latest", got[2])
	}
}

func TestGetReturnsMetadataWithLatestFlag(t *testing.T) {
	root := t.TempDir()
	writePolicy(t, root, "alpha", "1.0", "Alpha 1.0")
	writePolicy(t, root, "alpha", "1.1", "Alpha 1.1")

	repo := NewFilesystemRepository(root)
	got, err := repo.Get("alpha", "1.0")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.IsLatest {
		t.Fatal("Get(alpha, 1.0).IsLatest = true, want false")
	}

	got, err = repo.Get("alpha", "1.1")
	if err != nil {
		t.Fatalf("Get() latest error = %v", err)
	}
	if !got.IsLatest {
		t.Fatal("Get(alpha, 1.1).IsLatest = false, want true")
	}
}

func TestGetDefinitionReturnsExactContents(t *testing.T) {
	root := t.TempDir()
	writePolicy(t, root, "alpha", "1.0", "Alpha")

	got, err := NewFilesystemRepository(root).GetDefinition("alpha", "1.0")
	if err != nil {
		t.Fatalf("GetDefinition() error = %v", err)
	}
	want := "name: alpha\nversion: 1.0\n"
	if string(got) != want {
		t.Fatalf("GetDefinition() = %q, want %q", got, want)
	}
}

func TestGetRejectsInvalidPathSegments(t *testing.T) {
	repo := NewFilesystemRepository(t.TempDir())
	for _, tc := range []struct{ name, version string }{
		{"../outside", "1.0"},
		{"alpha", "../../etc"},
		{"alpha", "1.0.0"},
	} {
		if _, err := repo.Get(tc.name, tc.version); err == nil {
			t.Errorf("Get(%q, %q) succeeded; want error", tc.name, tc.version)
		}
		if _, err := repo.GetDefinition(tc.name, tc.version); err == nil {
			t.Errorf("GetDefinition(%q, %q) succeeded; want error", tc.name, tc.version)
		}
	}
}

func TestListReturnsEmptyWhenRootDoesNotExist(t *testing.T) {
	repo := NewFilesystemRepository(filepath.Join(t.TempDir(), "missing"))
	got, err := repo.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("List() = %#v, want non-nil empty slice", got)
	}
}
