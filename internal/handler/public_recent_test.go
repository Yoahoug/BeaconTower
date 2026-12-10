package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Yoahoug/BeaconTower/internal/store"
	"github.com/gin-gonic/gin"
)

func TestPublicRecentWhitelistAndPrivacy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app := newPublicTestApp(t)
	now := time.Now().Unix()

	pubID, err := app.DB.CreateServer(&store.Server{Name: "pub-node", Enabled: true, CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	hidID, err := app.DB.CreateServer(&store.Server{Name: "hid-node", Enabled: true, Hidden: true, CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		ts := now - int64(30-i*10)
		_ = app.DB.InsertSample(&store.Metric{
			ServerID: pubID, Ts: ts, CpuPct: float64(10 + i*5),
			NetInBps: 1000, NetOutBps: 2000,
			PowerW: sql.NullFloat64{Float64: 12.5, Valid: true},
		})
		_ = app.DB.InsertSample(&store.Metric{
			ServerID: hidID, Ts: ts, CpuPct: 99,
			PowerW: sql.NullFloat64{Float64: 88, Valid: true},
		})
	}

	// 1. 公开模式应仅返回可见节点并包含 power_w
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/public/recent?limit=40", nil)
	app.PublicRecent(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Code int `json:"code"`
		Data struct {
			IntervalS int64                               `json:"interval_s"`
			Servers   map[string][]store.RecentSamplePoint `json:"servers"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	pubKey := strconv.FormatInt(pubID, 10)
	hidKey := strconv.FormatInt(hidID, 10)
	if len(out.Data.Servers[pubKey]) != 3 {
		t.Fatalf("应返回 3 条可见样本，实际 %d", len(out.Data.Servers[pubKey]))
	}
	if _, ok := out.Data.Servers[hidKey]; ok {
		t.Fatal("隐藏节点绝不能出现在公开 recent 响应中")
	}
	if out.Data.Servers[pubKey][0].PowerW == nil {
		t.Fatal("开启 show_power_public 时应包含 power_w")
	}

	// 2. 关闭 show_power_public 应剥离 power_w
	if err := app.DB.SaveSettings(map[string]string{"show_power_public": "false"}); err != nil {
		t.Fatal(err)
	}
	rec2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(rec2)
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/v1/public/recent?limit=40", nil)
	app.PublicRecent(c2)
	var out2 struct {
		Data struct {
			Servers map[string][]store.RecentSamplePoint `json:"servers"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &out2); err != nil {
		t.Fatal(err)
	}
	if out2.Data.Servers[pubKey][0].PowerW != nil {
		t.Fatal("关闭 show_power_public 后不得返回 power_w")
	}

	// 3. private_mode=true 未登录返回 401
	if err := app.DB.SaveSettings(map[string]string{"private_mode": "true"}); err != nil {
		t.Fatal(err)
	}
	rec3 := httptest.NewRecorder()
	c3, _ := gin.CreateTestContext(rec3)
	c3.Request = httptest.NewRequest(http.MethodGet, "/api/v1/public/recent", nil)
	app.PublicRecent(c3)
	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("private_mode 下未登录应返回 401，实际 %d", rec3.Code)
	}
}

func TestPublicHistoryWindowBucketTimestamps(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app := newPublicTestApp(t)
	now := time.Now().Unix()

	sid, err := app.DB.CreateServer(&store.Server{Name: "hist-node", Enabled: true, CreatedAt: now - 3600})
	if err != nil {
		t.Fatal(err)
	}
	// 间隔 30 分钟写入两条样本（1h 共分 60 桶、每桶 60s）
	_ = app.DB.InsertSample(&store.Metric{ServerID: sid, Ts: now - 1800, CpuPct: 20})
	_ = app.DB.InsertSample(&store.Metric{ServerID: sid, Ts: now - 60, CpuPct: 40})

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(sid, 10)}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/public/servers/"+strconv.FormatInt(sid, 10)+"/history?range=1h", nil)
	app.PublicHistory(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Data struct {
			Points []struct {
				Ts int64 `json:"ts"`
			} `json:"points"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Data.Points) != 2 {
		t.Fatalf("期望 2 个分桶点，实际 %d", len(out.Data.Points))
	}
	// 两点本相距约 1740s（修复前错误地被除以 span 缩成 ~29s！）
	gap := out.Data.Points[1].Ts - out.Data.Points[0].Ts
	if gap < 1500 {
		t.Fatalf("分桶时间戳跨度异常压缩为 %ds（期望约 1740s）", gap)
	}
}
