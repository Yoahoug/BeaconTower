package collector

import (
	"context"
	"database/sql"
	"log"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Yoahoug/BeaconTower/internal/config"
	"github.com/Yoahoug/BeaconTower/internal/crypto"
	"github.com/Yoahoug/BeaconTower/internal/geoip"
	"github.com/Yoahoug/BeaconTower/internal/sshx"
	"github.com/Yoahoug/BeaconTower/internal/store"
)

// Snapshot 内存快照：一轮采集的最新全量（SSE 广播源）。
type Snapshot struct {
	Servers []map[string]any `json:"servers"`
	Summary map[string]any   `json:"summary"`
	Ts      int64            `json:"ts"`

	// sseFrame Servers 的序列化缓存（rebuildSnapshot 填充）：
	// SSE 每轮逐连接重复 json.Marshal 同一份数据纯属浪费，只做一次。
	sseFrame []byte
}

// Collector 采集器：固定周期调度 + 节点级并发采集（慢节点隔离不拖累健康节点）。
type Collector struct {
	cfg      *config.Config
	db       *store.DB
	master   []byte
	mu       sync.RWMutex
	snap     *Snapshot
	subs     map[chan *Snapshot]struct{}
	subsMu   sync.Mutex
	prevMu   sync.Mutex
	prev     map[int64]*prevState // 面板侧差分基线（cpu/net/rapl）；节点 goroutine 并发读写，须持 prevMu
	pool     *sshx.Pool           // 持久化 SSH 复用连接池（降低高频采样握手与 auth.log 压力）
	flightMu sync.Mutex
	inFlight map[int64]bool
	commitMu sync.Mutex
	ctx      context.Context
	cancel   context.CancelFunc
	stop     chan struct{}
	stopped  chan struct{}
	wakeCh   chan struct{}
	interval atomic.Int64  // 采集间隔秒；SaveSettings 热更新，loop 每轮重读
	grace    time.Duration // 仅用于测试注入每轮等待上限；0 表示使用 collectGrace()
}

type prevState struct {
	cpuTotal, cpuIdle uint64
	ts                int64
	sampleAt          time.Time // 单调时钟采样时刻（免疫整型秒量化与校时跳变）
	netRx, netTx      uint64
	rapl              map[string]uint64
	raplAt            int64
	raplTime          time.Time
	smoothW           float64 // EMA 平滑后整机功率
	lastW             float64 // 上轮整机功率（kWh 梯形积分）
	lastWAt           int64
	lastWTime         time.Time
	lastProfileAt     time.Time // 静态硬件/OS画像上次完整采集时刻
	batCalib          [][2]float64
	calibrated        bool
}

func New(cfg *config.Config, db *store.DB, master []byte) *Collector {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Collector{
		cfg: cfg, db: db, master: master,
		subs:     map[chan *Snapshot]struct{}{},
		prev:     map[int64]*prevState{},
		pool:     sshx.NewPool(),
		inFlight: map[int64]bool{},
		ctx:      ctx,
		cancel:   cancel,
		stop:     make(chan struct{}),
		stopped:  make(chan struct{}),
		wakeCh:   make(chan struct{}, 1),
	}
	if cfg != nil {
		c.interval.Store(int64(cfg.CollectInterval))
	}
	return c
}

// Pool 返回底层持久化 SSH 连接池，供安全巡检复用连接。
func (c *Collector) Pool() *sshx.Pool {
	if c == nil {
		return nil
	}
	return c.pool
}

// EvictSSH 在凭据更新/删除/密钥轮换时立即销毁旧复用连接。
func (c *Collector) EvictSSH(serverID int64) {
	if c != nil && c.pool != nil {
		c.pool.Evict(serverID)
	}
}

// SetInterval 热更新采集间隔（秒），由设置保存接口调用；立即唤醒等待中的调度循环。
func (c *Collector) SetInterval(sec int64) {
	if sec >= 5 {
		c.interval.Store(sec)
		select {
		case c.wakeCh <- struct{}{}:
		default:
		}
	}
}

