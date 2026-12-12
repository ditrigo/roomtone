package api

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"roomtone/internal/model"
)

func TestClientExamples(t *testing.T) {
	for name, response := range map[string]any{
		"native-session": &sessionResponse{}, "playback": &model.Playback{}, "import": &model.ImportResult{},
	} {
		t.Run(name, func(t *testing.T) {
			fixture, err := os.ReadFile("../../../../contracts/examples/" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(fixture, response); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			var before, after any
			if json.Unmarshal(fixture, &before) != nil || json.Unmarshal(encoded, &after) != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("response changed on round trip: %s", encoded)
			}
		})
	}
}
