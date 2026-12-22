package socket

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeCommandLogJSONRedactsPasswordsAndSignedURLTokens(t *testing.T) {
	raw, err := json.Marshal(map[string]interface{}{
		"type": "UpdateChains",
		"data": map[string]interface{}{
			"hops": []map[string]interface{}{
				{
					"nodes": []map[string]interface{}{
						{
							"name": "node_1",
							"connector": map[string]interface{}{
								"type": "relay",
								"auth": map[string]interface{}{
									"username": "relay-user",
									"password": "relay-plaintext-password-xyz",
								},
							},
						},
					},
				},
			},
			"downloadUrl": "https://panel.example.com/flow/agent-package?token=signed-jwt-abc&secret=node-sec-123",
		},
	})
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	sanitized := sanitizeCommandLogJSON(raw)
	for _, leaked := range []string{"relay-plaintext-password-xyz", "signed-jwt-abc", "node-sec-123"} {
		if strings.Contains(sanitized, leaked) {
			t.Fatalf("sensitive value %q leaked in sanitized log: %s", leaked, sanitized)
		}
	}
	if !strings.Contains(sanitized, "relay-user") || !strings.Contains(sanitized, "UpdateChains") {
		t.Fatalf("non-sensitive fields missing in sanitized log: %s", sanitized)
	}
}