// maxDeltaSec 差分窗口上限：采集间隔的 3 倍与 300s 取大者。
// 超过说明节点刚离线归来或进程被暂停过，此时字节差除以巨大间隔只会得到
// 一条假曲线，故本轮只重建基线、不产出速率。
func (c *Collector) maxDeltaSec() float64 {
	iv := float64(c.interval.Load())
	if iv < 5 {
		iv = 5
	}
	if m := iv * 3; m > 300 {
		return m
	}
	return 300
}

// SnapshotNow 返回当前内存快照（公开 API 直接读内存）。
func (c *Collector) SnapshotNow() *Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.snap == nil {
		return &Snapshot{Servers: []map[string]any{}, Summary: map[string]any{}, Ts: time.Now().Unix()}
	}
	return c.snap
}

// SSEFrame 返回当前快照 Servers 的预序列化字节（SSE 推流复用，避免逐连接重复 Marshal）。
func (c *Collector) SSEFrame() []byte {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.snap == nil || len(c.snap.sseFrame) == 0 {
		return []byte("[]")
	}
	return c.snap.sseFrame
}

// Subscribe 订阅快照广播（SSE 用，带缓冲防慢消费者阻塞采集）。
func (c *Collector) Subscribe() (chan *Snapshot, func()) {
	ch := make(chan *Snapshot, 4)
	c.subsMu.Lock()
	c.subs[ch] = struct{}{}
	c.subsMu.Unlock()
	return ch, func() {
		c.subsMu.Lock()
		delete(c.subs, ch)
		close(ch)
		c.subsMu.Unlock()
	}
}

func (c *Collector) broadcast(s *Snapshot) {
	c.subsMu.Lock()
	defer c.subsMu.Unlock()
	for ch := range c.subs {
		select {
		case ch <- s:
		default:
		}
	}
}

// Start 启动采集主循环：每 interval 一轮，全节点并发采集后统一落库+广播。
func (c *Collector) Start() {
	go c.loop()
}

func (c *Collector) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
	close(c.stop)
	<-c.stopped
	if c.pool != nil {
		c.pool.CloseAll()
	}
}

