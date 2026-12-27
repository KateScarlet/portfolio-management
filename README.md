# Portfolio Management

个人投资组合管理系统，用于跟踪多市场、多币种的投资持仓，支持券商/平台账户自动同步、绩效分析、自动价格同步和实时通知推送。

## 功能特性

- **多投资组合 & 多账户 & 标签** — 支持创建多个投资组合和券商账户，支持自定义资产标签及标签目标配置
- **账户自动同步** — 支持通过 API / OAuth 2.0 自动同步 Binance（币安）、Charles Schwab（嘉信理财）、同花顺爱基金的持仓、资金及流水，凭据加密存储
- **多市场行情** — A股、港股、美股、加密货币、基金、国内外大宗商品及汇率，多数据源按优先级自动回退
- **精确记账** — 基于交易批次（Lot）的记账模型，买入和卖出支持按金额或份额操作，成本、收益、分红自动计算
- **绩效分析 & 历史快照** — 自动记录组合净值快照，计算 TWR、XIRR、最大回撤、夏普比率（Sharpe）、索提诺比率（Sortino）并支持基准对比
- **资金管理** — 入金、出金、跨组合转账、币种换算，完整资金流水与本金统计
- **再平衡面板** — 目标资产配置 / 标签目标 vs 实际配置可视化，偏离自动告警
- **实时同步** — SSE 实时推送价格与账户同步事件，可配置自动同步间隔
- **通知推送** — Telegram / Bark 推送价格预警、偏离预警、组合周报
- **备份与导入导出** — 支持全局数据备份与恢复、组合 CSV 导出、持仓 CSV 模板下载与导入
- **多种认证与多用户** — 用户名密码、OIDC/SSO、WebAuthn 通行密钥，支持管理员用户管理
- **多币种支持** — 持仓、资金、净值均支持多币种，可配置显示货币

## 技术栈

- **后端**：Go 1.27、CloudWeGo Hertz、GORM、PostgreSQL
- **前端**：React 19、TypeScript、Vite+ (`vp`)、Tailwind CSS 4、Recharts
- **部署**：Docker（`chainguard/static` 多阶段精简镜像）、Podman Quadlet、GitHub Actions（CI 与 `ghcr.io` 多架构镜像构建）

## 快速开始

### Docker Compose（推荐）

```bash
# 克隆项目
git clone https://github.com/KateScarlet/portfolio-management.git
cd portfolio-management

# 启动（如无外部 PostgreSQL，可先取消注释 docker-compose.yaml 中的 postgres 服务）
docker compose up -d
```

首次访问 `http://localhost:3000` 时，Web 引导界面会指引你完成数据库配置和管理员账户创建。

仓库同时提供 [quadlet/](quadlet/) 目录下的 Podman Quadlet 配置，以及 GitHub Actions 自动构建的 `ghcr.io/katescarlet/portfolio-management`（`linux/amd64`、`linux/arm64`）镜像。

### 本地开发

本地开发需预先准备 PostgreSQL 数据库和 Go 1.27+ 环境，前端使用 `pnpm` / Vite+ (`vp`)。

```bash
# 后端
cp config.yaml.example config/config.yaml
# 编辑 config/config.yaml 填写数据库连接
go run ./cmd/server

# 前端（另开终端）
cd web && pnpm install && vp dev
```

如果已安装 `just` 和 `air`，也可以直接使用 [justfile](justfile) 中的常用命令：

```bash
just dev            # 同时启动前后端开发服务器
just build          # 构建前端与后端（含 Windows amd64 交叉编译）
just lint           # 前后端代码检查
just fmt            # 前后端代码格式化
```

## 配置

配置文件位于 `config/config.yaml`，首次启动可通过 Web 引导界面自动生成。

```yaml
# 数据库
database:
  type: postgres
  dsn: postgres://user:pass@localhost:5432/portfolio?sslmode=disable

# 安全（可选，留空时由程序或引导流程处理）
# jwtSecret: your-jwt-secret
# encryptionKey: your-encryption-key   # 用于加密账户同步凭据
# cookieSecure: true                   # HTTPS 环境下建议开启

# OIDC/SSO（可选）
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

## 账户自动同步

支持将以下账户接入系统自动同步持仓、余额及部分交易/分红流水（凭据通过 `encryptionKey` 加密存储）：

| 平台 | Provider ID | 认证与同步说明 |
|------|-------------|----------------|
| Binance（币安） | `binance` | 只读 API Key，同步现货、资金账户、美股（`EQ_*`）及代币化美股估值与流水 |
| Charles Schwab（嘉信理财） | `schwab` | Trader API（OAuth 2.0），同步美股/ETF 持仓、成本均价、现金余额与流水（Refresh Token 7 天有效） |
| 同花顺爱基金 | `thsfund` | 官方扫码授权（PKCE），同步公募基金持仓、钱包余额及申购/赎回/分红流水（自动轮换 Refresh Token） |

## 行情数据源

系统支持以下数据源，每个市场可配置多个源按优先级回退：

| 数据源 | 支持市场 |
|--------|----------|
| 东方财富 | A股、港股、美股、基金、国内大宗商品 |
| 雅虎财经 | 美股、港股、A股、加密货币、国际大宗商品、汇率 |
| 新浪财经 | 美股、A股、港股、汇率 |
| 腾讯财经 | A股、港股、基金 |
| CoinGecko | 加密货币 |

## 通知渠道

| 渠道 | 说明 |
|------|------|
| Telegram | 通过 Bot API 推送，支持文本和图文消息 |
| Bark | iOS 推送通知，支持自建服务端 |

## 健康检查

服务提供无需鉴权的容器探针端点（均支持 `GET` / `HEAD`，返回 `Cache-Control: no-store`）：

- `/healthz`：存活探针（Liveness），进程存活时返回 `200 OK`。
- `/readyz`：就绪探针（Readiness）：
  - 正常模式下会探测 PostgreSQL 连通性（2s 超时），正常返回 `200 OK`，异常或优雅停机期间返回 `503 Service Unavailable`。
  - 首次启动的初始化向导模式下返回 `200 OK`，并标记 `mode: "setup"`、`checks.database: "unconfigured"`。

由于运行镜像基于无 shell 的 `chainguard/static`，二进制内置了本地探针子命令 `./server --healthcheck`（可选参数 `--healthcheck-url`、`--healthcheck-timeout`），已在 `Dockerfile`、`docker-compose.yaml` 和 `quadlet/portfolio-management.container` 中配置。

## 测试与检查

```bash
# 后端（需要可用的 PostgreSQL 测试库）
TEST_DB_DSN="postgres://postgres:postgres@localhost:5432/portfolio_test?sslmode=disable" \
  go test -race -count=1 ./...
golangci-lint run

# 前端
cd web
vp run format:check
vp run lint
vp run typecheck
vp run test
vp run build
```
