<div align="center">

# BeaconTower · 信标塔

**免被控端代理的多节点服务器实时监控 · SSH 安全巡检 · WireGuard 组网与内网穿透控制台**

[![Version](https://img.shields.io/badge/Version-v3.0.0-10b981?style=flat-square)](#)
[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go)](go.mod)
[![Vue](https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat-square&logo=vue.js)](web/package.json)
[![SQLite](https://img.shields.io/badge/Storage-Pure%20Go%20SQLite-003B57?style=flat-square&logo=sqlite)](internal/store)
[![Themes](https://img.shields.io/badge/UI%20Themes-Sky%20%7C%20Toy%20%7C%20Obsidian-6366f1?style=flat-square)](#三套实时换肤系统)

[功能概览](#核心能力) · [界面预览](#三套实时换肤系统) · [架构设计](#系统架构) · [快速部署](#快速部署) · [安全与隐私](#安全与隐私) · [设计文档](#文档)

<br>

<img src="docs/img/overview.png" alt="BeaconTower 总览：KPI 指标条、全网实时吞吐与功耗曲线" width="920">

</div>

---

## 核心能力

- **无 Agent · 持久 SSH 连接池采集**
  仅控制端一个二进制即可工作，不向被控机植入驻留进程。控制端维护长连接 SSH 复用池（`sshx.Pool`）与定期保活，默认 **每 5 秒**拉取轻量运行态指标（OS/CPU 型号与公网 IP 等静态画像按 30 分钟冷刷新），大幅降低被控端握手 CPU、内存与 `sshd` 登录日志噪音。
- **管理端 · SSH 只读安全巡检看板**
  聚焦实用安全态势，**纯只读观测汇报，绝不擅自篡改远端主机配置**：
  - 统计近期 SSH 认证失败次数、Top 攻击来源 IP 及归属地；
  - 识别非常用白名单外来源 / 密码方式成功登录事件；
  - 捕获 `sshd` `MaxStartups` 预认证并发队列拥塞丢弃，以及 `PasswordAuthentication` 与 Fail2ban 暴露基线；
  - 严格限定目标端扫描行数（优先读取 `auth.log`/`secure` 末尾 1500 行，无文本日志时回退限时 `journalctl -n 600` 并在单次 `awk` 内聚合），巡检本身不制造磁盘/I/O 压力；
  - 支持可配巡检策略模板与通知渠道预留模板（Webhook / Telegram / 企业微信 / 钉钉 / 邮件，凭据加密落库，按需启用）。
- **硬件级功耗核算 & 全网电费估算**
  自动识别宿主机 Intel RAPL / 电池电源域并融合整机基准，按时间梯形积分累计实时功率、本日/本月 kWh 用电量及预估电费。
- **主备双中心 WireGuard 星型组网**
  通过控制台统一规划内网网段、主中心与备援中心轮转、成员扩缩容，支持扫码导入或一键下发配置到服务器/移动终端。
- **多平台内网穿透托管**
  同一套界面集中监控与同步 SakuraFrp、ChmlFrp 及 Cloudflare Tunnel 隧道状态，并可基于 SSH 在目标节点全自动拉起与托管 `frpc` 容器。

---

## 三套实时换肤系统

基于统一设计令牌（Design Tokens）架构驱动三套独立主题风格，无需重写业务页面即可在顶栏实时切换（状态持久化至本地），同时适配桌面端与 PWA 移动端：

<table>
  <tr>
    <td align="center" width="33.3%">
      <img src="docs/img/overview.png" alt="Sky Glass 晴空玻璃主题总览">
      <br><sub><b>晴空 · Sky Glass</b>（默认极光微玻璃）</sub>
    </td>
    <td align="center" width="33.3%">
      <img src="docs/img/overview-toy.png" alt="Toy Studio 潮玩积木主题总览">
      <br><sub><b>潮玩 · Toy Studio</b>（高对比硬边卡片）</sub>
    </td>
    <td align="center" width="33.3%">
      <img src="docs/img/overview-midnight.png" alt="Obsidian 极夜黑曜主题总览">
      <br><sub><b>极夜 · Obsidian Dark</b>（暗夜低眩光看板）</sub>
    </td>
  </tr>
</table>

### 节点详情与安全运维看板

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/img/node-detail.png" alt="单节点详细遥测：CPU/内存/磁盘、RAPL 功耗、实时走势曲线">
      <br><sub><b>节点详情页</b>：环形占比、实时吞吐与硬件功耗趋势</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/img/sec-patrol.png" alt="管理端 SSH 安全巡检看板：暴力破解告警、MaxStartups 拥塞检测、来源审计">
      <br><sub><b>SSH 安全巡检看板（仅管理员可见）</b>：告警聚合、来源基线与推送预留模板</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/img/wg-mesh.png" alt="WireGuard 主备双中心星型拓扑图与成员管理">
      <br><sub><b>WireGuard 星型组网控制台</b>：主备中心拓扑与一键凭证签发</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/img/frp-admin.png" alt="多平台内网穿透管理：隧道列表、在线节点、客户端容器托管">
      <br><sub><b>多平台内网穿透总览</b>：统一纳管 SakuraFrp / ChmlFrp / Cloudflare Tunnel</sub>
    </td>
  </tr>
</table>

> 界面展示均基于 RFC 文档保留地址（`192.0.2.x` / `198.51.100.x` / `203.0.113.x`）与合成演示数据生成，不含真实生产节点信息。

---

## 系统架构

```mermaid
flowchart LR
  subgraph Control["控制端（单二进制）"]
    Pool["持久 SSH 复用池<br/>keepalive + 自动重连"]
    Collector["轻量遥测采集器<br/>5s 动态指标 / 30m 静态画像"]
    Patrol["只读 SSH 安全巡检<br/>暴力破解 / 异常登录 / MaxStartups"]
    NetMgr["WG 组网与 FRP 托管引擎"]
    Store[("SQLite WAL<br/>AES-256-GCM 密文库")]
    API["Gin HTTP + SSE 实时推送<br/>No-Store 隔离管理接口"]
    Pool --> Collector
    Pool --> Patrol
    Pool --> NetMgr
    Collector --> Store
    Patrol --> Store
    NetMgr --> Store
    Store --> API
  end

  API --> UI["Vue 3 多主题前端<br/>Sky / Toy / Obsidian · PWA"]
  Pool -. "单一复用 SSH 通道<br/>只读采集 + 限定行数扫描" .-> Targets["纳管 Linux 服务器集群<br/>无需安装被控端 Agent"]
```

---

## 快速部署

### Docker Compose（推荐）

镜像由 GitHub Actions 自动构建并发布到 GHCR（`linux/amd64`）：

```sh
mkdir -p /data/appdata/beacontower && cd /data/appdata/beacontower

cat > docker-compose.yml <<'EOF'
services:
  beacontower:
    image: ghcr.io/yoahoug/beacontower:latest
    container_name: beacontower
    restart: unless-stopped
    ports:
      - "127.0.0.1:8091:8080"   # 建议仅监听本机回环，由反向代理提供 HTTPS
    environment:
      - BEACON_MASTER_KEY=${BEACON_MASTER_KEY}
      - TZ=Asia/Shanghai
    volumes:
      - ./data:/app/data
EOF

echo "BEACON_MASTER_KEY=$(openssl rand -hex 32)" > .env
docker compose up -d
```

首次启动后访问管理入口 `/admin` 完成管理员初始化。反向代理与 HTTPS 配置示例参见 [07-Docker部署方案](./doc/07-Docker部署方案.md)。

### 本地开发与编译

```sh
# 1. 前端构建（产物自动通过 go:embed 嵌入后端二进制）
cd web && npm install && npm run build && cd ..

# 2. 编译或直接启动控制端
BEACON_DATA_DIR=./data BEACON_PORT=8080 go run .

# 如需前后端热更新联调：
# 终端 A: cd web && npm run dev        (http://localhost:5173)
# 终端 B: BEACON_DATA_DIR=./data go run . (http://127.0.0.1:8080)
```

常用环境变量：
- `BEACON_PORT`：HTTP 监听端口（默认 `8080`）
- `BEACON_DATA_DIR`：SQLite 数据与密钥持久化目录（默认 `/app/data`）
- `BEACON_MASTER_KEY`：32 字节 Hex 加密主密钥（未显式传入时自动生成 `data/master.key` 0600 文件）
- `BEACON_COLLECT_INTERVAL`：默认采集频率秒数（默认 `5`）
- `BEACON_TRUSTED_PROXIES`：受信任反向代理 CIDR 列表

### frpc 客户端容器（按需托管）

节点已在面板录有 SSH 凭据时，可在「内网穿透 → 客户端托管」自动完成 Docker 环境检查、镜像拉取、配置下发（权限 `0600`）与容器拉起。如需手动部署见 [deploy/](./deploy/) 目录（对应镜像 `ghcr.io/yoahoug/beacontower-frpc-natfrp` 与 `ghcr.io/yoahoug/beacontower-frpc-chmlfrp`）。

---

## 技术栈

| 模块 | 选型与说明 |
|---|---|
| **后端服务** | Go 1.26 · Gin · Pure-Go SQLite (`modernc.org/sqlite`, WAL 模式，零 CGO 依赖) |
| **前端界面** | Vue 3 · Vite · Pinia · ECharts 按需引入 · PWA Service Worker · `go:embed` 单文件打包 |
| **远程协议** | `golang.org/x/crypto/ssh` 持久复用池 + 只读 shell/awk 管道 |
| **安全密码学** | Argon2id（带并行并发上限信号量防突发 OOM） · AES-256-GCM 凭据加密 |
| **组网管理** | WireGuard 内核态 + `wg-quick` 多中心配置托管 |

---

## 安全与隐私

- **公开视图零泄露**：公开页面与 `/api/v1/public/*` 严格走字段白名单，不回传公网/内网 IP、主机名或 SSH 端口；被隐藏节点在公开接口统一表现为不存在。
- **管理界面强隔离与缓存防护**：全量 `/api/v1/admin/*` 路由强制附加 `Cache-Control: no-store`，退出登录同步清理会话 Cookie 与 CSRF Token；登录与改密接口均接入全局速率限制、错误封禁与安全审计。
- **凭据高强度落库 + SSRF 校验**：SSH 凭据、WG 私钥及预留通知密钥均使用主密钥做 AES-256-GCM 密文存储；创建节点自动签发并验证专属 Ed25519 密钥，引导一次性密码验证通过后即时抹除，面板不篡改节点 `sshd` 主配置；外部资源加载限定协议并拦截内网保留/元数据地址。
- **离线归属库**：内置与可选离线 GeoIP 数据库解析攻击来源与节点属地，不向外发送待查 IP（使用 DB-IP Lite 时按 CC-BY 4.0 署名：*IP Geolocation by [DB-IP](https://db-ip.com)*）。

---

## 文档

详细设计文档归档于 [doc/README.md](./doc/README.md)：

- [01-需求分析](./doc/01-需求分析.md) · [02-总体架构与技术选型](./doc/02-总体架构与技术选型.md) · [03-数据库与数据模型](./doc/03-数据库与数据模型.md)
- [04-API接口设计](./doc/04-API接口设计.md) · [05-安全设计](./doc/05-安全设计.md) · [14-公网暴露安全评估](./doc/14-公网暴露安全评估.md)
- [07-Docker部署方案](./doc/07-Docker部署方案.md) · [09-功耗监控设计](./doc/09-功耗监控设计.md) · [11-服务器部署SOP](./doc/11-服务器部署SOP.md)
- [12-WG组网模块设计](./doc/12-WG组网模块设计.md) · [13-内网穿透平台管理设计](./doc/13-内网穿透平台管理设计.md) · [15-PWA移动端](./doc/15-PWA移动端.md)
- [16-CloudflareTunnel集成](./doc/16-CloudflareTunnel集成.md) · [17-可观测性与IP归属探测改进方案](./doc/17-可观测性与IP归属探测改进方案.md) · [18-双前端主题架构](./doc/18-双前端主题架构.md)

## 友情链接

- [LINUX DO](https://linux.do/) —— 中文技术社区（AI / 开发 / 自托管），Where possible begins.