func (c *Collector) loop() {
	defer close(c.stopped)
	// 首轮立即执行一次（冷启动有数据），之后按固定节拍调度（不受单台慢节点拖累）
	lastKeepalive := time.Now()
	for {
		ivSec := c.interval.Load()
		if ivSec < 5 {
			ivSec = 5
		}
		nextAt := time.Now().Add(time.Duration(ivSec) * time.Second)
		c.tick()
		if c.pool != nil && time.Since(lastKeepalive) >= 30*time.Second {
			lastKeepalive = time.Now()
			c.pool.MaintainKeepalive()
		}
		wait := time.Until(nextAt)
		if wait < 500*time.Millisecond {
			wait = 500 * time.Millisecond
		}
		timer := time.NewTimer(wait)
		select {
		case <-c.stop:
			timer.Stop()
			return
		case <-c.wakeCh:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (c *Collector) collectGrace() time.Duration {
	if c.grace > 0 {
		return c.grace
	}
	iv := time.Duration(c.interval.Load()) * time.Second
	if iv <= 0 {
		iv = 10 * time.Second
	}
	grace := 3 * time.Second
	if half := iv / 2; half < grace {
		grace = half
	}
	if grace < 500*time.Millisecond {
		grace = 500 * time.Millisecond
	}
	return grace
}

func (c *Collector) commitAndBroadcast() {
	c.commitMu.Lock()
	c.db.CommitRound()
	c.rebuildSnapshot()
	c.mu.RLock()
	s := c.snap
	c.mu.RUnlock()
	c.commitMu.Unlock()
	if s != nil {
		c.broadcast(s)
	}
}

func (c *Collector) tick() {
	c.tickWithCollector(c.collectOne)
}

// tickWithCollector 按节点独立并发采集：
// 1) 单节点仍在 in-flight（如 SSH 半开超时中）时跳过重入，避免堆积 goroutine；
// 2) 本轮主等待受 grace 上限约束，快节点按时落库并 SSE 推流，不被单台死节点冻结全盘；
// 3) 超出 grace 后才完成/超时的慢节点结束时单独补交落库与推流。
func (c *Collector) tickWithCollector(fn func(*store.Server, int64, map[string]string, bool)) {
	servers, err := c.db.ListServers()
	if err != nil {
		log.Printf("[collector] list servers: %v", err)
		return
	}
	settings, _ := c.db.GetSettings()
	strict := settings["strict_host_key"] == "true"
	now := time.Now().Unix()

	var wg sync.WaitGroup
	var committed atomic.Bool
	for _, s := range servers {
		if !s.Enabled {
			continue
		}
		c.flightMu.Lock()
		busy := c.inFlight[s.ID]
		if !busy {
			c.inFlight[s.ID] = true
		}
		c.flightMu.Unlock()
		if busy {
			continue
		}
		wg.Add(1)
		go func(srv *store.Server) {
			defer wg.Done()
			func() {
				defer func() {
					c.flightMu.Lock()
					delete(c.inFlight, srv.ID)
					c.flightMu.Unlock()
				}()
				fn(srv, now, settings, strict)
			}()
			c.commitMu.Lock()
			late := committed.Load()
			c.commitMu.Unlock()
			if late {
				c.commitAndBroadcast()
			}
		}(s)
	}

	roundDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(roundDone)
	}()

	timer := time.NewTimer(c.collectGrace())
	select {
	case <-roundDone:
		timer.Stop()
	case <-timer.C:
	case <-c.stop:
		timer.Stop()
	}

	c.commitMu.Lock()
	committed.Store(true)
	c.db.CommitRound()
	c.rebuildSnapshot()
	c.mu.RLock()
	snap := c.snap
	c.mu.RUnlock()
	c.commitMu.Unlock()
	if snap != nil {
		c.broadcast(snap)
	}
}

func (c *Collector) credFor(serverID int64) (*store.Credential, *SSHCred, error) {
	cred, err := c.db.GetCredential(serverID)
	if err != nil || cred == nil {
		return nil, nil, err
	}
	pw, err := crypto.DecryptString(c.master, cred.PasswordEnc)
	if err != nil {
		return cred, nil, err
	}
	key, err := crypto.DecryptString(c.master, cred.PrivateKeyEnc)
	if err != nil {
		return cred, nil, err
	}
	pp, err := crypto.DecryptString(c.master, cred.PassphraseEnc)
	if err != nil {
		return cred, nil, err
	}
	return cred, &SSHCred{
		Host: cred.Host, Port: cred.Port, Username: cred.Username,
		AuthType: cred.AuthType, Password: pw, PrivateKey: key, Passphrase: pp,
	}, nil
}

func (c *Collector) collectOne(srv *store.Server, _ int64, settings map[string]string, strict bool) {
	// 本机节点：免 SSH，直接本地执行同一采集脚本
	if srv.IsSelf {
		c.collectSelf(srv, time.Now().Unix())
		return
	}
	cred, sshCred, err := c.credFor(srv.ID)
	if err != nil || sshCred == nil {
		c.markFail(srv.ID, "凭据解密失败", time.Now().Unix())
		return
	}
	parentCtx := c.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 16*time.Second)
	defer cancel()
	c.prevMu.Lock()
	ps := c.prev[srv.ID]
	needFull := ps == nil || ps.lastProfileAt.IsZero() || time.Since(ps.lastProfileAt) >= 30*time.Minute
	c.prevMu.Unlock()
	res, err := DialAndCollectPooled(ctx, c.pool, srv.ID, sshCred, cred.HostKeyFP, strict, needFull)
	sampleAt := time.Now()
	sampleTs := sampleAt.Unix()
	if err != nil {
		c.markFail(srv.ID, err.Error(), sampleTs)
		return
	}
	// TOFU：首次记录指纹；非严格模式下指纹变化则更新
	if cred.HostKeyFP == "" && res.HostKeyFP != "" {
		_ = c.db.QueueCollectResult(srv.ID, res.HostKeyFP, "", sampleTs)
		cred.HostKeyFP = res.HostKeyFP
	} else if res.HostKeyFP != "" && res.HostKeyFP != cred.HostKeyFP && !strict {
		_ = c.db.QueueCollectResult(srv.ID, res.HostKeyFP, "", sampleTs)
	}
	c.applySampleAt(srv, cred, res, sampleTs, sampleAt)
}

func (c *Collector) markFail(serverID int64, reason string, now int64) {
	_ = c.db.QueueCollectResult(serverID, "", reason, nil)
	m := &store.Metric{ServerID: serverID, Ts: now, Status: "offline"}
	_ = c.db.QueueLatest(m)
	// offline 不写 sample（曲线自然断点，前端显示离线）
}

// collectSelf 本机采集：优先平台原生路径（linux 直接读 /proc、/sys，零 fork；
// darwin 走脚本），失败回退本地 sh -s 脚本，产物走与 SSH 节点完全相同的
// 解析/差分/画像/落库链路（仅无凭据与 host key 环节）。
func (c *Collector) collectSelf(srv *store.Server, _ int64) {
	parentCtx := c.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 16*time.Second)
	defer cancel()
	raw, err := collectSelfNative(ctx)
	if err != nil {
		raw, err = RunCollectScript(ctx)
	}
	sampleAt := time.Now()
	sampleTs := sampleAt.Unix()
	if err != nil {
		c.markFail(srv.ID, err.Error(), sampleTs)
		return
	}
	// 公网 IP：缓存过期时后台探测并回写 6h 缓存（SSH 节点缓存在目标机侧）
	if raw.PubIP == "" && pubIPCacheStale() {
		go func() {
			pctx, pcancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer pcancel()
			probePubIP(pctx)
		}()
	}
	c.applySampleAt(srv, nil, &DialResult{Raw: raw}, sampleTs, sampleAt)
}

