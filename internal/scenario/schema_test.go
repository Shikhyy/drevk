package scenario

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

func TestAllScenarioManifestsMatchJSONSchema(t *testing.T) {
	schemaBytes, err := os.ReadFile("../../schemas/scenario-manifest.schema.json")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaBytes))
	if err != nil {
		t.Fatalf("parse schema: %v", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("scenario-manifest.schema.json", doc); err != nil {
		t.Fatalf("add schema: %v", err)
	}
	sch, err := c.Compile("scenario-manifest.schema.json")
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}
	var files []string
	if err := filepath.WalkDir("../../scenarios", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && (strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml")) {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(files) < 8 {
		t.Fatalf("expected at least 4 family and 4 case manifests, found %d", len(files))
	}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := yaml.Unmarshal(raw, &v); err != nil {
			t.Fatalf("%s: yaml: %v", path, err)
		}
		jb, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s: json: %v", path, err)
		}
		jv, err := jsonschema.UnmarshalJSON(bytes.NewReader(jb))
		if err != nil {
			t.Fatalf("%s: decode json value: %v", path, err)
		}
		if err := sch.Validate(jv); err != nil {
			t.Fatalf("%s: schema validation failed: %v", path, err)
		}
	}
}
