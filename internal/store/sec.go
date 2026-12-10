package store

import (
	"database/sql"
	"encoding/json"
)

// SecStatus 单台节点的只读 SSH 安全巡检最新快照。
type SecStatus struct {
	ServerID         int64  `json:"server_id"`
	CheckedAt        int64  `json:"checked_at"`
	OK               bool   `json:"ok"`
	Err              string `json:"err"`
	SSHPort          int    `json:"ssh_port"`
	PwAuth           string `json:"pw_auth"`
	PermitRoot       string `json:"permit_root"`
	Fail2banActive   string `json:"fail2ban_active"`
	Fail2banBanned   int    `json:"fail2ban_banned"`
	FailCount        int    `json:"fail_count"`
	MaxStartupsDrops int    `json:"maxstartups_drops"`
	TopIPsJSON       string `json:"top_ips_json"`
	RecentLoginsJSON string `json:"recent_logins_json"`
}

// SecAlert 安全巡检告警记录（纯观测/汇报，不做远程自动变更）。
type SecAlert struct {
	ID           int64  `json:"id"`
	ServerID     int64  `json:"server_id"`
	Rule         string `json:"rule"`     // ssh_bruteforce | ssh_unknown_login | ssh_maxstartups | ssh_pw_exposed
	Severity     string `json:"severity"` // critical | high | medium | low
	Target       string `json:"target"`
	Observed     string `json:"observed"`
	Detail       string `json:"detail"`
	EvidenceJSON string `json:"evidence_json"`
	Status       string `json:"status"` // open | ack | resolved
	FirstSeen    int64  `json:"first_seen"`
	LastSeen     int64  `json:"last_seen"`
	Count        int    `json:"count"`
}

