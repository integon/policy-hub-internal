package main

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxConfigMapSize = 1 << 20 // Kubernetes ConfigMap data limit: 1 MiB.

var validSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type listResponse struct {
	Count      int               `json:"count"`
	Data       []json.RawMessage `json:"data"`
	Pagination struct {
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
		Total  int `json:"total"`
	} `json:"pagination"`
}

type policyRef struct {
	Name    string
	Version string
	List    json.RawMessage
}

type configMap struct {
	APIVersion string            `json:"apiVersion"`
	Kind       string            `json:"kind"`
	Metadata   configMapMetadata `json:"metadata"`
	BinaryData map[string][]byte `json:"binaryData"`
}

type configMapMetadata struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels"`
}

func main() {
	defaultEndpoint := strings.TrimRight(os.Getenv("POLICY_HUB_SOURCE_ENDPOINT"), "/")
	if defaultEndpoint == "" {
		defaultEndpoint = "https://db720294-98fd-40f4-85a1-cc6a3b65bc9a-prod.e1-us-east-azure.choreoapis.dev/api-platform/policy-hub-api/policy-hub-public/v1.0"
	}
	endpoint := flag.String("endpoint", defaultEndpoint, "Source Policy Hub base URL")
	outDir := flag.String("out", "deploy/kubernetes/policies-imported", "Directory for generated ConfigMap YAML files")
	configMapOut := flag.String("configmap-out", "deploy/kubernetes/policy-hub-policies.yaml", "Generated ConfigMap YAML")
	pageSize := flag.Int("page-size", 100, "Number of policies to request per page (1-1000)")
	flag.Parse()

	if *pageSize < 1 || *pageSize > 1000 {
		fatalf("page-size must be between 1 and 1000")
	}
	if strings.TrimSpace(*endpoint) == "" {
		fatalf("endpoint must not be empty")
	}

	client := &http.Client{Timeout: 45 * time.Second}
	ctx := context.Background()

	err := downloadPolicies(ctx, client, *endpoint, *outDir, *pageSize)
	if err != nil {
		fatalf("import failed: %v", err)
	}

	archive, err := createTarArchive(*outDir)
	if err != nil {
		fatalf("create archive: %v", err)
	}

	fmt.Printf("Created TAR archive: %d bytes\n", len(archive))

	err = createConfigMap(
		archive,
		"policy-hub-policies",
		*configMapOut,
	)
}

func downloadPolicies(ctx context.Context, client *http.Client, endpoint string, outDir string, pageSize int) error {
	refs, err := fetchPolicyList(ctx, client, endpoint, pageSize)

	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return errors.New("source Policy Hub returned no policies")
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	for i, ref := range refs {
		fmt.Printf("[%d/%d] %s:%s\n", i+1, len(refs), ref.Name, ref.Version)
		metadata, err := fetchPolicyMetadata(ctx, client, endpoint, ref)
		if err != nil {
			return fmt.Errorf("fetch metadata for %s:%s: %w", ref.Name, ref.Version, err)
		}
		definition, err := fetchPolicyDefinition(ctx, client, endpoint, ref)
		if err != nil {
			continue
			//return fmt.Errorf("fetch definition for %s:%s: %w", ref.Name, ref.Version, err)
		}
		if len(bytes.TrimSpace(definition)) == 0 {
			continue
			// return fmt.Errorf("empty policy definition for %s:%s", ref.Name, ref.Version)
		}

		metadata, err = mergeMissingFields(metadata, ref.List)
		if err != nil {
			return fmt.Errorf("merge metadata for %s:%s: %w", ref.Name, ref.Version, err)
		}

		// generate files
		metadataJson := string(metadata)
		policyDefinitionYaml := string(definition)

		// create folder and save files
		folderPath := filepath.Join(outDir, ref.Name, ref.Version)
		err = os.MkdirAll(folderPath, 0755)
		if err != nil {
			fmt.Println("foo")
		}
		err = os.WriteFile(filepath.Join(folderPath, "metadata.yaml"), []byte(metadataJson), 0644)
		if err != nil {
			fmt.Println("foo")
		}
		err = os.WriteFile(filepath.Join(folderPath, "policy-definition.yaml"), []byte(policyDefinitionYaml), 0644)
		if err != nil {
			fmt.Println("foo")
		}

	}

	return nil
}

