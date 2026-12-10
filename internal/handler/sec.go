package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Yoahoug/BeaconTower/internal/crypto"
	"github.com/Yoahoug/BeaconTower/internal/middleware"
	"github.com/Yoahoug/BeaconTower/internal/sec"
	"github.com/Yoahoug/BeaconTower/internal/store"
	"github.com/gin-gonic/gin"
)

// GET /api/v1/admin/security/overview
// 管理员专属安全巡检看板总览（只读汇报 + 模板策略 + 推送通道占位，不做远程自动修改）。
func (a *App) SecurityOverview(c *gin.Context) {
	servers, err := a.DB.ListServers()
	if err != nil {
		middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
		return
	}
	statuses, _ := a.DB.ListSecStatus()
	bySrv := map[int64]store.SecStatus{}
	for _, st := range statuses {
		bySrv[st.ServerID] = st
	}
	srvName := map[int64]string{}
	nodeViews := []gin.H{}
	var inspected, failedTotal, pwExposedCount, onlineSec int

	for _, s := range servers {
		srvName[s.ID] = s.Name
		st, has := bySrv[s.ID]
		var topIPs []sec.AttackerIP
		var logins []sec.LoginEvent
		if has {
			_ = json.Unmarshal([]byte(st.TopIPsJSON), &topIPs)
			_ = json.Unmarshal([]byte(st.RecentLoginsJSON), &logins)
			inspected++
			if st.OK {
				onlineSec++
				failedTotal += st.FailCount
				if !s.IsSelf && st.PwAuth == "yes" && st.Fail2banActive != "active" {
					pwExposedCount++
				}
			}
		}
		nodeViews = append(nodeViews, gin.H{
			"server_id":         s.ID,
			"name":              s.Name,
			"region":            s.Region,
			"enabled":           s.Enabled,
			"is_self":           s.IsSelf,
			"checked_at":        nullableUnix(st.CheckedAt),
			"ok":                has && st.OK,
			"has_data":          has,
			"err":               st.Err,
			"ssh_port":          st.SSHPort,
			"pw_auth":           st.PwAuth,
			"permit_root":       st.PermitRoot,
			"fail2ban_active":   st.Fail2banActive,
			"fail2ban_banned":   st.Fail2banBanned,
			"fail_count":        st.FailCount,
			"maxstartups_drops": st.MaxStartupsDrops,
			"top_ips":           orEmptySlice(topIPs),
			"recent_logins":     orEmptySlice(logins),
		})
	}

	rawAlerts, _ := a.DB.ListSecAlerts(100)
	alerts := make([]gin.H, 0, len(rawAlerts))
	openCount, critCount := 0, 0
	for _, al := range rawAlerts {
		if al.Status == "open" {
			openCount++
			if al.Severity == "critical" || al.Severity == "high" {
				critCount++
			}
		}
		var ev []string
		_ = json.Unmarshal([]byte(al.EvidenceJSON), &ev)
		alerts = append(alerts, gin.H{
			"id":          al.ID,
			"server_id":   al.ServerID,
			"server_name": srvName[al.ServerID],
			"rule":        al.Rule,
			"severity":    al.Severity,
			"target":      al.Target,
			"observed":    al.Observed,
			"detail":      al.Detail,
			"evidence":    orEmptySlice(ev),
			"status":      al.Status,
			"first_seen":  al.FirstSeen,
			"last_seen":   al.LastSeen,
			"count":       al.Count,
		})
	}

	pol := sec.Policy{Enabled: true, IntervalS: 120, SSHWindowM: 10, SSHFailThreshold: 20, MonitorUnknownLogin: true}
	if a.Sec != nil {
		pol = a.Sec.LoadPolicy()
	}

	channels, _ := a.DB.ListNotifyChannels()
	chViews := make([]gin.H, 0, len(channels))
	for _, ch := range channels {
		var ev []string
		_ = json.Unmarshal([]byte(ch.EventsJSON), &ev)
		chViews = append(chViews, gin.H{
			"id":           ch.ID,
			"name":         ch.Name,
			"kind":         ch.Kind,
			"enabled":      ch.Enabled,
			"config_mask":  ch.ConfigMask,
			"events":       orEmptySlice(ev),
			"last_sent_at": nullableUnix(ch.LastSentAt),
			"last_error":   ch.LastError,
			"updated_at":   ch.UpdatedAt,
		})
	}

	middleware.OK(c, gin.H{
		"summary": gin.H{
			"total":          len(servers),
			"inspected":      inspected,
			"ok_count":       onlineSec,
			"open_alerts":    openCount,
			"high_alerts":    critCount,
			"fail_total":     failedTotal,
			"pw_exposed":     pwExposedCount,
		},
		"policy":   pol,
		"nodes":    nodeViews,
		"alerts":   alerts,
		"channels": chViews,
	})
}

