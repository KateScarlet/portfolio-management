<div align="center">
  <img src="web/public/logo.svg" alt="Portfolio Management Logo" width="84" height="84" />
  <h1>Portfolio Management</h1>
  <p>把分散在各家券商、基金和交易所的资产，放在同一个安静、清晰的面板里。</p>
  <p>
    <img src="https://img.shields.io/badge/部署方式-Docker%20%7C%20Podman-1A1A1A?style=flat-square" alt="Docker & Podman" />
    <img src="https://img.shields.io/badge/架构-amd64%20%7C%20arm64-868E96?style=flat-square" alt="Multi-arch" />
    <img src="https://img.shields.io/badge/数据存储-PostgreSQL-D4AF37?style=flat-square" alt="PostgreSQL" />
    <img src="https://img.shields.io/badge/特性-自托管%20%7C%20多币种%20%7C%20自动同步-1A1A1A?style=flat-square" alt="Self-hosted" />
  </p>
</div>

<p align="center">
  <img src="docs/images/hero.jpg" alt="Portfolio Management 资产总览示意" width="100%" />
</p>

<p align="center">
  <sub><i>界面视觉风格示意：统一管理股票、基金、加密货币与现金，支持多投资组合、多账户与多币种自由切换。</i></sub>
</p>

---

## 核心体验

### 1. 再平衡一眼看清，不靠 Excel 反复凑比例

为每个投资组合或自定义**资产标签**设定目标占比，系统会持续对比「实际持仓 vs 目标配置」。偏离超出阈值时界面直观标示，并可触发通知提醒，让你按纪律做再平衡。

![资产配置与再平衡示意](docs/images/rebalance.jpg)

- **多投资组合 & 多账户**：例如把「长期永久组合」「美股账户」「定投基金」分开统计，也可以在总览页合并查看。
- **灵活标签管理**：按资产类别、地区或策略自由打标，支持基于标签设定目标权重。
- **完整资金流水**：支持入金、出金、跨组合转账、币种换算与本金追踪，分红也会自动计入。

---

### 2. 真正算清「赚了多少」与「回撤有多大」

只看总盈亏容易被中途加减仓误导。系统基于**交易批次（Lot）**精确记账，自动记录每日净值快照，并给出专业且直观的收益与风险指标。

![绩效分析与基准对比示意](docs/images/performance.jpg)

- **按金额或按份额记账**：买入和卖出都支持直接填金额或份额，自动核算成本与已实现/未实现收益。
- **多维度绩效指标**：时间加权收益率（TWR）、内部收益率（XIRR）、最大回撤、夏普比率（Sharpe）、索提诺比率（Sortino）。
- **基准对比**：叠加基准曲线，直观比较自己的组合是否跑赢参考指数。

---

### 3. 数据怎么进来，消息怎么出去

告别每次打开好几个 App 手工抄持仓。你可以选择自动同步、手动记账或 CSV 批量导入，行情和汇率会自动按优先级回退获取，关键变化主动推送给你。

```mermaid
flowchart LR
    subgraph 资产来源
        A1[Binance 币安]
        A2[Charles Schwab 嘉信理财]
        A3[同花顺爱基金]
        A4[手动记账 / CSV 导入]
    end

    subgraph 行情数据源
        M1[东方财富 / 腾讯 / 新浪]
        M2[雅虎财经 / CoinGecko]
    end

    subgraph Portfolio["Portfolio Management"]
        P1[持仓 · 批次 · 资金流水]
        P2[净值快照 · 再平衡 · 绩效分析]
        P1 --> P2
    end

    subgraph 触达与保护
        O1[Web 面板实时刷新 SSE]
        O2[Telegram / Bark 通知推送]
        O3[全局备份 / CSV 导出]
    end

    A1 & A2 & A3 & A4 --> P1
    M1 & M2 --> P2
    P2 --> O1 & O2 & O3
```

---

## 支持的平台与渠道

### 账户自动同步

在后台绑定对应账户后即可定时同步持仓、余额及部分交易/分红流水，所有凭据均经过**加密存储**：

| 平台 | 可以同步什么 | 授权方式 |
|------|--------------|----------|
| **Binance（币安）** | 现货、资金账户、美股（`EQ_*`）及代币化美股估值与流水 | 只读 API Key（无需交易/提现权限） |
| **Charles Schwab（嘉信理财）** | 美股/ETF 持仓、成本均价、现金余额及成交/分红流水 | Trader API（OAuth 2.0，7 天刷新） |
| **同花顺爱基金** | 公募基金持仓、同花顺钱包余额及申购/赎回/分红流水 | 官方扫码授权（PKCE 自动轮换令牌） |

### 多市场行情（自动回退）