func (c *Collector) applySample(srv *store.Server, cred *store.Credential, res *DialResult, now int64) {
	c.applySampleAt(srv, cred, res, now, time.Time{})
}

// applySampleAt 差分计算（CPU/网速/RAPL 功率）+ 落库 + kWh 积分。
// prevMu 护住 c.prev map 与 p 的差分状态（多节点 goroutine 并发进入）；
// 差分计算依赖 p 字段的原子性，故画像查询与 powerFor 都在锁内完成。
func (c *Collector) applySampleAt(srv *store.Server, cred *store.Credential, res *DialResult, now int64, sampleAt time.Time) {
	raw := res.Raw
	c.prevMu.Lock()
	p, ok := c.prev[srv.ID]
	if !ok {
		p = &prevState{rapl: map[string]uint64{}}
		c.prev[srv.ID] = p
	}
	m := &store.Metric{ServerID: srv.ID, Ts: now, Status: "online"}
	c.diffMetricsAt(p, raw, srv, now, sampleAt, m)
	// 画像（低频字段）：每次采集都写回画像（开销小，保证画像新鲜；region 自动定位仅 auto 时覆盖）
	var prof *store.Profile
	if c.db != nil {
		prof, _ = c.db.GetProfile(srv.ID)
	}
	if prof == nil {
		prof = &store.Profile{ServerID: srv.ID, BaseLoadSource: "default"}
	}
	if raw.Hostname != "" {
		prof.Hostname = raw.Hostname
	}
	if raw.OsName != "" {
		prof.OsName = raw.OsName
		prof.OsVersion = raw.OsVer
		prof.Kernel = raw.Kernel
		prof.Arch = raw.Arch
		prof.CpuModel = raw.CpuModel
		p.lastProfileAt = time.Now()
	}
	if raw.CpuCores > 0 {
		prof.CpuCores = raw.CpuCores
	}
	if raw.MemTotal > 0 {
		prof.MemTotal, prof.SwapTotal = raw.MemTotal, raw.SwapTotal
	}
	if raw.DiskTotal > 0 {
		prof.DiskTotal = raw.DiskTotal
	}
	if raw.DisksRaw != "" {
		prof.DisksJSON = disksJSON(raw.DisksRaw)
	}
	if raw.Virt != "" {
		prof.Virt = normalizeVirt(raw.Virt)
	}
	// 流量口径（实际统计的网卡名）只在采集到非空值时覆盖，避免个别轮次
	// 读不到 net/dev 把已有标注清空
	if raw.NetIfaces != "" {
		prof.NetIfaces = raw.NetIfaces
	}
	if raw.PubIP != "" && raw.PubIP != prof.PublicIP {
		prof.PublicIP = raw.PubIP
		// 只在解析出文本时回写：解析失败（nil）不动既有 region，也不给 auto 节点
		// 写空值/占位文案——「未定位」落库的写入口之一（doc/17）
		if r := geoip.Lookup(raw.PubIP); r != nil && srv.RegionSource == "auto" && c.db != nil {
			if text := geoip.RegionText(r); text != "" {
				_ = c.db.UpdateRegion(srv.ID, text, "auto")
			}
		}
		prof.GeoCountry, prof.GeoCity = geoCountryCity(raw.PubIP)
	}
	prof.PowerRapL, prof.PowerBattery = raw.HasRapl, raw.HasBat
	if prof.BaseLoadSource == "" {
		prof.BaseLoadSource = "default"
	}
	powerW, cpuW, dramW := c.powerForAt(srv.ID, prof, raw, now, sampleAt, p)
	c.prevMu.Unlock()

	m.MemUsed, m.MemTotal = raw.MemUsed, raw.MemTotal
	m.SwapUsed, m.SwapTotal = raw.SwapUsed, raw.SwapTotal
	m.DiskUsed, m.DiskTotal = raw.DiskUsed, raw.DiskTotal
	m.NetInTotal, m.NetOutTotal = int64(raw.NetRx), int64(raw.NetTx)
	m.TcpConns, m.UdpConns = raw.TcpConns, raw.UdpConns
	m.Load1, m.Load5, m.Load15 = raw.Load1, raw.Load5, raw.Load15
	m.UptimeS = raw.UptimeS
	m.Processes = raw.Processes

	if raw.HasRapl {
		m.PowerW = sqlFloat(powerW)
		m.CpuW = sqlFloat(cpuW)
		m.DramW = sqlFloat(dramW)
		if t, ok := pickTemp(raw.Thermal); ok {
			m.TempC = sqlFloat(t)
		}
		if raw.FreqMhz > 0 {
			m.FreqMhz = sqlInt(raw.FreqMhz)
		}
		m.PowerSrc = sqlStr(powerSrcOf(raw))
		// kWh 梯形积分进月累计
		dtW := float64(now - p.lastWAt)
		if !sampleAt.IsZero() && !p.lastWTime.IsZero() {
			dtW = sampleAt.Sub(p.lastWTime).Seconds()
		}
		if p.lastW > 0 && p.lastWAt > 0 && dtW > 0 && dtW < 300 {
			kwh := (p.lastW + powerW) / 2 * dtW / 3.6e6
			if kwh > 0 && kwh < 1 && c.db != nil {
				_ = c.db.QueueMonthKwh(srv.ID, kwh)
			}
		}
		p.lastW, p.lastWAt, p.lastWTime = powerW, now, sampleAt
	}
	if c.db != nil {
		_ = c.db.QueueProfile(prof, now)
		_ = c.db.QueueLatest(m)
		_ = c.db.QueueSample(m)
		_ = c.db.QueueCollectResult(srv.ID, "", "", now)
	}
}

