package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseOptionalPortValidation(t *testing.T) {
	validCases := []struct {
		name string
		in   interface{}
		want int
	}{
		{"nil", nil, 0},
		{"empty_string", "", 0},
		{"zero_string", "0", 0},
		{"zero_float", float64(0), 0},
		{"valid_float", float64(24155), 24155},
		{"valid_string", "24155", 24155},
		{"min_port", float64(1), 1},
		{"max_port", float64(65535), 65535},
	}
	for _, tc := range validCases {
		got, err := parseOptionalPort(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("valid case %s: got=(%d, %v), want=(%d, nil)", tc.name, got, err, tc.want)
		}
	}

	invalidCases := []struct {
		name string
		in   interface{}
	}{
		{"negative_float", float64(-1)},
		{"negative_string", "-5"},
		{"fractional_float", float64(24155.5)},
		{"fractional_string", "24155.5"},
		{"non_numeric", "abc"},
		{"overflow_float", float64(65536)},
		{"overflow_string", "70000"},
		{"bool", true},
	}
	for _, tc := range invalidCases {
		if got, err := parseOptionalPort(tc.in); err == nil {
			t.Fatalf("invalid case %s unexpectedly succeeded with port=%d", tc.name, got)
		}
	}
}

func TestForwardCreateRejectsMalformedInPort(t *testing.T) {
	a := newCleanupAgent(t)
	for _, badPort := range []interface{}{-1, "abc", 24155.5, 65536} {
		body, _ := json.Marshal(map[string]interface{}{
			"name": "bad-port-test", "entryNodeId": 1, "tunnelId": 0,
			"remoteAddr": "198.51.100.1:41001", "protocol": "tcp", "inPort": badPort,
		})
		req := withAdminClaims(httptest.NewRequest(http.MethodPost, "/api/v1/forward/create", bytes.NewReader(body)))
		rec := httptest.NewRecorder()
		a.h.forwardCreate(rec, req)
		var resp struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("badPort=%v invalid json: %v", badPort, err)
		}
		if resp.Code == 0 {
			t.Fatalf("badPort=%v must be rejected, got code=0", badPort)
		}
	}
}
