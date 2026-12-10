package sec

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Yoahoug/BeaconTower/internal/crypto"
	"github.com/Yoahoug/BeaconTower/internal/geoip"
	"github.com/Yoahoug/BeaconTower/internal/sshx"
	"github.com/Yoahoug/BeaconTower/internal/store"
)

// Policy 可配置的安全巡检模板（精简务实：专注 SSH 爆破、异常登录与暴露基线，不做远程修复）。
type Policy struct {
	Enabled             bool     `json:"sec_enabled"`
	IntervalS           int      `json:"sec_interval_s"`
	SSHWindowM          int      `json:"sec_ssh_window_m"`
	SSHFailThreshold    int      `json:"sec_ssh_fail_threshold"`
	MonitorUnknownLogin bool     `json:"sec_monitor_unknown_login"`
	TrustedIPsRaw       string   `json:"sec_trusted_ips"`
	TrustedNets         []net.IP `json:"-"`
}

type AttackerIP struct {
	IP     string `json:"ip"`
	Count  int    `json:"count"`
	User   string `json:"user,omitempty"`
	Region string `json:"region,omitempty"`
}

type LoginEvent struct {
	Method string `json:"method"` // publickey | password | wtmp
	User   string `json:"user"`
	IP     string `json:"ip"`
	Time   string `json:"time"`
	Region string `json:"region,omitempty"`
	Untrusted bool `json:"untrusted,omitempty"`
}

// secScript 严格只读且行上限受控的 SSH 安全巡检脚本：
// 优先读 auth.log/secure 末尾 1500 行，无文本日志时退回受限 4s timeout 的 journalctl -n 600，
// 绝不全量扫历史 systemd journal，在目标机单次 awk 完成聚合以消除额外负载与带宽开销。
const secScript = `echo bt_sec_begin=1
ssh_port=22
pw_auth=unknown
permit_root=unknown
if command -v sshd >/dev/null 2>&1; then
  cfg=$(sshd -T 2>/dev/null | grep -E '^(port|passwordauthentication|permitrootlogin) ' || true)
  p=$(printf "%s\n" "$cfg" | awk '$1=="port"{print $2; exit}')
  pa=$(printf "%s\n" "$cfg" | awk '$1=="passwordauthentication"{print $2; exit}')
  pr=$(printf "%s\n" "$cfg" | awk '$1=="permitrootlogin"{print $2; exit}')
  [ -n "$p" ] && ssh_port=$p
  [ -n "$pa" ] && pw_auth=$pa
  [ -n "$pr" ] && permit_root=$pr
fi
if [ "$pw_auth" = "unknown" ] && [ -r /etc/ssh/sshd_config ]; then
  pa=$(grep -hiE '^\s*PasswordAuthentication\s+' /etc/ssh/sshd_config /etc/ssh/sshd_config.d/*.conf 2>/dev/null | tail -1 | awk '{print tolower($2)}')
  [ -n "$pa" ] && pw_auth=$pa
fi
echo bt_ssh_port=$ssh_port
echo bt_pw_auth=$pw_auth
echo bt_permit_root=$permit_root

f2b=inactive
f2b_banned=0
if command -v fail2ban-client >/dev/null 2>&1; then
  if systemctl is-active fail2ban >/dev/null 2>&1; then
    f2b=active
    f2b_banned=$(fail2ban-client status sshd 2>/dev/null | awk -F: '/Currently banned/{gsub(/[^0-9]/,"",$2); print $2+0; exit}')
    [ -z "$f2b_banned" ] && f2b_banned=0
  fi
fi
echo bt_f2b_active=$f2b
echo bt_f2b_banned=$f2b_banned

LOGS=""
if [ -r /var/log/auth.log ]; then
  LOGS=$(tail -n 1500 /var/log/auth.log 2>/dev/null || true)
elif [ -r /var/log/secure ]; then
  LOGS=$(tail -n 1500 /var/log/secure 2>/dev/null || true)
elif command -v journalctl >/dev/null 2>&1; then
  LOGS=$(timeout 4 journalctl -u ssh -u sshd -n 600 --no-pager -q 2>/dev/null || true)
fi

if [ -n "$LOGS" ]; then
  printf "%s\n" "$LOGS" | awk '
    /MaxStartups|drop connection/ { ms++ }
    /(Failed|Invalid user|maximum authentication|Connection closed by authenticating user)/ {
      ft++
      ip=""; usr=""
      for (i=1; i<=NF; i++) {
        if ($i=="from" && i<NF) { ip=$(i+1) }
        if (($i=="user" || $i=="for") && i<NF && $(i+1)!="invalid") { usr=$(i+1) }
      }
      if (ip ~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$/) {
        fc[ip]++
        if (usr != "" && fu[ip] == "") fu[ip]=usr
      }
    }
    /Accepted (publickey|password|keyboard-interactive)/ {
      m=""; u=""; ip="";
      for (i=1; i<=NF; i++) {
        if ($i=="Accepted" && i<NF) m=$(i+1)
        if ($i=="for" && i<NF) u=$(i+1)
        if ($i=="from" && i<NF) ip=$(i+1)
      }
      t=$1" "$2" "$3
      if (ip ~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$/) {
        acc[na++] = m "|" u "|" ip "|" t
      }
    }
    END {
      print "bt_fail_total=" (ft+0)
      print "bt_ms_drops=" (ms+0)
      for (ip in fc) print "bt_fail_ip=" ip "|" fc[ip] "|" fu[ip]
      start = (na > 8 ? na - 8 : 0)
      for (k=start; k<na; k++) print "bt_acc=" acc[k]
    }
  '
else
  echo bt_fail_total=0
  echo bt_ms_drops=0
fi
echo bt_sec_end=1`