// diffMetrics 用上一轮基线（p）与本轮原始值算 CPU 使用率与网络速率，
// 并把本轮值写回基线供下一轮差分。调用方须持 prevMu。
// 缺了基线写回这一步，CPU/网速会恒为 0（线上「资源信息读取不到」的根因）。
func (c *Collector) diffMetrics(p *prevState, raw *RawSample, srv *store.Server, now int64, m *store.Metric) {
	c.diffMetricsAt(p, raw, srv, now, time.Time{}, m)
}

func (c *Collector) diffMetricsAt(p *prevState, raw *RawSample, srv *store.Server, now int64, sampleAt time.Time, m *store.Metric) {
	havePrev := p.ts > 0
	dt := float64(now - p.ts)
	if !sampleAt.IsZero() && !p.sampleAt.IsZero() {
		dt = sampleAt.Sub(p.sampleAt).Seconds()
	}
	switch {
	case havePrev && raw.CpuTotal > p.cpuTotal:
		// CPU：两次 /proc/stat 累计 tick 差值
		dTotal := float64(raw.CpuTotal - p.cpuTotal)
		dIdle := float64(raw.CpuIdle - p.cpuIdle)
		if dTotal > 0 {
			m.CpuPct = clampPct((1 - dIdle/dTotal) * 100)
		}
	case havePrev && raw.CpuTotal > 0 && raw.CpuTotal == p.cpuTotal && srv.IsSelf:
		// 本机节点（darwin）：CpuTotal 恒为 1000，CpuIdle 直接是窗口 idle%
		m.CpuPct = clampPct(100 - float64(raw.CpuIdle)/10)
	}
	// 网速：字节差 ÷ 实际间隔 = 字节/秒（与 /proc/net/dev 计数器和前端 B/s 展示同口径）。
	// 间隔超限（节点刚离线归来/进程被暂停）时差分会退化成长时间平均，本轮只重建基线。
	if havePrev && dt > 0 && dt <= c.maxDeltaSec() && raw.NetRx >= p.netRx && raw.NetTx >= p.netTx {
		m.NetInBps = float64(raw.NetRx-p.netRx) / dt
		m.NetOutBps = float64(raw.NetTx-p.netTx) / dt
	}
	p.cpuTotal, p.cpuIdle, p.ts, p.sampleAt = raw.CpuTotal, raw.CpuIdle, now, sampleAt
	p.netRx, p.netTx = raw.NetRx, raw.NetTx
}

