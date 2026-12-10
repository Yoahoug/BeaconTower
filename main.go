// BeaconTower · 信标塔：自托管服务器监控面板（SSH 无 Agent 采集，单进程单端口）。
package main

import (
	"embed"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Yoahoug/BeaconTower/internal/collector"
	"github.com/Yoahoug/BeaconTower/internal/config"
	"github.com/Yoahoug/BeaconTower/internal/crypto"
	"github.com/Yoahoug/BeaconTower/internal/frp"
	"github.com/Yoahoug/BeaconTower/internal/geoip"
	"github.com/Yoahoug/BeaconTower/internal/handler"
	"github.com/Yoahoug/BeaconTower/internal/middleware"
	"github.com/Yoahoug/BeaconTower/internal/router"
	"github.com/Yoahoug/BeaconTower/internal/sec"
	"github.com/Yoahoug/BeaconTower/internal/store"
	"github.com/Yoahoug/BeaconTower/internal/tasks"
	"github.com/Yoahoug/BeaconTower/internal/wg"
)

//go:embed all:web/dist
var classicDist embed.FS

const appVersion = "v3.0.0"

// 静态资源嵌入（所有主题统一由 web/dist 提供前端实现，scripts/build.sh 先构前端再 go build；
// 本地裸 go build 依赖 web/dist/.placeholder 占位兜底）。
var classicReady = true

func main() {
	cfg := config.Load()
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}
	master, err := crypto.MasterKey(cfg.DataDir, cfg.MasterKeyHex)
	if err != nil {
		log.Fatalf("主密钥初始化失败: %v", err)
	}
	db, err := store.Open(filepath.Join(cfg.DataDir, "beacontower.db"))
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer db.Close()

	// 采集间隔以设置表为准（管理端保存后重启仍生效；环境变量仅首次默认值）
	if s, err := db.GetSettings(); err == nil {
		if n, e := strconv.Atoi(s["interval_s"]); e == nil && n >= 5 && n <= 3600 {
			cfg.CollectInterval = n
		}
	}

	coll := collector.New(cfg, db, master)
	blocker := middleware.NewLoginBlocker()
	frpRunner := frp.NewRunner(db, master, cfg.ChmlfrpClientID)
	secRunner := sec.NewRunner(db, master, coll.Pool())
	app := &handler.App{
		DB: db, Cfg: cfg, Coll: coll, Master: master,
		WG:         wg.NewRunner(db, master),
		FRP:        frpRunner,
		Deploy:     frp.NewDeployer(db, master, frpRunner),
		Sec:        secRunner,
		Blocker:    blocker,
		SetupRL:    middleware.NewRateLimiter(5, time.Minute, 1006, "操作过于频繁，请稍后再试"),
		LoginRL:    middleware.NewRateLimiter(5, time.Minute, 1006, "操作过于频繁，请稍后再试"),
		PasswordRL: middleware.NewRateLimiter(5, 5*time.Minute, 1006, "改密验证过于频繁，请稍后再试"),
	}
	app.InitHistCache()

	// 上次进程中断遗留的 running WG 任务无人收尾会锁死组网操作，启动即标记失败
	if err := db.FailStaleWGTasks(time.Now().Unix()); err != nil {
		log.Printf("[beacontower] 清理遗留 WG 任务失败: %v", err)
	}

	// 初始化令牌提示（doc/04 §2.2）
	if has, _ := db.HasAdmin(); !has && cfg.SetupToken != "" {
		log.Printf("[beacontower] 初始化令牌 BEACON_SETUP_TOKEN 已启用（首次初始化需携带）")
	}
	if cfg.MasterKeyHex == "" {
		log.Printf("[beacontower] 未提供 BEACON_MASTER_KEY，已使用 data/master.key（0600）；生产环境建议显式提供并单独备份")
	}

	// 离线 IP 库（可选）：缺失则降级在线回显 + 静态映射
	geoip.Init(cfg.DataDir)

	if cfg.ProxyURL != "" {
		log.Printf("[beacontower] 出站代理 BEACON_PROXY_URL 已设置，平台外呼走代理")
	}

	// 本机节点：面板自身作为第一个节点（免 SSH，本地进程采集）
	if id, err := db.EnsureSelfServer(time.Now().Unix()); err != nil {
		log.Printf("[beacontower] 创建本机节点失败: %v", err)
	} else {
		log.Printf("[beacontower] 本机节点就绪 (id=%d)", id)
	}

	// 后台任务 + 采集器 + 低频只读 SSH 安全巡检
	taskStop := make(chan struct{})
	tasks.Start(db, app.WG, app.FRP, taskStop, blocker)
	coll.Start()
	secRunner.Start()
	defer secRunner.Stop()

	engine := router.New(app, embed.FS{}, false, classicDist, classicReady)
	addr := "0.0.0.0:" + cfg.Port
	fmt.Printf("[beacontower] %s listening on %s (data=%s)\n", appVersion, addr, cfg.DataDir)
	// 公网暴露面收敛（doc/14 §5）：http.Server 显式超时取代 engine.Run 的零超时。
	// SSE 是长连接，走 IdleTimeout + ConnContext；WriteTimeout 不能设（会掐断长连），
	// 慢速攻击由 ReadHeaderTimeout（Slowloris）+ 请求体上限（MaxBytesReader）覆盖。
	srv := &http.Server{
		Addr:              addr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       75 * time.Second,
		ConnContext:       middleware.WithConn,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("启动失败: %v", err)
	}
	close(taskStop)
}
