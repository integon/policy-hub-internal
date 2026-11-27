package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/integon/policy-hub-internal/internal/policy"
)

func testHandler(t *testing.T, origins ...string) http.Handler {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "sample-policy", "1.0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	metadata := `{"name":"sample-policy","displayName":"Sample Policy","version":"1.0","provider":"Integon","categories":["Security"],"description":"A test policy"}`
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), []byte(metadata), 0o644); err != nil {
		t.Fatal(err)
	}
	definition := "name: sample-policy\nversion: 1.0\n"
	if err := os.WriteFile(filepath.Join(dir, "policy-definition.yaml"), []byte(definition), 0o644); err != nil {
		t.Fatal(err)
	}
	return NewHandler(policy.NewFilesystemRepository(root), origins).Routes()
}

func TestListPoliciesReturnsPaginatedEnvelope(t *testing.T) {
	handler := testHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/policies?offset=0&limit=10", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusOK, res.Body.String())
	}
	var body policy.ListResponse
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Count != 1 || body.Pagination.Total != 1 || len(body.Data) != 1 {
		t.Fatalf("unexpected list response: %#v", body)
	}
	if body.Data[0].Name != "sample-policy" || !body.Data[0].IsLatest {
		t.Errorf("unexpected policy metadata: %#v", body.Data[0])
	}
	if body.Meta.TraceID == "" || body.Meta.RequestID == "" || body.Meta.Timestamp == "" {
		t.Errorf("response meta fields should be populated: %#v", body.Meta)
	}
}

func TestListPoliciesRejectsInvalidPagination(t *testing.T) {
	handler := testHandler(t)
	for _, path := range []string{"/policies?offset=-1", "/policies?limit=0", "/policies?limit=1001", "/policies?offset=abc"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want %d", path, res.Code, http.StatusBadRequest)
		}
	}
}

func TestGetPolicyReturnsDataEnvelope(t *testing.T) {
	handler := testHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/policies/sample-policy/versions/1.0", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusOK, res.Body.String())
	}
	var body policy.DataResponse
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Data.Name != "sample-policy" || !body.Data.IsLatest {
		t.Fatalf("unexpected policy response: %#v", body)
	}
}

func TestGetDefinitionReturnsYAML(t *testing.T) {
	handler := testHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/policies/sample-policy/versions/1.0/definition", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusOK, res.Body.String())
	}
	if got := res.Header().Get("Content-Type"); got != "text/yaml; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/yaml; charset=utf-8", got)
	}
	if got, want := res.Body.String(), "name: sample-policy\nversion: 1.0\n"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestMissingPolicyReturnsNotFound(t *testing.T) {
	handler := testHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/policies/missing/versions/1.0", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotFound)
	}
}

func TestCORSAllowsConfiguredOriginOnly(t *testing.T) {
	handler := testHandler(t, "https://publisher.example.com")

	allowed := httptest.NewRequest(http.MethodOptions, "/policies", nil)
	allowed.Header.Set("Origin", "https://publisher.example.com")
	allowedRes := httptest.NewRecorder()
	handler.ServeHTTP(allowedRes, allowed)
	if allowedRes.Code != http.StatusNoContent {
		t.Errorf("allowed preflight status = %d, want %d", allowedRes.Code, http.StatusNoContent)
	}
	if got := allowedRes.Header().Get("Access-Control-Allow-Origin"); got != "https://publisher.example.com" {
		t.Errorf("allowed origin header = %q", got)
	}

	denied := httptest.NewRequest(http.MethodOptions, "/policies", nil)
	denied.Header.Set("Origin", "https://other.example.com")
	deniedRes := httptest.NewRecorder()
	handler.ServeHTTP(deniedRes, denied)
	if got := deniedRes.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("disallowed origin received CORS header %q", got)
	}
}
