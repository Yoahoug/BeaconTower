package sec

import (
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/Yoahoug/BeaconTower/internal/store"
)

func TestParseSecOutputAndTrustedMatching(t *testing.T) {
	sample := `bt_sec_begin=1
bt_ssh_port=22
bt_pw_auth=yes
bt_permit_root=yes
bt_f2b_active=inactive
bt_f2b_banned=0
bt_fail_total=45
bt_ms_drops=3
bt_fail_ip=121.227.31.13|30|root
bt_fail_ip=115.191.38.87|15|hugo
bt_acc=publickey|root|192.168.240.2|Dec 10 20:02:15
bt_acc=password|root|203.0.113.88|Dec 10 20:03:00
bt_sec_end=1`

	matchTrusted := []func(string) bool{
		func(ip string) bool {
			_, cidr, _ := net.ParseCIDR("198.51.100.0/24")
			p := net.ParseIP(ip)
			return p != nil && cidr.Contains(p)
		},
	}

	got := ParseSecOutput(sample, matchTrusted)
	if got.SSHPort != 22 || got.PwAuth != "yes" || got.Fail2banActive != "inactive" {
		t.Fatalf("unexpected baseline parsed: %+v", got)
	}
	if got.FailTotal != 45 || got.MaxStartupsDrops != 3 {
		t.Fatalf("unexpected fail/ms counts: %+v", got)
	}
	if len(got.TopIPs) != 2 || got.TopIPs[0].IP != "121.227.31.13" || got.TopIPs[0].Count != 30 {
		t.Fatalf("unexpected top attackers: %+v", got.TopIPs)
	}
	if len(got.RecentLogins) != 2 {
		t.Fatalf("expected 2 recent logins, got %d", len(got.RecentLogins))
	}
	// Private Docker bridge IP must be treated as trusted, public password login untrusted
	if got.RecentLogins[0].Untrusted {
		t.Fatalf("expected private IP %s to be trusted", got.RecentLogins[0].IP)
	}
	if !got.RecentLogins[1].Untrusted || got.RecentLogins[1].Method != "password" {
		t.Fatalf("expected untrusted password login for 203.0.113.88: %+v", got.RecentLogins[1])
	}
}

func TestEvaluateFindingsAndAlertResolution(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	srvID, err := db.CreateServer(&store.Server{Name: "Rack", Enabled: true, CreatedAt: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	srv, _ := db.GetServer(srvID)

	r := NewRunner(db, nil, nil)
	pol := Policy{
		Enabled:             true,
		IntervalS:           120,
		SSHWindowM:          10,
		SSHFailThreshold:    20,
		MonitorUnknownLogin: true,
	}

	parsed := &ParsedSec{
		SSHPort: 22, PwAuth: "yes", PermitRoot: "yes", Fail2banActive: "inactive",
		FailTotal: 32, MaxStartupsDrops: 2,
		TopIPs: []AttackerIP{{IP: "185.220.101.5", Count: 32, User: "root"}},
	}
	now := time.Now().Unix()
	r.evaluateFindings(srv, parsed, pol, now)

	alerts, err := db.ListSecAlerts(20)
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) != 3 {
		t.Fatalf("expected 3 alerts (bruteforce, maxstartups, pw_exposed), got %d: %+v", len(alerts), alerts)
	}

	// Simulate attack calming down & password auth hardened: open alerts must auto-resolve cleanly
	clean := &ParsedSec{SSHPort: 22, PwAuth: "no", PermitRoot: "without-password", Fail2banActive: "active"}
	r.evaluateFindings(srv, clean, pol, now+60)
	alerts, _ = db.ListSecAlerts(20)
	for _, a := range alerts {
		if a.Status != "resolved" {
			t.Fatalf("expected alert %s to auto-resolve, got %s", a.Rule, a.Status)
		}
	}
}
