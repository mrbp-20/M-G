package config

import (
	"strings"
	"testing"
)

// The wording a deployment adds to the summarizer is a setting, not a code
// change: three kinds of work want different summaries (news digests keep
// quotes and sources, code keeps decisions, documents keep obligations), and
// changing it must not cost a rebuild.
func TestCompactionInstructionsYAMLSectionParsed(t *testing.T) {
	yaml := `
providers:
  - name: fake
    type: openai
    api_key: k
models:
  - model: fake/m
agent:
  model: fake/m
compaction:
  instructions: |
    Цитаты — дословно, с автором и датой.
    Числа — с единицами и датами.
`
	cfg, err := parseValidateYAMLBytes(yaml, Paths{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg.Compaction.Instructions, "Цитаты — дословно") {
		t.Fatalf("instructions = %q", cfg.Compaction.Instructions)
	}
	if !strings.Contains(cfg.Compaction.Instructions, "Числа — с единицами") {
		t.Fatalf("a multi-line instruction lost its second line: %q", cfg.Compaction.Instructions)
	}
}

// Saving the settings form from the browser must not drop the key: the screen
// round-trips JSON, and a field missing there disappears on Save.
func TestCompactionInstructionsSurviveTheJSONDTO(t *testing.T) {
	original := &Config{}
	original.Compaction.Instructions = "Цитаты — дословно, с автором и датой.\nГде лежит полный материал — в конце."
	got := JSONDTOToConfig(ConfigToJSONDTO(original), Paths{})
	if got.Compaction.Instructions != original.Compaction.Instructions {
		t.Fatalf("instructions after the JSON round trip = %q", got.Compaction.Instructions)
	}
}

// And the settings screen must offer it, or nobody learns the key exists.
func TestUISchemaShowsCompactionInstructions(t *testing.T) {
	doc := UISchemaMap()
	props, _ := doc["properties"].(map[string]interface{})
	section, _ := props["compaction"].(map[string]interface{})
	fields, _ := section["properties"].(map[string]interface{})
	field, ok := fields["instructions"].(map[string]interface{})
	if !ok {
		t.Fatal("the compaction section of the settings screen has no instructions field")
	}
	if title, _ := field["title"].(string); strings.TrimSpace(title) == "" {
		t.Fatal("the instructions field has no title to show")
	}
	if desc, _ := field["description"].(string); len(desc) < 40 {
		t.Fatalf("the instructions field needs a description worth reading, got %q", desc)
	}
}