// Runner 定期或按需执行各托管节点只读 SSH 安全巡检。
type Runner struct {
	DB       *store.DB
	Master   []byte
	Pool     *sshx.Pool
	mu       sync.Mutex
	running  atomic.Bool
	wakeCh   chan struct{}
	stop     chan struct{}
	stopped  chan struct{}
}

func NewRunner(db *store.DB, master []byte, pool *sshx.Pool) *Runner {
	return &Runner{
		DB:      db,
		Master:  master,
		Pool:    pool,
		wakeCh:  make(chan struct{}, 1),
		stop:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
}

func (r *Runner) Start() {
	go r.loop()
}

func (r *Runner) Stop() {
	close(r.stop)
	<-r.stopped
}

func (r *Runner) Wake() {
	select {
	case r.wakeCh <- struct{}{}:
	default:
	}
}

func (r *Runner) loop() {
	defer close(r.stopped)
	// 启动后稍延迟 6s 让主指标收集器先完成首次握手建池，避免冷启动争抢连接
	select {
	case <-time.After(6 * time.Second):
	case <-r.stop:
		return
	}
	for {
		p := r.LoadPolicy()
		if p.Enabled {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			_ = r.PatrolAll(ctx, 0)
			cancel()
		}
		iv := time.Duration(p.IntervalS) * time.Second
		if iv < 60*time.Second {
			iv = 60 * time.Second
		}
		timer := time.NewTimer(iv)
		select {
		case <-r.stop:
			timer.Stop()
			return
		case <-r.wakeCh:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (r *Runner) LoadPolicy() Policy {
	s, _ := r.DB.GetSettings()
	p := Policy{
		Enabled:             s["sec_enabled"] != "false",
		IntervalS:           clampIntVal(s["sec_interval_s"], 120, 60, 3600),
		SSHWindowM:          clampIntVal(s["sec_ssh_window_m"], 10, 1, 1440),
		SSHFailThreshold:    clampIntVal(s["sec_ssh_fail_threshold"], 20, 3, 10000),
		MonitorUnknownLogin: s["sec_monitor_unknown_login"] != "false",
		TrustedIPsRaw:       strings.TrimSpace(s["sec_trusted_ips"]),
	}
	return p
}

func clampIntVal(raw string, def, lo, hi int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return def
	}
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}

// PatrolAll 对全部启用节点（或指定 targetID）执行只读 SSH 安全巡检。
func (r *Runner) PatrolAll(ctx context.Context, targetID int64) error {
	if !r.running.CompareAndSwap(false, true) {
		return nil
	}
	defer r.running.Store(false)

	r.mu.Lock()
	defer r.mu.Unlock()

	servers, err := r.DB.ListServers()
	if err != nil {
		return err
	}
	settings, _ := r.DB.GetSettings()
	strict := settings["strict_host_key"] == "true"
	policy := r.LoadPolicy()
	trustedMatchers := buildTrustedMatchers(policy.TrustedIPsRaw, servers, r.DB)

	var wg sync.WaitGroup
	// 最多 4 并发避免突发占用过多宿主带宽/描述符
	sem := make(chan struct{}, 4)
	for _, srv := range servers {
		if !srv.Enabled {
			continue
		}
		if targetID > 0 && srv.ID != targetID {
			continue
		}
		wg.Add(1)
		go func(s *store.Server) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			r.patrolOne(ctx, s, policy, strict, trustedMatchers)
		}(srv)
	}
	wg.Wait()
	return nil
}

func (r *Runner) patrolOne(ctx context.Context, srv *store.Server, policy Policy, strict bool, trusted []func(string) bool) {
	pctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()

	var rawOut string
	var runErr error

	if srv.IsSelf {
		// 本机节点先尝试读取已录入宿主凭据（若可用则复用池），否则本地 sh 执行
		rawOut, runErr = runLocalSecScript(pctx)
	} else {
		cred, err := r.DB.GetCredential(srv.ID)
		if err != nil || cred == nil || cred.Host == "" || cred.Host == "local" {
			return
		}
		sshCred, err := decryptSSHCred(cred, r.Master)
		if err != nil {
			r.saveFail(srv.ID, "凭据解密失败")
			return
		}
		var res *sshx.RunResult
		res, runErr = r.Pool.RunScript(pctx, srv.ID, sshCred, cred.HostKeyFP, strict, secScript)
		if res != nil {
			rawOut = res.Out
		}
	}

	if runErr != nil {
		r.saveFail(srv.ID, runErr.Error())
		return
	}

	parsed := ParseSecOutput(rawOut, trusted)
	now := time.Now().Unix()

	topJSON, _ := json.Marshal(parsed.TopIPs)
	accJSON, _ := json.Marshal(parsed.RecentLogins)

	st := &store.SecStatus{
		ServerID:         srv.ID,
		CheckedAt:        now,
		OK:               true,
		SSHPort:          parsed.SSHPort,
		PwAuth:           parsed.PwAuth,
		PermitRoot:       parsed.PermitRoot,
		Fail2banActive:   parsed.Fail2banActive,
		Fail2banBanned:   parsed.Fail2banBanned,
		FailCount:        parsed.FailTotal,
		MaxStartupsDrops: parsed.MaxStartupsDrops,
		TopIPsJSON:       string(topJSON),
		RecentLoginsJSON: string(accJSON),
	}
	if err := r.DB.UpsertSecStatus(st); err != nil {
		log.Printf("[sec] save sec_status %d: %v", srv.ID, err)
	}

	r.evaluateFindings(srv, parsed, policy, now)
}

func (r *Runner) saveFail(serverID int64, msg string) {
	if len(msg) > 220 {
		msg = msg[:220]
	}
	_ = r.DB.UpsertSecStatus(&store.SecStatus{
		ServerID:  serverID,
		CheckedAt: time.Now().Unix(),
		OK:        false,
		Err:       msg,
		PwAuth:    "unknown",
		PermitRoot: "unknown",
		Fail2banActive: "unknown",
		TopIPsJSON: "[]",
		RecentLoginsJSON: "[]",
	})
}

func (r *Runner) evaluateFindings(srv *store.Server, parsed *ParsedSec, policy Policy, now int64) {
	active := map[string]bool{}
	emitAlert := func(rule, severity, target, observed, detail string, evidence []string) {
		active[rule+"|"+target] = true
		evJSON, _ := json.Marshal(evidence)
		_ = r.DB.UpsertSecAlert(&store.SecAlert{
			ServerID:     srv.ID,
			Rule:         rule,
			Severity:     severity,
			Target:       target,
			Observed:     observed,
			Detail:       detail,
			EvidenceJSON: string(evJSON),
			FirstSeen:    now,
			LastSeen:     now,
		})
	}

	// 1. SSH 暴力破解检测（按阈值判定，优先标注高频攻击来源 IP）
	if parsed.FailTotal >= policy.SSHFailThreshold {
		sev := "high"
		if parsed.FailTotal >= policy.SSHFailThreshold*3 {
			sev = "critical"
		}
		var ev []string
		topDesc := "多个来源"
		if len(parsed.TopIPs) > 0 {
			top := parsed.TopIPs[0]
			topDesc = top.IP
			if top.Region != "" {
				topDesc += " (" + top.Region + ")"
			}
			for _, ip := range parsed.TopIPs {
				line := fmt.Sprintf("%s 失败 %d 次", ip.IP, ip.Count)
				if ip.Region != "" {
					line += " · " + ip.Region
				}
				if ip.User != "" {
					line += " · 探测用户 " + ip.User
				}
				ev = append(ev, line)
			}
		}
		emitAlert(
			"ssh_bruteforce",
			sev,
			"登录认证",
			fmt.Sprintf("近期累计 %d 次失败尝试", parsed.FailTotal),
			fmt.Sprintf("节点「%s」最近检测到频繁的异常密码/登录探测（主要来源：%s），已超过告警阈值 %d 次", srv.Name, topDesc, policy.SSHFailThreshold),
			ev,
		)
	}

	// 2. MaxStartups 握手限流检测（解释如 Rack 一类 SSH 连接超时的根因）
	if parsed.MaxStartupsDrops > 0 {
		emitAlert(
			"ssh_maxstartups",
			"high",
			"并发连接队列",
			fmt.Sprintf("发现 %d 次握手拥塞丢弃", parsed.MaxStartupsDrops),
			fmt.Sprintf("节点「%s」同时涌入过多未完成认证的连接，已触发系统并发上限保护，合法管理员登录也可能超时断连", srv.Name),
			[]string{fmt.Sprintf("最近巡检记录到 %d 次登录握手因并发队列满被直接丢弃", parsed.MaxStartupsDrops)},
		)
	}

	// 3. SSH 异常成功登录检测（不在可信名单的源 IP，或外网密码直登成功）
	if policy.MonitorUnknownLogin {
		hasAllowlist := strings.TrimSpace(policy.TrustedIPsRaw) != ""
		var bad []LoginEvent
		for _, ev := range parsed.RecentLogins {
			if !ev.Untrusted {
				continue
			}
			// 若未手工填可信 IP 白名单，仅对高风险的公网 password 方式登录告警；
			// 若已配白名单，对所有白名单之外源 IP 的成功登录均告警。
			if hasAllowlist || ev.Method == "password" {
				bad = append(bad, ev)
			}
		}
		if len(bad) > 0 {
			first := bad[0]
			sev := "high"
			if first.Method == "password" {
				sev = "critical"
			}
			loginMethodCN := func(m string) string {
				switch m {
				case "password":
					return "密码登录"
				case "publickey":
					return "密钥登录"
				default:
					return "远程登录"
				}
			}
			var evLines []string
			for _, b := range bad {
				reg := ""
				if b.Region != "" {
					reg = " (" + b.Region + ")"
				}
				evLines = append(evLines, fmt.Sprintf("[%s] 账户 %s 通过%s成功连入（来源 %s%s）", b.Time, b.User, loginMethodCN(b.Method), b.IP, reg))
			}
			emitAlert(
				"ssh_unknown_login",
				sev,
				first.IP,
				fmt.Sprintf("%s @ %s (%s)", first.User, first.IP, loginMethodCN(first.Method)),
				fmt.Sprintf("节点「%s」检测到非常用来源成功登录（方式：%s，来源：%s），请确认是否为本人操作", srv.Name, loginMethodCN(first.Method), first.IP),
				evLines,
			)
		}
	}

	// 4. 暴露风险检查（公网节点开启密码登录且无防爆破保护）
	if !srv.IsSelf && parsed.PwAuth == "yes" && parsed.Fail2banActive != "active" {
		yesNoCN := func(v string) string {
			switch v {
			case "yes", "active":
				return "已开启"
			case "no", "inactive":
				return "未启用"
			case "prohibit-password", "without-password":
				return "仅限密钥"
			default:
				return "未知"
			}
		}
		emitAlert(
			"ssh_pw_exposed",
			"medium",
			"密码登录保护",
			"允许密码直登 · 未启用防爆破保护",
			fmt.Sprintf("节点「%s」当前允许公网密码直登且未开启自动拉黑防护，建议切换为纯密钥认证或加强防护", srv.Name),
			[]string{fmt.Sprintf("密码登录：%s · 管理员直登：%s · 防爆破拦截：%s", yesNoCN(parsed.PwAuth), yesNoCN(parsed.PermitRoot), yesNoCN(parsed.Fail2banActive))},
		)
	}

	_ = r.DB.ResolveSecAlertsAbsent(srv.ID, active)
}

// ParsedSec 单次安全脚本解析结果。
type ParsedSec struct {
	SSHPort          int
	PwAuth           string
	PermitRoot       string
	Fail2banActive   string
	Fail2banBanned   int
	FailTotal        int
	MaxStartupsDrops int
	TopIPs           []AttackerIP
	RecentLogins     []LoginEvent
}

// ParseSecOutput 解析安全巡检脚本输出，带 GeoIP 归属地与白名单匹配。
func ParseSecOutput(out string, trusted []func(string) bool) *ParsedSec {
	res := &ParsedSec{
		SSHPort:        22,
		PwAuth:         "unknown",
		PermitRoot:     "unknown",
		Fail2banActive: "unknown",
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch k {
		case "bt_ssh_port":
			if p, err := strconv.Atoi(v); err == nil && p > 0 && p <= 65535 {
				res.SSHPort = p
			}
		case "bt_pw_auth":
			res.PwAuth = strings.ToLower(strings.TrimSpace(v))
		case "bt_permit_root":
			res.PermitRoot = strings.ToLower(strings.TrimSpace(v))
		case "bt_f2b_active":
			res.Fail2banActive = strings.ToLower(strings.TrimSpace(v))
		case "bt_f2b_banned":
			res.Fail2banBanned, _ = strconv.Atoi(strings.TrimSpace(v))
		case "bt_fail_total":
			res.FailTotal, _ = strconv.Atoi(strings.TrimSpace(v))
		case "bt_ms_drops":
			res.MaxStartupsDrops, _ = strconv.Atoi(strings.TrimSpace(v))
		case "bt_fail_ip":
			parts := strings.Split(v, "|")
			if len(parts) >= 2 {
				ip := strings.TrimSpace(parts[0])
				cnt, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
				usr := ""
				if len(parts) >= 3 {
					usr = strings.TrimSpace(parts[2])
				}
				if ip != "" && cnt > 0 {
					res.TopIPs = append(res.TopIPs, AttackerIP{
						IP:     ip,
						Count:  cnt,
						User:   usr,
						Region: regionText(ip),
					})
				}
			}
		case "bt_acc":
			parts := strings.Split(v, "|")
			if len(parts) >= 3 {
				method := strings.TrimSpace(parts[0])
				usr := strings.TrimSpace(parts[1])
				ip := strings.TrimSpace(parts[2])
				t := ""
				if len(parts) >= 4 {
					t = strings.TrimSpace(parts[3])
				}
				if ip != "" {
					res.RecentLogins = append(res.RecentLogins, LoginEvent{
						Method:    method,
						User:      usr,
						IP:        ip,
						Time:      t,
						Region:    regionText(ip),
						Untrusted: !isTrusted(ip, trusted),
					})
				}
			}
		}
	}
	sort.Slice(res.TopIPs, func(i, j int) bool {
		return res.TopIPs[i].Count > res.TopIPs[j].Count
	})
	if len(res.TopIPs) > 6 {
		res.TopIPs = res.TopIPs[:6]
	}
	return res
}

func regionText(ip string) string {
	g := geoip.Lookup(ip)
	if g == nil {
		return ""
	}
	return geoip.RegionText(g)
}

func isTrusted(ipStr string, matchers []func(string) bool) bool {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	// 回环及内网桥接地址（如 Docker 容器网桥）不视作公网陌生入侵
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	for _, fn := range matchers {
		if fn(ipStr) {
			return true
		}
	}
	return false
}

func buildTrustedMatchers(raw string, servers []*store.Server, db *store.DB) []func(string) bool {
	var out []func(string) bool
	addToken := func(tok string) {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			return
		}
		if _, cidr, err := net.ParseCIDR(tok); err == nil {
			out = append(out, func(s string) bool {
				p := net.ParseIP(strings.TrimSpace(s))
				return p != nil && cidr.Contains(p)
			})
			return
		}
		if target := net.ParseIP(tok); target != nil {
			out = append(out, func(s string) bool {
				p := net.ParseIP(strings.TrimSpace(s))
				return p != nil && p.Equal(target)
			})
		}
	}
	for _, tok := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '\n' || r == '\r' || r == ' ' || r == ';'
	}) {
		addToken(tok)
	}
	// 自动把已纳管节点公网 IP 及宿主机地址加入信任参考（避免面板自己触发陌生登录误报）
	for _, s := range servers {
		if p, _ := db.GetProfile(s.ID); p != nil && p.PublicIP != "" {
			addToken(p.PublicIP)
		}
		if c, _ := db.GetCredential(s.ID); c != nil && c.Host != "" && c.Host != "local" {
			addToken(c.Host)
		}
	}
	return out
}

func runLocalSecScript(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "sh", "-s")
	cmd.Stdin = strings.NewReader(secScript)
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return "", err
	}
	return string(out), nil
}

func decryptSSHCred(c *store.Credential, master []byte) (*sshx.Cred, error) {
	var pw, key, pp string
	var err error
	if len(c.PasswordEnc) > 0 {
		if pw, err = crypto.DecryptString(master, c.PasswordEnc); err != nil {
			return nil, err
		}
	}
	if len(c.PrivateKeyEnc) > 0 {
		if key, err = crypto.DecryptString(master, c.PrivateKeyEnc); err != nil {
			return nil, err
		}
	}
	if len(c.PassphraseEnc) > 0 {
		if pp, err = crypto.DecryptString(master, c.PassphraseEnc); err != nil {
			return nil, err
		}
	}
	return &sshx.Cred{
		Host: c.Host, Port: c.Port, Username: c.Username,
		AuthType: c.AuthType, Password: pw, PrivateKey: key, Passphrase: pp,
	}, nil
}
