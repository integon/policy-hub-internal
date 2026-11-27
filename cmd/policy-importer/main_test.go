package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportPoliciesCreatesConfigMapsForEveryListedPolicy(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/policies", func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		w.Header().Set("Content-Type", "application/json")
		if offset == "0" {
			fmt.Fprint(w, `{"count":2,"pagination":{"offset":0,"limit":1,"total":2},"data":[{"name":"jwt-auth","version":"1.7","displayName":"JWT Auth","isLatest":true}]}`)
			return
		}
		fmt.Fprint(w, `{"count":2,"pagination":{"offset":1,"limit":1,"total":2},"data":[{"name":"custom_policy","version":"2.0","displayName":"Custom Policy","isLatest":true}]}`)
	})
	mux.HandleFunc("/policies/jwt-auth/versions/1.7", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"data":{"name":"jwt-auth","version":"1.7","displayName":"JWT Auth","provider":"Choreo Labs","categories":["Security"],"description":"details"}}`)
	})
	mux.HandleFunc("/policies/jwt-auth/versions/1.7/definition", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/yaml")
		fmt.Fprint(w, "name: jwt-auth\nversion: 1.7\n")
	})
	mux.HandleFunc("/policies/custom_policy/versions/2.0", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"data":{"name":"custom_policy","version":"2.0","displayName":"Custom Policy"}}`)
	})
	mux.HandleFunc("/policies/custom_policy/versions/2.0/definition", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "name: custom_policy\nversion: 2.0\n")
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	out := t.TempDir()
	if err := importPolicies(context.Background(), server.Client(), server.URL, out, "policy-hub", 1, ""); err != nil {
		t.Fatalf("importPolicies() error = %v", err)
	}

	for _, name := range []string{configMapName("jwt-auth", "1.7") + ".yaml", configMapName("custom_policy", "2.0") + ".yaml"} {
		content, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatalf("expected ConfigMap file %s: %v", name, err)
		}
		var cm configMap
		if err := json.Unmarshal(content, &cm); err != nil {
			t.Fatalf("generated file %s is not valid JSON/YAML: %v", name, err)
		}
		if cm.Kind != "ConfigMap" || cm.Metadata.Namespace != "policy-hub" {
			t.Errorf("unexpected ConfigMap metadata in %s: %+v", name, cm.Metadata)
		}
		if cm.Data["metadata.json"] == "" || cm.Data["policy-definition.yaml"] == "" {
			t.Errorf("ConfigMap %s is missing policy data", name)
		}
	}

	kustomize, err := os.ReadFile(filepath.Join(out, "kustomization.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Resources []string `json:"resources"`
	}
	if err := json.Unmarshal(kustomize, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Resources) != 2 {
		t.Fatalf("expected 2 kustomize resources, got %d", len(manifest.Resources))
	}
	patch, err := os.ReadFile(filepath.Join(out, "deployment-policies-patch.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(patch), "jwt-auth/1.7/policy-definition.yaml") || !strings.Contains(string(patch), "custom_policy/2.0/metadata.json") {
		t.Fatalf("projected volume patch does not include expected policy paths: %s", patch)
	}
}

func TestImportPoliciesStopsOnFailedDefinition(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/policies", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"count":1,"pagination":{"total":1},"data":[{"name":"jwt-auth","version":"1.7"}]}`)
	})
	mux.HandleFunc("/policies/jwt-auth/versions/1.7", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"data":{"name":"jwt-auth","version":"1.7"}}`)
	})
	mux.HandleFunc("/policies/jwt-auth/versions/1.7/definition", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	err := importPolicies(context.Background(), server.Client(), server.URL, t.TempDir(), "policy-hub", 100, "")
	if err == nil || !strings.Contains(err.Error(), "fetch definition") {
		t.Fatalf("expected definition retrieval error, got %v", err)
	}
}

func TestConfigMapNameIsDNSLengthSafe(t *testing.T) {
	name := configMapName(strings.Repeat("long-policy-name-", 5), "1.0")
	if len(name) > 63 {
		t.Fatalf("ConfigMap name too long: %d (%s)", len(name), name)
	}
	if strings.Contains(name, "_") {
		t.Fatalf("ConfigMap name must not contain underscores: %s", name)
	}
	if configMapName("my_policy", "1.0") == configMapName("my-policy", "1.0") {
		t.Fatal("normalized policy names must not collide")
	}
}

func TestMergeMissingFieldsPreservesDetailAndListOnlyFields(t *testing.T) {
	merged, err := mergeMissingFields(
		json.RawMessage(`{"name":"jwt-auth","description":"detailed"}`),
		json.RawMessage(`{"name":"jwt-auth","version":"1.7","isLatest":true}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatal(err)
	}
	if got["description"] != "detailed" || got["version"] != "1.7" || got["isLatest"] != true {
		t.Fatalf("unexpected merged metadata: %s", merged)
	}
}
