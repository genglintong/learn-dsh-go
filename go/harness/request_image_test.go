package harness

import (
	"encoding/json"
	"os"
	"testing"
)

func TestDeepSeekRequestImageGeometry(t *testing.T) {
	data, err := os.ReadFile("../../tests/request-image-geometry.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []struct {
		Source ImageSize
		Target ImageSize
		Tokens int
	}
	if err := json.Unmarshal(data, &examples); err != nil {
		t.Fatal(err)
	}
	for _, example := range examples {
		target := RequestImageDimensions(example.Source)
		if target != example.Target || VisionImageTokens(target) != example.Tokens {
			t.Errorf("source %v projects to %v and %d tokens, want %v and %d",
				example.Source, target, VisionImageTokens(target), example.Target, example.Tokens)
		}
	}
}