// NotifyChannel 告警推送渠道预留模板（敏感配置 AES-256-GCM 密文落库）。
type NotifyChannel struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"` // webhook | telegram | wecom | dingtalk | email
	Enabled    bool   `json:"enabled"`
	ConfigEnc  []byte `json:"-"`
	ConfigMask string `json:"config_mask"`
	EventsJSON string `json:"events_json"`
	LastSentAt int64  `json:"last_sent_at"`
	LastError  string `json:"last_error"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
}

func (db *DB) UpsertSecStatus(st *SecStatus) error {
	okInt := 0
	if st.OK {
		okInt = 1
	}
	_, err := db.SQL.Exec(`
		INSERT INTO sec_status(
			server_id, checked_at, ok, err, ssh_port, pw_auth, permit_root,
			fail2ban_active, fail2ban_banned, fail_count, maxstartups_drops,
			top_ips_json, recent_logins_json
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(server_id) DO UPDATE SET
			checked_at=excluded.checked_at,
			ok=excluded.ok,
			err=excluded.err,
			ssh_port=excluded.ssh_port,
			pw_auth=excluded.pw_auth,
			permit_root=excluded.permit_root,
			fail2ban_active=excluded.fail2ban_active,
			fail2ban_banned=excluded.fail2ban_banned,
			fail_count=excluded.fail_count,
			maxstartups_drops=excluded.maxstartups_drops,
			top_ips_json=excluded.top_ips_json,
			recent_logins_json=excluded.recent_logins_json`,
		st.ServerID, st.CheckedAt, okInt, st.Err, st.SSHPort, st.PwAuth, st.PermitRoot,
		st.Fail2banActive, st.Fail2banBanned, st.FailCount, st.MaxStartupsDrops,
		defaultJSON(st.TopIPsJSON, "[]"), defaultJSON(st.RecentLoginsJSON, "[]"),
	)
	return err
}

func defaultJSON(v, fallback string) string {
	if v == "" || !json.Valid([]byte(v)) {
		return fallback
	}
	return v
}

func (db *DB) ListSecStatus() ([]SecStatus, error) {
	rows, err := db.SQL.Query(`
		SELECT server_id, checked_at, ok, COALESCE(err,''), ssh_port, COALESCE(pw_auth,'unknown'),
		       COALESCE(permit_root,'unknown'), COALESCE(fail2ban_active,'unknown'), fail2ban_banned,
		       fail_count, maxstartups_drops, COALESCE(top_ips_json,'[]'), COALESCE(recent_logins_json,'[]')
		FROM sec_status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SecStatus
	for rows.Next() {
		var s SecStatus
		var okInt int
		if err := rows.Scan(&s.ServerID, &s.CheckedAt, &okInt, &s.Err, &s.SSHPort, &s.PwAuth, &s.PermitRoot,
			&s.Fail2banActive, &s.Fail2banBanned, &s.FailCount, &s.MaxStartupsDrops,
			&s.TopIPsJSON, &s.RecentLoginsJSON); err != nil {
			return nil, err
		}
		s.OK = okInt != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

// UpsertSecAlert 插入或聚合同 (server_id, rule, target) 的最新告警。
// 仅在原告警已解决（resolved）时重新开启为 open；若处于 ack 则保留 ack 但更新计数与最近时间。
func (db *DB) UpsertSecAlert(a *SecAlert) error {
	var id int64
	var curStatus string
	err := db.SQL.QueryRow(`SELECT id, status FROM sec_alert WHERE server_id=? AND rule=? AND target=?`,
		a.ServerID, a.Rule, a.Target).Scan(&id, &curStatus)
	ev := defaultJSON(a.EvidenceJSON, "[]")
	if err == sql.ErrNoRows {
		_, err = db.SQL.Exec(`
			INSERT INTO sec_alert(server_id, rule, severity, target, observed, detail, evidence_json, status, first_seen, last_seen, count)
			VALUES (?,?,?,?,?,?,?,'open',?,?,1)`,
			a.ServerID, a.Rule, a.Severity, a.Target, a.Observed, a.Detail, ev, a.FirstSeen, a.LastSeen)
		return err
	}
	if err != nil {
		return err
	}
	nextStatus := curStatus
	if curStatus == "resolved" {
		nextStatus = "open"
	}
	_, err = db.SQL.Exec(`
		UPDATE sec_alert SET severity=?, observed=?, detail=?, evidence_json=?, status=?, last_seen=?, count=count+1
		WHERE id=?`,
		a.Severity, a.Observed, a.Detail, ev, nextStatus, a.LastSeen, id)
	return err
}

// ResolveSecRuleTarget 将某台节点下某规则不再命中的 open 告警收敛为 resolved（ack 保持由管理员确认状态）。
func (db *DB) ResolveSecAlertsAbsent(serverID int64, activeKeys map[string]bool) error {
	rows, err := db.SQL.Query(`SELECT id, rule, target FROM sec_alert WHERE server_id=? AND status='open'`, serverID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var resolveIDs []int64
	for rows.Next() {
		var id int64
		var rule, target string
		if err := rows.Scan(&id, &rule, &target); err != nil {
			continue
		}
		if !activeKeys[rule+"|"+target] {
			resolveIDs = append(resolveIDs, id)
		}
	}
	for _, id := range resolveIDs {
		_, _ = db.SQL.Exec(`UPDATE sec_alert SET status='resolved' WHERE id=?`, id)
	}
	return nil
}

func (db *DB) ListSecAlerts(limit int) ([]SecAlert, error) {
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	rows, err := db.SQL.Query(`
		SELECT id, server_id, rule, severity, target, COALESCE(observed,''), COALESCE(detail,''),
		       COALESCE(evidence_json,'[]'), status, first_seen, last_seen, count
		FROM sec_alert
		ORDER BY CASE status WHEN 'open' THEN 0 WHEN 'ack' THEN 1 ELSE 2 END, last_seen DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SecAlert
	for rows.Next() {
		var a SecAlert
		if err := rows.Scan(&a.ID, &a.ServerID, &a.Rule, &a.Severity, &a.Target, &a.Observed,
			&a.Detail, &a.EvidenceJSON, &a.Status, &a.FirstSeen, &a.LastSeen, &a.Count); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (db *DB) SetSecAlertStatus(id int64, status string) error {
	_, err := db.SQL.Exec(`UPDATE sec_alert SET status=? WHERE id=?`, status, id)
	return err
}

func (db *DB) ListNotifyChannels() ([]NotifyChannel, error) {
	rows, err := db.SQL.Query(`
		SELECT id, name, kind, enabled, COALESCE(config_mask,''), COALESCE(events_json,'[]'),
		       last_sent_at, COALESCE(last_error,''), created_at, updated_at
		FROM notify_channel ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NotifyChannel
	for rows.Next() {
		var c NotifyChannel
		var en int
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &en, &c.ConfigMask, &c.EventsJSON,
			&c.LastSentAt, &c.LastError, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Enabled = en != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (db *DB) CreateNotifyChannel(c *NotifyChannel) (int64, error) {
	en := 0
	if c.Enabled {
		en = 1
	}
	res, err := db.SQL.Exec(`
		INSERT INTO notify_channel(name, kind, enabled, config_enc, config_mask, events_json, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?)`,
		c.Name, c.Kind, en, c.ConfigEnc, c.ConfigMask, defaultJSON(c.EventsJSON, "[]"), c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) UpdateNotifyChannel(c *NotifyChannel) error {
	en := 0
	if c.Enabled {
		en = 1
	}
	if len(c.ConfigEnc) > 0 {
		_, err := db.SQL.Exec(`
			UPDATE notify_channel SET name=?, kind=?, enabled=?, config_enc=?, config_mask=?, events_json=?, updated_at=?
			WHERE id=?`,
			c.Name, c.Kind, en, c.ConfigEnc, c.ConfigMask, defaultJSON(c.EventsJSON, "[]"), c.UpdatedAt, c.ID)
		return err
	}
	_, err := db.SQL.Exec(`
		UPDATE notify_channel SET name=?, kind=?, enabled=?, events_json=?, updated_at=?
		WHERE id=?`,
		c.Name, c.Kind, en, defaultJSON(c.EventsJSON, "[]"), c.UpdatedAt, c.ID)
	return err
}

func (db *DB) DeleteNotifyChannel(id int64) error {
	_, err := db.SQL.Exec(`DELETE FROM notify_channel WHERE id=?`, id)
	return err
}
