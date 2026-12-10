package collector

import (
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yoahoug/BeaconTower/internal/config"
	"github.com/Yoahoug/BeaconTower/internal/store"
)

// TestTickSlowNodeDoesNotBlockFastNodes 回归：单台慢/死节点卡死时不得阻塞同轮
// 快节点的落库与 SSE 推流，且慢节点仍在 inFlight 时次轮自动跳过重入不堆积。
func TestTickSlowNodeDoesNotBlockFastNodes(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	now := time.Now().Unix()
	fastID, err := db.CreateServer(&store.Server{Name: "fast-node", Enabled: true, CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	slowID, err := db.CreateServer(&store.Server{Name: "slow-node", Enabled: true, CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}

	c := New(&config.Config{CollectInterval: 10}, db, nil)
	c.grace = 120 * time.Millisecond

	ch, unsub := c.Subscribe()
	defer unsub()

	releaseSlow := make(chan struct{})
	var fastCalls, slowCalls atomic.Int32

	fn := func(srv *store.Server, ts int64, _ map[string]string, _ bool) {
		if srv.ID == fastID {
			fastCalls.Add(1)
			c.applySampleAt(srv, nil, &DialResult{Raw: &RawSample{CpuTotal: 100, CpuIdle: 50, MemTotal: 1024, MemUsed: 512}}, ts, time.Now())
			return
		}
		if srv.ID == slowID {
			slowCalls.Add(1)
			<-releaseSlow
			c.markFail(srv.ID, "连接超时", time.Now().Unix())
		}
	}

	start := time.Now()
	c.tickWithCollector(fn)
	if elapsed := time.Since(start); elapsed > 600*time.Millisecond {
		t.Fatalf("快节点本轮应按 grace 上限及时结束，实际耗时 %v", elapsed)
	}

	// 验证快节点已立即可用且触发首次广播
	select {
	case snap := <-ch:
		if online, _ := snap.Summary["online"].(int); online != 1 {
			t.Fatalf("快节点应已在线，实际 Summary=%+v", snap.Summary)
		}
	case <-time.After(time.Second):
		t.Fatal("快节点完成后未收到广播快照")
	}

	// 慢节点尚未放行前再跑一轮：快节点正常递增，慢节点应被 inFlight 跳过
	c.tickWithCollector(fn)
	if fastCalls.Load() != 2 {
		t.Fatalf("快节点应执行 2 次，实际 %d", fastCalls.Load())
	}
	if slowCalls.Load() != 1 {
		t.Fatalf("慢节点未完成前不应重入，实际调用 %d 次", slowCalls.Load())
	}
	// 排空第 2 轮广播，避免下方的等待误消费第 2 轮快照导致竞争
	for len(ch) > 0 {
		<-ch
	}

	// 放行慢节点：结束后应自动补交落库与推流
	close(releaseSlow)
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("慢节点结束后应补交广播")
	}
	// 清空后下一轮应允许慢节点重试（等待 slow inFlight 释放微窗口）
	deadline := time.Now().Add(time.Second)
	for {
		c.flightMu.Lock()
		busy := c.inFlight[slowID]
		c.flightMu.Unlock()
		if !busy || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.tickWithCollector(fn)
	if slowCalls.Load() != 2 {
		t.Fatalf("慢节点完成后次轮应恢复重试，实际调用 %d 次", slowCalls.Load())
	}
}

// TestSnapshotDynamicStaleThreshold 验证 interval_s 设为 120s 时，90s 前的样本仍判在线
// （旧实现硬编码 < 60s 会误判离线）。
func TestSnapshotDynamicStaleThreshold(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	now := time.Now().Unix()
	id, err := db.CreateServer(&store.Server{Name: "slow-interval-node", Enabled: true, CreatedAt: now - 200})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertLatest(&store.Metric{
		ServerID: id, Ts: now - 90, Status: "online", CpuPct: 12.5,
	}); err != nil {
		t.Fatal(err)
	}

	c := New(&config.Config{CollectInterval: 120}, db, nil)
	c.rebuildSnapshot()
	snap := c.SnapshotNow()
	if online, _ := snap.Summary["online"].(int); online != 1 {
		t.Fatalf("interval=120s 下 90s 前样本应仍在线，实际 Summary=%+v", snap.Summary)
	}
	if iv, _ := snap.Summary["interval_s"].(int64); iv != 120 {
		t.Fatalf("Summary.interval_s 应为 120，实际 %+v", snap.Summary["interval_s"])
	}
}

// TestMarkFailPreservesLastSuccessAt 回归：采集失败写入错误时不得清空历史 last_success_at。
func TestMarkFailPreservesLastSuccessAt(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	now := time.Now().Unix()
	id, err := db.CreateServer(&store.Server{Name: "cred-node", Enabled: true, CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertCredential(&store.Credential{
		ServerID: id, Host: "10.0.0.2", Port: 22, Username: "root", AuthType: "password",
	}); err != nil {
		t.Fatal(err)
	}

	okAt := now - 30
	_ = db.QueueCollectResult(id, "SHA256:fp1", "", okAt)
	db.CommitRound()

	_ = db.QueueCollectResult(id, "", "连接超时", nil)
	db.CommitRound()

	cred, err := db.GetCredential(id)
	if err != nil || cred == nil {
		t.Fatalf("get cred: %v", err)
	}
	if cred.LastError != "连接超时" {
		t.Fatalf("last_error 应更新，实际 %q", cred.LastError)
	}
	if !cred.LastSuccessAt.Valid || cred.LastSuccessAt.Int64 != okAt {
		t.Fatalf("markFail 不应擦除历史 last_success_at: got=%+v want=%d", cred.LastSuccessAt, okAt)
	}
	if cred.HostKeyFP != "SHA256:fp1" {
		t.Fatalf("不应擦除 host_key_fp: %q", cred.HostKeyFP)
	}
}