func (c *Collector) powerFor(serverID int64, prof *store.Profile, raw *RawSample, now int64, p *prevState) (total, cpu, dram float64) {
	return c.powerForAt(serverID, prof, raw, now, time.Time{}, p)
}

// powerForAt RAPL 功率计算：package+core+uncore 取 package 域；dram 独立；整机 = package + base。
// 调用方须持 prevMu（读写 p.rapl/p.smoothW/p.batCalib）。
func (c *Collector) powerForAt(serverID int64, prof *store.Profile, raw *RawSample, now int64, sampleAt time.Time, p *prevState) (total, cpu, dram float64) {
	if !raw.HasRapl || len(p.rapl) == 0 {
		// 首轮无基线：记录基线，不产出功率
		p.rapl = copyRapl(raw.Rapl)
		p.raplAt = now
		p.raplTime = sampleAt
		if p.smoothW == 0 {
			p.smoothW = prof.BaseLoadW
		}
		return p.smoothW, 0, 0
	}
	dt := float64(now - p.raplAt)
	if !sampleAt.IsZero() && !p.raplTime.IsZero() {
		dt = sampleAt.Sub(p.raplTime).Seconds()
	}
	if dt <= 0 || dt > 300 {
		p.rapl = copyRapl(raw.Rapl)
		p.raplAt = now
		p.raplTime = sampleAt
		return p.smoothW, 0, 0
	}
	pkgW := domainWatts(raw.Rapl, p.rapl, raw.RaplMax, dt, []string{"intel-rapl:0", "intel-rapl:1"})
	dramW := domainWatts(raw.Rapl, p.rapl, raw.RaplMax, dt, []string{"intel-rapl:0:2", "intel-rapl:1:2"})
	p.rapl = copyRapl(raw.Rapl)
	p.raplAt = now
	p.raplTime = sampleAt
	// 异常值过滤：单域 > 100W 丢弃本轮
	if pkgW > 100 || dramW > 100 || pkgW < 0 || dramW < 0 {
		return p.smoothW, 0, 0
	}
	base := prof.BaseLoadW
	if base <= 0 {
		base = 5 // 默认估算（doc/09）
	}
	var inst float64
	if raw.BatStatus == "Discharging" && raw.BatPowerU > 0 {
		// 放电时 power_now 即整机真实功耗
		inst = float64(raw.BatPowerU) / 1e6
		// 只在「待校准」窗口内积累样本：manual 基线不参与自动校准、已校准后
		// 不再 append（旧实现两种情况下都持续 append，10s 一轮一天 ~8640 项，
		// 内存无界增长）
		if !p.calibrated && prof.BaseLoadSource != "manual" {
			p.batCalib = append(p.batCalib, [2]float64{inst, pkgW + dramW})
			if len(p.batCalib) >= 30 {
				c.settleCalibration(serverID, prof, p)
			}
		}
	} else {
		inst = pkgW + base
	}
	// EMA 平滑
	if p.smoothW == 0 {
		p.smoothW = inst
	} else {
		p.smoothW += 0.35 * (inst - p.smoothW)
	}
	return p.smoothW, pkgW, dramW
}

