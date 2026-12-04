package contract_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
)

func TestBusinessHealthListAuthorizationAndScope(t *testing.T) {
	const secret = "business-health-contract-secret"
	router, r := setupContractRouter(t, secret)
	seedContractUser(t, r, 2, "health_user", 1, 1)

	now := time.Now().UnixMilli()
	forwards := []model.Forward{
		{ID: 80, UserID: 1, UserName: "admin_user", Name: "admin-health", TunnelID: 0, Protocol: "tcp", RemoteAddr: "192.0.2.80:443", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
		{ID: 81, UserID: 2, UserName: "health_user", Name: "user-health", TunnelID: 0, Protocol: "tcp", RemoteAddr: "192.0.2.81:443", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
	}
	if err := r.DB().Create(&forwards).Error; err != nil {
		t.Fatalf("seed forwards: %v", err)
	}
	for _, item := range []model.BusinessHealth{
		{BusinessType: "forward", BusinessID: 80, Status: "healthy", DetailsJSON: `{}`, Generation: 1, CheckedTime: now, CreatedTime: now, UpdatedTime: now},
		{BusinessType: "forward", BusinessID: 81, Status: "timeout", DetailsJSON: `{}`, Generation: 1, CheckedTime: now, CreatedTime: now, UpdatedTime: now},
		{BusinessType: "ix_route", BusinessID: 82, Status: "healthy", DetailsJSON: `{}`, Generation: 1, CheckedTime: now, CreatedTime: now, UpdatedTime: now},
	} {
		copy := item
		if _, err := r.SaveBusinessHealthIfNewer(&copy); err != nil {
			t.Fatalf("seed health: %v", err)
		}
	}

	adminToken, err := auth.GenerateToken(1, "admin_user", 0, secret)
	if err != nil {
		t.Fatal(err)
	}
	userToken, err := auth.GenerateToken(2, "health_user", 1, secret)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name      string
		token     string
		wantCode  int
		wantCount int
		wantID    int64
	}{
		{name: "anonymous", wantCode: 401},
		{name: "admin sees all", token: adminToken, wantCode: 0, wantCount: 3},
		{name: "user sees owned forward only", token: userToken, wantCode: 0, wantCount: 1, wantID: 81},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/business-health/list", nil)
			req.Header.Set("Authorization", tc.token)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			var out response.R
			if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
				t.Fatal(err)
			}
			if out.Code != tc.wantCode {
				t.Fatalf("code=%d msg=%q, want %d", out.Code, out.Msg, tc.wantCode)
			}
			if tc.wantCode != 0 {
				return
			}
			items, ok := out.Data.([]interface{})
			if !ok || len(items) != tc.wantCount {
				t.Fatalf("items=%#v, want count %d", out.Data, tc.wantCount)
			}
			if tc.wantID > 0 {
				item, ok := items[0].(map[string]interface{})
				if !ok || int64(item["businessId"].(float64)) != tc.wantID {
					t.Fatalf("scoped item=%#v, want businessId=%d", items[0], tc.wantID)
				}
			}
		})
	}
}
