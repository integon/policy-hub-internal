package policy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var safeSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type policyKey struct {
	name    string
	version string
}

type storedPolicy struct {
	metadata   Metadata
	definition []byte
}

type FilesystemRepository struct {
	policies map[policyKey]storedPolicy
	all      []Metadata
}

func NewFilesystemRepository(root string) (*FilesystemRepository, error) {
	r := &FilesystemRepository{
		policies: make(map[policyKey]storedPolicy),
	}

	if err := r.load(root); err != nil {
		return nil, err
	}

	return r, nil
}

func (r *FilesystemRepository) load(root string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("read policy root: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() || !safeSegment.MatchString(entry.Name()) {
			continue
		}

		policyName := entry.Name()

		versions, err := os.ReadDir(filepath.Join(root, policyName))
		if err != nil {
			return fmt.Errorf("read versions for %q: %w", policyName, err)
		}

		for _, versionEntry := range versions {
			if !versionEntry.IsDir() || !validVersion(versionEntry.Name()) {
				continue
			}

			version := versionEntry.Name()

			fmt.Printf("Loading policy: %s:%s\n", policyName, version)

			metadata, err := readMetadata(root, policyName, version)
			if err != nil {
				return err
			}

			definitionPath := filepath.Join(
				root,
				policyName,
				version,
				"policy-definition.yaml",
			)

			definition, err := os.ReadFile(definitionPath)
			if err != nil {
				return fmt.Errorf(
					"read definition for %s/%s: %w",
					policyName,
					version,
					err,
				)
			}

			if len(definition) == 0 {
				return fmt.Errorf(
					"empty definition for %s/%s",
					policyName,
					version,
				)
			}

			key := policyKey{
				name:    policyName,
				version: version,
			}

			r.policies[key] = storedPolicy{
				metadata:   metadata,
				definition: definition,
			}

			r.all = append(r.all, metadata)
		}
	}

	// Determine latest version for each policy.
	latest := make(map[string]string)

	for _, item := range r.all {
		current, ok := latest[item.Name]

		if !ok || compareVersions(item.Version, current) > 0 {
			latest[item.Name] = item.Version
		}
	}

	// Update latest flags in both the list and repository.
	for i := range r.all {
		item := &r.all[i]
		item.IsLatest = item.Version == latest[item.Name]

		key := policyKey{
			name:    item.Name,
			version: item.Version,
		}

		stored := r.policies[key]
		stored.metadata.IsLatest = item.IsLatest
		r.policies[key] = stored
	}

	// Sort policies alphabetically, newest version first.
	sort.Slice(r.all, func(i, j int) bool {
		if r.all[i].Name == r.all[j].Name {
			return compareVersions(r.all[i].Version, r.all[j].Version) > 0
		}

		return r.all[i].Name < r.all[j].Name
	})

	fmt.Printf("Loaded %d policies from %s\n", len(r.all), root)

	return nil
}

func (r *FilesystemRepository) List() ([]Metadata, error) {
	result := make([]Metadata, len(r.all))
	copy(result, r.all)

	return result, nil
}

func (r *FilesystemRepository) Get(name, version string) (Metadata, error) {
	if !safeSegment.MatchString(name) || !validVersion(version) {
		return Metadata{}, os.ErrNotExist
	}

	key := policyKey{
		name:    name,
		version: version,
	}

	stored, ok := r.policies[key]
	if !ok {
		return Metadata{}, os.ErrNotExist
	}

	return stored.metadata, nil
}

func (r *FilesystemRepository) GetDefinition(name, version string) ([]byte, error) {
	if !safeSegment.MatchString(name) || !validVersion(version) {
		return nil, os.ErrNotExist
	}

	key := policyKey{
		name:    name,
		version: version,
	}

	stored, ok := r.policies[key]
	if !ok {
		return nil, os.ErrNotExist
	}

	return append([]byte(nil), stored.definition...), nil
}

func readMetadata(root, name, version string) (Metadata, error) {
	path := filepath.Join(root, name, version, "metadata.json")

	content, err := os.ReadFile(path)
	if err != nil {
		return Metadata{}, fmt.Errorf(
			"read metadata for %s/%s: %w",
			name,
			version,
			err,
		)
	}

	var metadata Metadata

	if err := json.Unmarshal(content, &metadata); err != nil {
		return Metadata{}, fmt.Errorf(
			"parse metadata for %s/%s: %w",
			name,
			version,
			err,
		)
	}

	if metadata.Name != name || metadata.Version != version {
		return Metadata{}, fmt.Errorf(
			"metadata identity mismatch in %s/%s",
			name,
			version,
		)
	}

	return metadata, nil
}

func validVersion(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) != 2 {
		return false
	}

	for _, part := range parts {
		if part == "" {
			return false
		}

		if _, err := strconv.Atoi(part); err != nil {
			return false
		}
	}

	return true
}

func compareVersions(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")

	for i := 0; i < 2; i++ {
		av, _ := strconv.Atoi(aParts[i])
		bv, _ := strconv.Atoi(bParts[i])

		if av < bv {
			return -1
		}

		if av > bv {
			return 1
		}
	}

	return 0
}
