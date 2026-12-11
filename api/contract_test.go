package api_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// expectedTools is the contract this iteration must expose.
var expectedTools = map[string]string{
	"search_items":        "get /api/v1/items",
	"get_item":            "get /api/v1/items/{id}",
	"list_expiring_items": "get /api/v1/items/expiring",
	"create_item":         "post /api/v1/items",
	"move_item":           "patch /api/v1/items/{id}/location",
	"adjust_quantity":     "post /api/v1/items/{id}/quantity-adjustments",
}

func TestOpenAPIContract(t *testing.T) {
	data, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}

	var spec struct {
		OpenAPI string `yaml:"openapi"`
		Info    struct {
			Title   string `yaml:"title"`
			Version string `yaml:"version"`
		} `yaml:"info"`
		Security []map[string][]string `yaml:"security"`
		Paths    map[string]map[string]struct {
			OperationID string                `yaml:"operationId"`
			MCPTool     string                `yaml:"x-mcp-tool"`
			Security    []map[string][]string `yaml:"security"`
			Responses   map[string]yaml.Node  `yaml:"responses"`
		} `yaml:"paths"`
		Components struct {
			SecuritySchemes map[string]struct {
				Type   string `yaml:"type"`
				Scheme string `yaml:"scheme"`
			} `yaml:"securitySchemes"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}

	if spec.OpenAPI == "" || spec.Info.Title == "" || spec.Info.Version == "" {
		t.Fatalf("missing required openapi metadata: %+v", spec.Info)
	}

	bearer, ok := spec.Components.SecuritySchemes["bearerAuth"]
	if !ok || bearer.Type != "http" || bearer.Scheme != "bearer" {
		t.Fatalf("bearerAuth security scheme = %+v, want http/bearer", bearer)
	}
	if len(spec.Security) == 0 {
		t.Fatal("root security must require bearerAuth")
	}

	found := make(map[string]string)
	for path, methods := range spec.Paths {
		for method, operation := range methods {
			if operation.MCPTool == "" {
				continue
			}
			found[operation.MCPTool] = method + " " + path

			if _, ok := operation.Responses["401"]; !ok {
				t.Errorf("%s must declare a 401 response", operation.MCPTool)
			}

			switch operation.MCPTool {
			case "create_item":
				if _, ok := operation.Responses["201"]; !ok {
					t.Error("create_item must declare a 201 response")
				}
				if _, ok := operation.Responses["501"]; ok {
					t.Error("create_item must not declare a 501 response")
				}
			case "search_items", "list_expiring_items":
				if _, ok := operation.Responses["200"]; !ok {
					t.Errorf("%s must declare a 200 response", operation.MCPTool)
				}
				if _, ok := operation.Responses["501"]; ok {
					t.Errorf("%s must not declare a 501 response", operation.MCPTool)
				}
			case "get_item", "move_item", "adjust_quantity":
				if _, ok := operation.Responses["501"]; !ok {
					t.Errorf("%s must keep a 501 response", operation.MCPTool)
				}
			}
		}
	}

	for tool, want := range expectedTools {
		got, ok := found[tool]
		if !ok {
			t.Errorf("openapi.yaml does not declare x-mcp-tool %q", tool)
			continue
		}
		if got != want {
			t.Errorf("tool %q maps to %q, want %q", tool, got, want)
		}
	}
}

func TestMCPManifest(t *testing.T) {
	data, err := os.ReadFile("mcp-tools.json")
	if err != nil {
		t.Fatalf("read mcp-tools.json: %v", err)
	}

	var manifest struct {
		Tools []struct {
			Name string `json:"name"`
			HTTP struct {
				Method string `json:"method"`
				Path   string `json:"path"`
			} `json:"http"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse mcp-tools.json: %v", err)
	}

	found := make(map[string]string, len(manifest.Tools))
	for _, tool := range manifest.Tools {
		found[tool.Name] = strings.ToLower(tool.HTTP.Method) + " " + tool.HTTP.Path
	}

	if len(found) != len(expectedTools) {
		t.Errorf("manifest declares %d tools, want %d", len(found), len(expectedTools))
	}

	for tool, want := range expectedTools {
		got, ok := found[tool]
		if !ok {
			t.Errorf("mcp-tools.json does not declare %q", tool)
			continue
		}
		if got != want {
			t.Errorf("tool %q maps to %q, want %q", tool, got, want)
		}
	}
}