// settleCalibration 电池自动校准结算（doc/09 §2.3）：base = mean(power_now) − mean(pkg+dram)，2–40W 才采纳。
func (c *Collector) settleCalibration(serverID int64, prof *store.Profile, p *prevState) {
	var sTotal, sParts float64
	for _, s := range p.batCalib {
		sTotal += s[0]
		sParts += s[1]
	}
	n := float64(len(p.batCalib))
	base := sTotal/n - sParts/n
	p.calibrated = true
	p.batCalib = nil // 校准样本只服务这一轮结算，不清空则切片随放电持续膨胀
	if base >= 2 && base <= 40 && !math.IsNaN(base) {
		prof.BaseLoadW = math.Round(base*10) / 10
		prof.BaseLoadSource = "calibration"
		_ = c.db.UpdatePowerCalibration(serverID, prof.BaseLoadW, "calibration")
	}
}

func domainWatts(cur, last map[string]uint64, maxm map[string]uint64, dt float64, names []string) float64 {
	var w float64
	for _, n := range names {
		c, ok1 := cur[n]
		l, ok2 := last[n]
		if !ok1 || !ok2 {
			continue
		}
		var delta float64
		if c >= l {
			delta = float64(c - l)
		} else {
			// 回绕
			mx, ok := maxm[n]
			if !ok || mx == 0 {
				continue
			}
			delta = float64(mx-l) + float64(c)
		}
		w += delta / 1e6 / dt
		if w > 0 {
			break // 多 package 取第一个有效域即可（psys 另计，此处保守取 package）
		}
	}
	return w
}

func copyRapl(m map[string]uint64) map[string]uint64 {
	out := map[string]uint64{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func clampPct(v float64) float64 {
	if v != v {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return math.Round(v*10) / 10
}

func powerSrcOf(raw *RawSample) string {
	if raw.BatStatus == "Discharging" {
		return "battery"
	}
	return "ac"
}

func pickTemp(zones map[string]int64) (float64, bool) {
	pref := []string{"x86_pkg_temp", "k10temp", "cpu-thermal", "acpitz"}
	for _, p := range pref {
		for typ, t := range zones {
			if containsFold(typ, p) {
				return float64(t) / 1000, true
			}
		}
	}
	// 兜底：map 迭代序随机会令温度在不同传感器间跳变；按名取最小保证稳定
	names := make([]string, 0, len(zones))
	for typ := range zones {
		names = append(names, typ)
	}
	sort.Strings(names)
	if len(names) > 0 {
		return float64(zones[names[0]]) / 1000, true
	}
	return 0, false
}

func containsFold(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		func() bool {
			for i := 0; i+len(sub) <= len(s); i++ {
				if equalFold(s[i:i+len(sub)], sub) {
					return true
				}
			}
			return false
		}())
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 32
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 32
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func disksJSON(raw string) string {
	if raw == "" {
		return "[]"
	}
	return raw // "mnt|total|avail;..." 透传，管理端按需展示
}

func normalizeVirt(v string) string {
	switch v {
	case "kvm":
		return "KVM"
	case "none", "", "unknown":
		return "物理机"
	default:
		return v
	}
}

func geoCountryCity(pubIP string) (string, string) {
	if r := geoip.Lookup(pubIP); r != nil {
		return r.Country, r.City
	}
	return "", ""
}

func sqlFloat(v float64) sqlNullF { return sqlNullF{Float64: v, Valid: true} }
func sqlInt(v int64) sqlNullI     { return sqlNullI{Int64: v, Valid: true} }
func sqlStr(v string) sqlNullS    { return sqlNullS{String: v, Valid: true} }

// sql Nullable 别名（避免 collector  import database/sql 处处写全名）
type (
	sqlNullF = sql.NullFloat64
	sqlNullI = sql.NullInt64
	sqlNullS = sql.NullString
)
