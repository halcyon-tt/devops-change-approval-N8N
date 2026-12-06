# Auto-PR — AI 驱动的代码变更合规门禁与自动化审批平台

`Auto-PR` 是一个面向研发团队的 **GitOps 变更风险评估与发布审批门禁系统**。基于 **Go (Fiber v3) + PostgreSQL + Redis + Next.js 16 + n8n** 构建，自动捕获 GitHub `push` / `pull_request` 事件，拉取真实代码 Diff 进行 **“确定性静态安全扫描 + AI 语义审查”**，并结合可配置策略实现低风险自动放行 / 自动合并、高风险阻塞 PR 并推送飞书审批卡片。

## 系统架构

```mermaid
flowchart LR
    GH[GitHub Push / PR] -->|HMAC-SHA256 Webhook| API[Go Fiber API + Redis Lua 限流]
    API -->|SetNX 幂等去重| RD[(Redis 缓存 / 限流)]
    API -->|Outbox 事务| PG[(PostgreSQL + n8n_jobs)]
    PG -->|FOR UPDATE SKIP LOCKED| WK[Go JobWorker + 静态安全门禁]
    WK -->|Policy + Diff| N8N[n8n + LLM 审查]
    WK -->|Commit Status / Auto-Merge| GH
    WK -->|Interactive Card| FS[飞书群机器人通知]
```

## 核心特性与工程亮点

* **GitHub PR 硬性阻塞门禁**：通过 GitHub Commit Statuses API（`Auto-PR Gate`）与分支保护规则联动，未审批通过或合规失败时锁定 PR 合并按钮；审批或打回时自动在 PR 下发表评论。
* **确定性静态门禁 + AI 混合双引擎**：在 AI 评估之外强制执行正则安全扫描（硬编码密钥/私钥、`DROP`/`TRUNCATE` 破坏性 SQL、敏感目录前缀命中），防止 LLM 幻觉漏放高危变更。
* **Policy-as-Config 动态策略 & 封网窗口**：支持按仓库（或 `default` 全局）配置自动放行、自动 Squash Merge、单测要求、敏感目录前缀、自定义自然语言规则，以及**周五 18:00 后封网窗口**（`hotfix/` 分支可豁免自动检查）。
* **高可靠异步调度（Transactional Outbox）**：基于 PostgreSQL `n8n_jobs` + `FOR UPDATE SKIP LOCKED` 实现异步任务抢占与指数退避重试（`5s -> 30s -> 120s`），避免同步等待 LLM 导致 Webhook 超时。
* **Redis 缓存治理与分布式限流**：
  * `PolicyRepository` 使用 `Cache-Aside` + `singleflight` 防击穿 + 随机 TTL 防雪崩 + 短 TTL 兜底防穿透；
  * `RateLimit` 中间件基于 Redis `ZSET` + 原子 Lua 脚本实现滑动窗口限流；
  * `X-GitHub-Delivery` 通过 `SET NX EX` 快速拦截重复 Webhook 投递。
* **弹窗内代码 Diff 预览与飞书联动**：管理员可在 `/admin` 审批台直接查看红删绿增的代码 Diff 预览与 AI 摘要完成审批；高风险待办及审批结果自动推送飞书交互卡片。

## 技术栈

* **后端**：Go 1.26、Fiber v3、pgx/v5（PostgreSQL 16）、go-redis/v9（Redis 7）、JWT + GitHub OAuth2
* **工作流与 AI**：n8n（Webhook + GitHub Commit Diff API + OpenAI Structured Output）
* **前端**：Next.js 16 (App Router)、React 19、TypeScript、Tailwind CSS v4、shadcn/ui
* **测试与 CI**：`httptest` Mock 单元测试、GitHub Actions（`go vet`、`go test -race`、`next build`）

## 本地快速启动

### 1. 启动基础设施（PostgreSQL + Redis）
```bash
docker compose up -d
```

### 2. 配置后端环境变量并执行数据库迁移
在 `backend/.env` 中配置核心环境变量：
```env
PORT=8080
FRONTEND_URL=http://localhost:3000
APP_BASE_URL=http://localhost:8080
DATABASE_URL=postgres://postgres:postgres@localhost:5434/n8n_saas?sslmode=disable
REDIS_ADDR=localhost:6379
JWT_SECRET=your_jwt_secret
GITHUB_CLIENT_ID=your_oauth_client_id
GITHUB_CLIENT_SECRET=your_oauth_client_secret
GITHUB_WEBHOOK_SECRET=your_webhook_secret
GITHUB_STATUS_TOKEN=your_github_pat
N8N_WEBHOOK_URL=https://your-n8n-instance/webhook/client-onboarding-readiness
FEISHU_WEBHOOK_URL=https://open.feishu.cn/open-apis/bot/v2/hook/xxx
FEISHU_WEBHOOK_SECRET=optional_feishu_sign_secret
```

执行数据库迁移并启动后端：
```bash
cd backend
go run ./cmd/migrate
go run ./cmd/api
```

### 3. 启动前端
```bash
cd frontend
npm install
npm run dev
```

### 4. 导入 n8n 工作流
将仓库中的 [workflows/compliance-check.json](workflows/compliance-check.json) 导入 n8n，绑定大模型 Credential 后开启 Publish，并将 GitHub 仓库 Webhook（`Pushes` & `Pull requests`）指向 `/webhooks/github` 即可。

## 运行测试
```bash
# 后端单元测试
cd backend
go test -v ./...

# 前端类型检查与构建
cd frontend
npm run build
```