func nullableUnix(ts int64) any {
	if ts <= 0 {
		return nil
	}
	return ts
}

func orEmptySlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// PUT /api/v1/admin/security/policy
func (a *App) SaveSecurityPolicy(c *gin.Context) {
	var in struct {
		Enabled             bool   `json:"sec_enabled"`
		IntervalS           int    `json:"sec_interval_s"`
		SSHWindowM          int    `json:"sec_ssh_window_m"`
		SSHFailThreshold    int    `json:"sec_ssh_fail_threshold"`
		MonitorUnknownLogin bool   `json:"sec_monitor_unknown_login"`
		TrustedIPs          string `json:"sec_trusted_ips"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		middleware.Fail(c, 1001, "参数错误：请求体须为 JSON")
		return
	}
	if in.IntervalS < 60 || in.IntervalS > 3600 {
		middleware.Fail(c, 1001, "参数错误：安全巡检周期须为 60–3600 秒，避免增加目标机日志扫描压力")
		return
	}
	if in.SSHWindowM < 1 || in.SSHWindowM > 1440 {
		middleware.Fail(c, 1001, "参数错误：统计窗口须为 1–1440 分钟")
		return
	}
	if in.SSHFailThreshold < 3 || in.SSHFailThreshold > 10000 {
		middleware.Fail(c, 1001, "参数错误：爆破判定阈值须为 3–10000")
		return
	}
	if len(in.TrustedIPs) > 2048 {
		middleware.Fail(c, 1001, "参数错误：可信来源列表过长")
		return
	}
	cur, _ := a.DB.GetSettings()
	next := map[string]string{}
	for k, v := range cur {
		next[k] = v
	}
	next["sec_enabled"] = boolStr(in.Enabled)
	next["sec_interval_s"] = itoa(int64(in.IntervalS))
	next["sec_ssh_window_m"] = itoa(int64(in.SSHWindowM))
	next["sec_ssh_fail_threshold"] = itoa(int64(in.SSHFailThreshold))
	next["sec_monitor_unknown_login"] = boolStr(in.MonitorUnknownLogin)
	next["sec_trusted_ips"] = strings.TrimSpace(in.TrustedIPs)
	if err := a.DB.SaveSettings(next); err != nil {
		middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
		return
	}
	if a.Sec != nil {
		a.Sec.Wake()
	}
	a.audit(a.actorOf(c), "sec_policy", "panel", "更新 SSH 安全巡检策略", ipOf(c))
	middleware.OK(c, gin.H{"ok": true})
}

// POST /api/v1/admin/security/patrol?server_id=
func (a *App) RunSecurityPatrol(c *gin.Context) {
	if a.Sec == nil {
		middleware.Fail(c, 1004, "安全巡检服务未就绪")
		return
	}
	sid, _ := strconv.ParseInt(c.Query("server_id"), 10, 64)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	if err := a.Sec.PatrolAll(ctx, sid); err != nil {
		middleware.Fail(c, 2001, "巡检失败："+err.Error())
		return
	}
	a.audit(a.actorOf(c), "sec_patrol", "servers", "手动执行 SSH 安全巡检", ipOf(c))
	middleware.OK(c, gin.H{"ok": true})
}

// POST /api/v1/admin/security/alerts/:id/ack
func (a *App) AckSecurityAlert(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		middleware.Fail(c, 1001, "参数错误：id 非法")
		return
	}
	if err := a.DB.SetSecAlertStatus(id, "ack"); err != nil {
		middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
		return
	}
	a.audit(a.actorOf(c), "sec_alert_ack", "sec_alert:"+itoa(id), "确认安全告警 #"+itoa(id), ipOf(c))
	middleware.OK(c, gin.H{"ok": true})
}

// POST /api/v1/admin/security/alerts/:id/resolve
func (a *App) ResolveSecurityAlert(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		middleware.Fail(c, 1001, "参数错误：id 非法")
		return
	}
	if err := a.DB.SetSecAlertStatus(id, "resolved"); err != nil {
		middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
		return
	}
	a.audit(a.actorOf(c), "sec_alert_resolve", "sec_alert:"+itoa(id), "关闭安全告警 #"+itoa(id), ipOf(c))
	middleware.OK(c, gin.H{"ok": true})
}

var validNotifyKinds = map[string]bool{
	"webhook": true, "telegram": true, "wecom": true, "dingtalk": true, "email": true,
}

func maskNotifyTarget(kind, raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "暂未配置接收地址（待设置）"
	}
	if len(s) <= 12 {
		return "****"
	}
	return s[:8] + "****" + s[len(s)-4:]
}

// POST /api/v1/admin/notify/channels
func (a *App) CreateNotifyChannel(c *gin.Context) {
	var in struct {
		Name    string   `json:"name"`
		Kind    string   `json:"kind"`
		Enabled bool     `json:"enabled"`
		Target  string   `json:"target"`
		Secret  string   `json:"secret"`
		Events  []string `json:"events"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		middleware.Fail(c, 1001, "参数错误：请求体须为 JSON")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 64 {
		middleware.Fail(c, 1001, "参数错误：渠道名称须为 1–64 字符")
		return
	}
	if !validNotifyKinds[in.Kind] {
		middleware.Fail(c, 1001, "参数错误：不支持的通知类型")
		return
	}
	if len(in.Events) == 0 {
		in.Events = []string{"ssh_bruteforce", "ssh_unknown_login", "ssh_maxstartups"}
	}
	cfgPayload, _ := json.Marshal(map[string]string{
		"target": strings.TrimSpace(in.Target),
		"secret": strings.TrimSpace(in.Secret),
	})
	enc, err := crypto.EncryptString(a.Master, string(cfgPayload))
	if err != nil {
		middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
		return
	}
	evJSON, _ := json.Marshal(in.Events)
	now := nowUnix()
	id, err := a.DB.CreateNotifyChannel(&store.NotifyChannel{
		Name:       in.Name,
		Kind:       in.Kind,
		Enabled:    in.Enabled && strings.TrimSpace(in.Target) != "",
		ConfigEnc:  enc,
		ConfigMask: maskNotifyTarget(in.Kind, in.Target),
		EventsJSON: string(evJSON),
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	if err != nil {
		middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
		return
	}
	a.audit(a.actorOf(c), "notify_channel_create", "notify:"+itoa(id), "新增推送模板 "+in.Name, ipOf(c))
	middleware.OK(c, gin.H{"id": id})
}

// PUT /api/v1/admin/notify/channels/:id
func (a *App) UpdateNotifyChannel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		middleware.Fail(c, 1001, "参数错误：id 非法")
		return
	}
	var in struct {
		Name    string   `json:"name"`
		Kind    string   `json:"kind"`
		Enabled bool     `json:"enabled"`
		Target  string   `json:"target"`
		Secret  string   `json:"secret"`
		Events  []string `json:"events"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		middleware.Fail(c, 1001, "参数错误：请求体须为 JSON")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 64 || !validNotifyKinds[in.Kind] {
		middleware.Fail(c, 1001, "参数错误：名称或渠道类型非法")
		return
	}
	if len(in.Events) == 0 {
		in.Events = []string{"ssh_bruteforce", "ssh_unknown_login"}
	}
	evJSON, _ := json.Marshal(in.Events)
	ch := &store.NotifyChannel{
		ID:         id,
		Name:       in.Name,
		Kind:       in.Kind,
		Enabled:    in.Enabled,
		EventsJSON: string(evJSON),
		UpdatedAt:  nowUnix(),
	}
	if strings.TrimSpace(in.Target) != "" || strings.TrimSpace(in.Secret) != "" {
		cfgPayload, _ := json.Marshal(map[string]string{
			"target": strings.TrimSpace(in.Target),
			"secret": strings.TrimSpace(in.Secret),
		})
		enc, err := crypto.EncryptString(a.Master, string(cfgPayload))
		if err != nil {
			middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
			return
		}
		ch.ConfigEnc = enc
		ch.ConfigMask = maskNotifyTarget(in.Kind, in.Target)
	}
	if err := a.DB.UpdateNotifyChannel(ch); err != nil {
		middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
		return
	}
	a.audit(a.actorOf(c), "notify_channel_update", "notify:"+itoa(id), "更新推送模板 "+in.Name, ipOf(c))
	middleware.OK(c, gin.H{"ok": true})
}

// DELETE /api/v1/admin/notify/channels/:id
func (a *App) DeleteNotifyChannel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		middleware.Fail(c, 1001, "参数错误：id 非法")
		return
	}
	if err := a.DB.DeleteNotifyChannel(id); err != nil {
		middleware.AbortCode(c, http.StatusOK, 5000, "服务器内部错误")
		return
	}
	a.audit(a.actorOf(c), "notify_channel_delete", "notify:"+itoa(id), "移除推送模板 #"+itoa(id), ipOf(c))
	middleware.OK(c, gin.H{"ok": true})
}