覆盖 **A股、港股、美股、基金、加密货币、国内外大宗商品及汇率**，可按市场自定义数据源优先级：

| 数据源 | 覆盖市场 |
|--------|----------|
| 东方财富 | A股、港股、美股、基金、国内大宗商品 |
| 雅虎财经 | 美股、港股、A股、加密货币、国际大宗商品、汇率 |
| 新浪财经 | 美股、A股、港股、汇率 |
| 腾讯财经 | A股、港股、基金 |
| CoinGecko | 加密货币 |

### 实时通知推送

| 渠道 | 推送场景 |
|------|----------|
| **Telegram** | Bot API 推送文本与图文消息（价格预警、偏离预警、组合周报） |
| **Bark** | iOS 原生推送，支持官方及自建服务端 |

---

## 隐私与安全

- **数据完全归你所有**：自托管部署，持仓与流水保存在你自己的 PostgreSQL 数据库中。
- **一键隐私遮罩**：截屏或展示给他人时，可快速模糊隐藏金额与坐标轴敏感数字。
- **多种安全登录**：支持用户名密码、OIDC / SSO 单点登录、WebAuthn 通行密钥（Passkey），支持多用户与管理员管理。
- **随时带走数据**：支持全局备份与一键恢复，也支持导出组合 CSV 或通过模板批量导入持仓。

---

## 三步开始使用

### 使用 Docker Compose 启动

```bash
# 1. 克隆仓库
git clone https://github.com/KateScarlet/portfolio-management.git
cd portfolio-management

# 2. 启动服务（如无外部数据库，可先取消注释 docker-compose.yaml 中的 postgres 服务）
docker compose up -d
```

打开浏览器访问 `http://localhost:3000`，**首次启动的 Web 引导向导**会一步步带你完成数据库连接和管理员账户创建，无需手写配置文件。

> 预构建的多架构镜像也会自动发布到 `ghcr.io/katescarlet/portfolio-management`（支持 `linux/amd64` 和 `linux/arm64`）。使用 Podman 的用户可直接参考 [quadlet/](quadlet/) 目录。

---

<details>
<summary><b>⚙️ 进阶配置（config.yaml）</b></summary>

<br />

配置文件位于 `config/config.yaml`（首次启动可由 Web 向导自动生成）：

```yaml
# 数据库
database:
  type: postgres
  dsn: postgres://user:pass@localhost:5432/portfolio?sslmode=disable

# 安全（可选）
# jwtSecret: your-jwt-secret
# encryptionKey: your-encryption-key   # 用于加密存储账户同步凭据
# cookieSecure: true                   # HTTPS 环境下建议开启

# OIDC / SSO（可选）
oidc:
  enabled: true
  issuer: https://your-provider.example.com
  clientID: your-client-id
  clientSecret: your-client-secret
  redirectURL: http://localhost:3000/api/auth/oidc/callback

# WebAuthn 通行密钥（可选）
# webauthn:
#   enabled: true
#   rpid: example.com
#   rpOrigins:
#     - https://example.com
```

</details>

<details>
<summary><b>🩺 容器健康检查</b></summary>

<br />

服务提供无需鉴权的探针端点（支持 `GET` / `HEAD`，返回 `Cache-Control: no-store`）：

- `/healthz`：存活探针（Liveness），进程存活时返回 `200 OK`。
- `/readyz`：就绪探针（Readiness），正常模式下探测 PostgreSQL 连通性（2s 超时），正常返回 `200 OK`，异常或优雅停机期间返回 `503`；首次启动向导模式下返回 `200 OK` 并标记 `mode: "setup"`。

运行镜像基于无 shell 的 `chainguard/static`，内置本地探针 `./server --healthcheck`（支持 `--healthcheck-url`、`--healthcheck-timeout`），已在 `Dockerfile`、`docker-compose.yaml` 和 `quadlet/portfolio-management.container` 中默认配置。

</details>

<details>
<summary><b>🛠️ 本地开发与测试</b></summary>

<br />

本地开发需要 Go 1.27+、PostgreSQL 和 `pnpm` / Vite+ (`vp`)：

```bash
# 后端
cp config.yaml.example config/config.yaml
go run ./cmd/server

# 前端（另开终端）
cd web && pnpm install && vp dev
```

使用 [justfile](justfile) 可快捷执行常用命令：`just dev`、`just build`、`just lint`、`just fmt`。

测试与检查：

```bash
# 后端
TEST_DB_DSN="postgres://postgres:postgres@localhost:5432/portfolio_test?sslmode=disable" \
  go test -race -count=1 ./...
golangci-lint run

# 前端
cd web && vp run format:check && vp run lint && vp run typecheck && vp run test && vp run build
```

</details>
