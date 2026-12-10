package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Yoahoug/BeaconTower/internal/config"
	"github.com/Yoahoug/BeaconTower/internal/crypto"
	"github.com/Yoahoug/BeaconTower/internal/middleware"
	"github.com/Yoahoug/BeaconTower/internal/sec"
	"github.com/Yoahoug/BeaconTower/internal/store"
	"github.com/gin-gonic/gin"
)

func TestSecurityAdminAuthNoStoreAndNotifyMask(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	master := make([]byte, 32)
	hash, _ := crypto.HashPassword("StrongPass!2026")
	_ = db.CreateAdmin("admin", hash, time.Now().Unix())

	app := &App{
		DB:      db,
		Cfg:     &config.Config{},
		Master:  master,
		Sec:     sec.NewRunner(db, master, nil),
		Blocker: middleware.NewLoginBlocker(),
	}

	r := gin.New()
	adm := r.Group("/api/v1/admin", middleware.NoStore())
	auth := adm.Group("", middleware.RequireAuth(db), middleware.RequireCSRF())
	auth.GET("/security/overview", app.SecurityOverview)
	auth.POST("/notify/channels", app.CreateNotifyChannel)

	// 1. 未认证请求必须返回 401 且包含 no-store 头
	w0 := httptest.NewRecorder()
	req0 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/security/overview", nil)
	r.ServeHTTP(w0, req0)
	if w0.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated security overview, got %d", w0.Code)
	}
	if cc := w0.Header().Get("Cache-Control"); cc == "" {
		t.Fatal("expected Cache-Control header on admin API")
	}

	// 2. 创建合法 session + csrf
	tok := "session-token-123"
	_ = db.CreateSession(crypto.HashToken(tok), time.Now().Unix()+3600, time.Now().Unix())

	// 新建加密通知渠道，返回掩码不泄露原始 URL
	body, _ := json.Marshal(map[string]any{
		"name":    "备用 Webhook",
		"kind":    "webhook",
		"enabled": false,
		"target":  "https://hooks.example.com/services/T00/B00/SECRETTOKEN999",
		"secret":  "top-secret",
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/admin/notify/channels", bytes.NewReader(body))
	req1.Header.Set("Content-Type", "application/json")
	req1.AddCookie(&http.Cookie{Name: "bt_session", Value: tok})
	req1.AddCookie(&http.Cookie{Name: "bt_csrf", Value: "csrfval"})
	req1.Header.Set("X-CSRF-Token", "csrfval")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 creating notify channel, got %d (%s)", w1.Code, w1.Body.String())
	}

	// 读取总览，确认敏感字段脱敏且无明文回显
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/security/overview", nil)
	req2.AddCookie(&http.Cookie{Name: "bt_session", Value: tok})
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 for overview, got %d", w2.Code)
	}
	if bytes.Contains(w2.Body.Bytes(), []byte("SECRETTOKEN999")) || bytes.Contains(w2.Body.Bytes(), []byte("top-secret")) {
		t.Fatalf("secret leaked in SecurityOverview response: %s", w2.Body.String())
	}
}