func fetchPolicyList(ctx context.Context, client *http.Client, endpoint string, pageSize int) ([]policyRef, error) {
	var all []policyRef
	for offset := 0; ; offset += pageSize {
		u, err := url.Parse(strings.TrimRight(endpoint, "/") + "/policies")
		if err != nil {
			return nil, fmt.Errorf("parse endpoint: %w", err)
		}
		q := u.Query()
		q.Set("offset", fmt.Sprint(offset))
		q.Set("limit", fmt.Sprint(pageSize))
		u.RawQuery = q.Encode()
		body, err := doGet(ctx, client, u.String())
		if err != nil {
			return nil, fmt.Errorf("list policies at offset %d: %w", offset, err)
		}
		var page listResponse
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("decode policy list at offset %d: %w", offset, err)
		}
		for _, raw := range page.Data {
			var identity struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			}
			if err := json.Unmarshal(raw, &identity); err != nil {
				return nil, fmt.Errorf("decode policy identity: %w", err)
			}
			if !validSegment.MatchString(identity.Name) || !validVersion(identity.Version) {
				return nil, fmt.Errorf("invalid policy identity %q:%q", identity.Name, identity.Version)
			}
			all = append(all, policyRef{Name: identity.Name, Version: identity.Version, List: raw})
		}
		if len(page.Data) == 0 || (page.Pagination.Total > 0 && len(all) >= page.Pagination.Total) || len(page.Data) < pageSize {
			break
		}
	}
	return all, nil
}

func fetchPolicyMetadata(ctx context.Context, client *http.Client, endpoint string, ref policyRef) (json.RawMessage, error) {
	path := fmt.Sprintf("%s/policies/%s/versions/%s", strings.TrimRight(endpoint, "/"), url.PathEscape(ref.Name), url.PathEscape(ref.Version))
	body, err := doGet(ctx, client, path)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode detail response: %w", err)
	}
	if len(response.Data) == 0 || string(response.Data) == "null" {
		return nil, errors.New("detail response does not contain data")
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(response.Data, &obj); err != nil || obj == nil {
		return nil, errors.New("detail data is not a JSON object")
	}
	return json.MarshalIndent(obj, "", "  ")
}

func fetchPolicyDefinition(ctx context.Context, client *http.Client, endpoint string, ref policyRef) ([]byte, error) {
	path := fmt.Sprintf("%s/policies/%s/versions/%s/definition", strings.TrimRight(endpoint, "/"), url.PathEscape(ref.Name), url.PathEscape(ref.Version))
	return doGet(ctx, client, path)
}

func doGet(ctx context.Context, client *http.Client, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, text/yaml, */*")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxConfigMapSize+1))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d from %s: %s", resp.StatusCode, target, strings.TrimSpace(string(body)))
	}
	if len(body) > maxConfigMapSize {
		return nil, fmt.Errorf("response from %s exceeds %d bytes", target, maxConfigMapSize)
	}
	return body, nil
}

func mergeMissingFields(detail, listed json.RawMessage) (json.RawMessage, error) {
	var detailMap, listMap map[string]json.RawMessage
	if err := json.Unmarshal(detail, &detailMap); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(listed, &listMap); err != nil {
		return nil, err
	}
	for key, value := range listMap {
		if _, exists := detailMap[key]; !exists {
			detailMap[key] = value
		}
	}
	return json.MarshalIndent(detailMap, "", "  ")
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
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func createTarArchive(sourceDir string) ([]byte, error) {
	var buf bytes.Buffer

	tw := tar.NewWriter(&buf)
	defer tw.Close()

	err := filepath.WalkDir(sourceDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if path == sourceDir {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		// Reject symbolic links and other non-regular files.
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported file type: %s", path)
		}

		relPath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}

		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}

		header.Name = filepath.ToSlash(relPath)

		if err := tw.WriteHeader(header); err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}

		_, copyErr := io.Copy(tw, file)
		closeErr := file.Close()

		if copyErr != nil {
			return copyErr
		}

		return closeErr
	})

	if err != nil {
		return nil, fmt.Errorf("create tar archive: %w", err)
	}

	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("close tar archive: %w", err)
	}

	return buf.Bytes(), nil
}

func createConfigMap(archive []byte, name, output string) error {
	if len(archive) > maxConfigMapSize {
		return fmt.Errorf("tar archive exceeds ConfigMap limit: %d bytes", len(archive))
	}

	cm := configMap{
		APIVersion: "v1",
		Kind:       "ConfigMap",
		Metadata: configMapMetadata{
			Name: name,
			Labels: map[string]string{
				"policy": "true",
			},
		},
		BinaryData: map[string][]byte{
			"policies.tar": archive,
		},
	}

	data, err := json.MarshalIndent(cm, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal ConfigMap: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}

	return os.WriteFile(output, data, 0644)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
