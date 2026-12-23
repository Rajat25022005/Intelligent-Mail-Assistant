package nexus

import (
	"encoding/json"
	"testing"
)

func TestSocketEnvelopeMatchesNexusSchema(t *testing.T) {
	raw, err := json.Marshal(SocketEnvelope{
		Topic: "room:mail-assistant",
		Event: "mail.draft_ready",
		Payload: map[string]any{
			"draftId": "d1",
			"intent":  "information_request",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"topic", "event", "payload"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing required Nexus envelope key %q", key)
		}
	}
}
