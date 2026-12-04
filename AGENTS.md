# AGENTS.md — spreader 项目工作约定（面向 AI 编码代理）

> 本文件是 AI 编码代理进入本仓库的**第一入口**。
> 动代码前先读它，并据此直接定位目标代码——**不要**退化成全仓库模糊搜索或逐行读注释。
>

> **优先级**：对话中用户的明确指令 > 距被改文件最近的 `AGENTS.md` > 本文件。
> 与 `README.md` 的分工：`README.md` 给人看，本文件给代理看。
>
> **以配置为准，不要抄清单**：命令、lint 规则、版本、CI 步骤的权威来源是 `Makefile`、
> `.golangci.yml`、`.github/workflows/` 与 `package.json`。本文件不复制这些清单——
> 复制必然过期。需要细节时去读权威文件，不要依赖本文件对它们的记忆。
>
> **多份 AGENTS.md 按就近原则生效**：目录级文件有 `web/AGENTS.md`（前端）、
> `app/AGENTS.md`（Go 后端）、`app/domain/<域>/AGENTS.md`（领域级，过渡期含
> `app/identity/AGENTS.md`）与 `pkg/AGENTS.md`（Go 共享库）。改动某个目录内的文件时，
> **就近的那份优先**；本文件只覆盖仓库级规则，不重复语言级细节。

---

## 0. 项目速览

| 项 | 说明 |
| --- | --- |
| 项目 | **spreader** — 开源社交媒体平台（发布 / 信息流 / 互动 / 私信 / 关系 / 搜索） |
| 形态 | **模块化单体**：一个后端进程，业务域是 Go 包；只在有实测信号时才拆分进程 |
| 后端 | Go 1.26.1 + Kratos v3，明文 JSON 结构体 + 显式 HTTP 路由 |
| 前端 | React 19 + Vite + TypeScript + Zustand + React Router（`web/`） |
| 数据与中间件 | PostgreSQL / Redis / Prometheus + Grafana（对象存储与全文检索尚未接入） |
| 许可证 | MIT（见 `LICENSE`） |

---

## 1. 概述

spreader 是一个覆盖完整链路的社交媒体平台：发布内容、消费信息流、点赞/评论/转发、
关注与拉黑、私信与通知、搜索与话题、内容审核与处置。它按**模块化单体**构建：一个后端
进程同时承载 HTTP、异步任务与定时任务；业务域之间靠 Go 包隔离，而不是靠网络跳数。
只有当出现实测信号（长连接耗尽内存、转码拖累请求延迟、重启导致连接断开）时才拆出
进程——而业务域**永远**不按进程拆分。

产品需求在 PRD 里，架构与技术选型在架构设计文档里（位置与有效范围：§9）。

---

## 2. 仓库结构（导航地图）

单模块仓库（一个 `go.mod`，module 路径 `github.com/phantom5099/spreader`）。`app/` 采用
**横向职责分层 × 垂直业务分域（路线 A 二维矩阵）**：第一级按运行时与架构职责切横层，第二级按接入端或业务域切纵包；
开发期由 `cmd/server` 单进程全量装配，高流量期按第一级横层直接编译独立扩容进程，业务域**永远**不按进程拆分。

**目录规则：目录跟着代码走，绝不预置。** 只有当第一行代码要写的时候，才创建对应的
`app/domain/<domain>/`、`app/edge/<surface>/<feature>/` 或 `app/job/<worker>/`（现有 `app/identity/`
为过渡目录，将在 `PR-0.2` 拆迁入二维结构）。空脚手架目录会误导架构认知，而且本来也不会被 git 跟踪。

```
.
├── app/
│   ├── arch_test.go            # 静态架构守卫：强约束单向层间依赖与包命名边界
│   ├── cmd/                    # 进程装配入口（默认单进程 server；高流量按角色拆 api/admin/realtime/worker）
│   ├── configs/                # 本进程的运行配置（base 叠加，不含密钥）
│   ├── edge/                   # 接入与跨域编排层（唯一持有 HTTP/WS 路由与传输 DTO 的横层）
│   │   ├── client/             # C 端 /v1/* 路由、DTO 与多域并发读水合/写前置核验
│   │   ├── admin/              # 管理端 /v1/admin/* 路由与跨域检索处置编排
│   │   └── realtime/           # WebSocket 长连接网关与分片下行广播
│   ├── job/                    # 异步任务层（Outbox 中继、写扩散、机审、检索同步、生命周期清理）
│   ├── domain/                 # 纯垂直原子领域层（零 HTTP 依赖，同层严禁横向互调）
│   │   └── <domain>/           # 唯一公开面 <domain>.go；内部模型与存储实现锁在 internal/
│   └── platform/               # 进程级技术设施（config / metrics / httpx，不认识任何领域类型）
├── pkg/                        # 可复用纯技术库（零 app/ 依赖；目前为空，不要预先创建内容）
├── deploy/
│   ├── compose/                # 本地依赖编排（开发）
│   └── k8s/                    # Kubernetes 清单（生产）
├── Dockerfile                  # 镜像构建（CGO_ENABLED=0，静态链接）
├── web/                        # 前端（客户端 web/src + 管理台 web/admin，独立 Vite 工程）
├── .github/workflows/          # CI：ci.yml（后端）/ web-ci.yml（前端）
└── Makefile                    # 后端开发命令入口
```

各横层职责、单向依赖红线与原子领域包规则：见 `app/AGENTS.md`。

---

## 3. 快速定位（我要改 X —— 它该放哪？）

| 你想做什么 | 去哪里 |
| --- | --- |
| 增改 C 端对外端点 / 请求响应体 / 跨域读水合 | `app/edge/client/<feature>/`（路由、DTO 与薄 Handler/Assembler） |
| 增改管理端对外端点 / 跨域检索与处置编排 | `app/edge/admin/<feature>/` |
| 改 WebSocket 实时长连接网关 | `app/edge/realtime/` |
| 改异步事件消费 / Outbox 中继 / 定时清理任务 | `app/job/<worker>/` |
| 改原子业务能力（领域模型 / 用例 / 仓储接口） | `app/domain/<domain>/internal/<subpkg>/`（由 `<domain>.go` 公开暴露） |
| 改领域存储 / 缓存 / 外部通道适配器实现 | `app/domain/<domain>/internal/platform/<store>/` |
| 改配置字段或配置文件 | `app/platform/config/` + `app/configs/` |
| 改进程装配与启动逻辑 | `app/cmd/server/main.go`（及按角色入口 `app/cmd/*`） |
| 改可复用纯技术共享库 | `pkg/`（约束见 `pkg/AGENTS.md`） |
| 改前端客户端页面 / 管理台页面 | `web/src/pages/` / `web/admin/pages/` |
| 改前端组件 | `web/src/components/<module>/`（客户端）/ `web/admin/components/`（管理台） |
| 改前端数据访问 | `web/src/mocks/api.ts`（客户端）/ `web/admin/mocks/adminApi.ts`（管理台；见 `web/AGENTS.md`） |
| 改前端类型定义 | `web/src/types/` / `web/admin/types.ts` |
| 改前端全局状态 | `web/src/stores/`（Zustand） |
| 改前端设计令牌 / 主题 | `web/src/styles/` |
| 改构建、镜像或 CI | `Makefile`、`Dockerfile`、`deploy/`、`.github/workflows/` |

---

## 4. 开发原则（硬性要求）

### 4.1 注释：越少越好

- **一个注释块最多 3 行。** 超了就拆开或砍掉。
- 注释解释**为什么**（不显然的权衡、坑、约束），**绝不**复述代码做了什么。
- 不要大段块注释，不要把注释当设计文档，不要逐行批注。
- 导出标识符保留 `revive` 要求的文档注释——同样不超过 3 行。

### 4.2 工作范围：只做被要求的事

- **严格只执行用户本轮要求的事。** 不扩张、不外推、不顺手优化。
- **用户本轮没有明确要求改代码，就不改任何源码**（读、分析、提方案、回答都可以）。
- 不要顺手重构、重排格式、升级依赖、改配置、动 CI 或改文档——除非明确要求。
- 不要自作主张新增依赖（Go 模块 / npm 包 / 素材）。
- 需求不清楚时，先做最小范围的只读调查（本文件、目标文件）；仍不清楚就**问**——不要猜着改。
- 改动必须是**最小必要改动**：一处胜过两处。
- **先回答，再动手**：用户提问时，先用文字回答，再考虑要不要改。
- **删除前确认**：看起来是有意为之的代码或行为，不得自行删除；先问，确认后再动。
- **绝不能为了让检查通过而降级代码**：类型或 lint 报错时，修根因（升级依赖、改正代码）。
  **不要**使用 `any`、`@ts-ignore`、无理由的 `//nolint` 或删掉逻辑来绕过。
- 用户指令与本文件冲突时，先说明冲突、请求确认，再决定是否覆盖规则。

### 4.3 行为边界（禁止事项）

- 绝不把「看起来对」当成「做完了」——没验证过就明说没验证。
- **绝不为通过检查而删除或跳过已有用例、放松 lint 规则。** 已有测试失败就如实报告，不要掩盖。
- 绝不臆造接口、字段、命令或文件路径；不确定就查本文件或读源码。
- 绝不提交构建产物（`bin/`、`dist/`、`node_modules/` 等）、密钥或 `.env`。
- 回复：不要客套，不要「你说得对」式附和，不要 emoji。给结果和事实；
  有不同意见时，**明确说出同意或不同意**。

### 4.4 细节归属：具体实现写进源码注释，不进 AGENTS.md

- **本文件只写规则，不写实现。** 字段的含义与取值、函数的执行步骤、某个分支为什么这么写、
  单条 SQL 的语义、某个 DTO 的每个成员——这些写在**离代码最近的注释**里。
- 判据是**作用域**：一句话只对某个类型/函数/分支成立 → 写注释；对多个文件、多类改动都成立
  → 才写进本文件或对应目录的 AGENTS.md。
- 写注释不等于写文档：字段只交代**含义与约束**（可取值、单位、来源），不复述代码怎么算；
  行尾一两句即可，不因「要说清楚」而凑成段落。
- 不要在 AGENTS.md 里维护**字段字典、函数清单、接口签名副本**：它们随代码变化，抄进文档
  就必然过期，而过期的文档比没有更糟。
- 写新代码时**先写注释**：如果一条信息在源码里找不到合适的落脚处，说明它可能是跨文件的
  结构性规则，那才属于本文件或相应目录的 AGENTS.md。

---

## 5. 代码约定

### 5.1 通用

- 缩进、换行符与编码由 `.editorconfig` 决定（Go 用 tab，其余 2 空格，UTF-8 + LF）。
- **只在真正要提交或交付时**才跑全量检查（命令：§7、`app/AGENTS.md`、`web/AGENTS.md`）。
  日常改动按 §6.3 只跑最窄的那几项。

### 5.2 分语言约定（按目录就近适用）

- Go（`app/`、`pkg/`）→ `app/AGENTS.md`；共享库还有额外约束，见 `pkg/AGENTS.md`。
- TypeScript / React（`web/`）→ `web/AGENTS.md`。

### 5.3 契约与接口约定

- **HTTP/WS 面就是契约，统一收口在 `app/edge/`。** 没有 IDL、没有代码生成：路由与传输 DTO 只在
  `app/edge/{client,admin,realtime}` 中显式声明，`app/domain/*` 保持纯 Go 协议无关。
- **单向层间依赖与窄接口注入。** 依赖方向固定为 `cmd → {edge, job} → domain → platform → pkg`，
  由 `app/arch_test.go` 自动拦截违规引用。`domain/*` 同层之间严禁互相 import；跨层或跨模块调用在消费方声明窄 Go 接口，
  由 `cmd/` 装配注入，且跨包只能引用公开包（`internal/` 由编译器强制隔离）。
- **JSON 约定**（没有 schema 工具校验，必须自觉）：字段名 `snake_case`；64 位整数保持数字类型；
  枚举用大写字符串名（`LOGIN_TYPE_PHONE_OTP`）；可选字段为空时省略。
- **业务错误码**是带类型的字符串常量（`login.ErrorReason`），不用内联字面量，且属于公开契约——
  改名就是破坏性变更。
- 对外错误体统一为 `application/problem+json`（RFC 9457），并带机器可读的业务码。
- **同一份状态只有一个写入者**：某类状态只有唯一归属 `domain` 能写；跨域读水合在 `edge/` 并发完成，
  跨域状态推进经事务发件箱交由 `job/` 异步编排，严禁跨 `domain` 开启数据库大事务。
- **配置与密钥**：镜像里不含配置和密钥，全部由环境注入。绝不提交密钥、证书或 `.env`（另见 §10）。
- **私有文档**：`docs-hide/` 与 `docs-ignore/` 在 `.gitignore` 里，不提交（用途：§9）。

---

## 6. 测试原则

### 6.1 测试层次

按需选择，不要为撑场面堆测试：

| 类型 | 目的 | 典型做法 |
| --- | --- | --- |
| 单元（白盒） | 验证函数/方法的内部逻辑与分支 | Go `go test`；前端 Vitest，测试文件与源码同目录（`*.test.ts`） |
| 集成 | 验证组件间协作（模块 + 真实依赖） | 起 `deploy/compose` 依赖后运行 |
| 契约 | 验证 HTTP 契约没被破坏 | 端点测试：状态码、响应字段、错误码 |
| 冒烟 | 快速确认「能起来、主路径能走」 | 构建 + 启动 + 探活 |
| 端到端 / 黑盒 | 只从输入输出去验证 | 走外部 HTTP/WebSocket 接口 |
| 回归 | 修 bug 后确认原有行为仍成立 | 重跑相关用例 |
| 竞态检测 | 并发正确性 | `go test -race` |

回归只重跑**相关**用例（见 §6.3）；另外 §6.4 列出的「无意义验证」不算测试。

### 6.2 本项目的命令

- 后端全量门禁：`make check` —— 与 CI 同一串命令（build → vet → lint → test `-race`）。
- 后端收窄：`go test ./app/domain/<domain>/...`、`go test ./app/edge/...` 或架构边界检查 `go test ./app/`，
  只测你动过的包。不要一上来跑全量（§6.3）。
- 包范围固定用 `./app/... ./pkg/...`，绝不用 `./...`：`./...` 会扫到 `web/node_modules` 里的第三方 Go 包，
  那个目录只有 `npm install` 之后才存在，于是扫到的包集合取决于机器。
- `-race` 需要 `CGO_ENABLED=1` 加 C 工具链。本地跑不了就交给 CI——不要删 `-race`，
  否则本地那次就不再是 CI 的忠实副本。
- 前端：见 `web/AGENTS.md`。

### 6.3 跑多少才合适

- **跑最相关的最小检查**：优先动过的包或文件对应的用例，其次是该模块的检查。
  **不要**一开始就反复跑全量。
- **全覆盖是 CI 的职责**：本地不要重复跑已经通过的东西。只有用户要求、诊断 CI 失败、
  或改动确实影响全仓时，才在本地跑全量。
- 改完之后默认只跑与改动相关的测试；过了就够，不需要「把每条命令都跑一遍」。
- 除非被要求，**不要**启动 `bun run build` 这类耗时的完整构建。

### 6.4 不做无意义的「验证」（常见错误）

不要为了「证明干了活」去跑不携带任何信息的检查。以下一律不做：

- **确认目录或文件存在**（`ls`、`test -d`、`find` 看目录建没建）——
  文件系统自己会说话，这**不是**测试。
- 打印配置文件以确认「能读 / 能打开」。
- 没有断言、没有可被推翻的假设的空跑（例如编译一个只有 `package main` 的程序）。
- 重跑一个已经通过的命令来「确认环境没问题」。
- 复述 lint / typecheck / CI 已经覆盖、产生不了新信息的检查。

唯一判据：**这次运行要推翻哪个具体假设？** 答不上来就别跑。
测试针对代码行为（输入 → 输出 / 副作用），不针对一条命令就能看清的文件系统状态。

### 6.5 硬性要求：不留测试残留

- **仓库里不留测试残留。** 为验证临时写的测试文件、脚本、样例数据，**验证完必须删除**，
  把工作区恢复到「只有被要求的改动」的状态。
- **已有**测试文件（如 `web/src/utils/*.test.ts`）不受此限；绝不删除或跳过。
- 绝不为让测试通过而改断言、跳过用例或删用例；失败就如实报告。
- 一次性脚本放 `tmp/`（已在 `.gitignore` 里），**用完删掉**。不要把多行脚本压进一条命令，
  也不要把临时测试文件写进源码目录。
- 测试素材必须符合 §10 的合规红线；不得使用第三方截图、真实用户数据等。

---

## 7. 常用命令（仓库根目录）

```bash
# ---- 后端 ----
make help          # 列出全部目标
make init          # 一次性初始化：.env + 依赖
make run           # 用 app/configs/server.yaml 启动服务
make check         # CI 检查的全部内容：build -> vet -> lint -> test -race
make fmt           # 格式化（gofmt + goimports）
make lint-fix      # golangci-lint --fix

make compose-up    # 起本地依赖（PG/Redis/Prometheus/Grafana）
make compose-down  # 停本地依赖（保留数据卷）
make compose-clean # 停并删除数据卷

make loadtest-db   # 创建压测库（幂等）
make loadtest      # 用压测 profile 启动进程（连独立库）
```

本地依赖端口（`deploy/compose`）：PostgreSQL `15432`、Redis `16379`、
Prometheus `19090`、Grafana `13000`。

环境变量模板：`.env.example`。镜像里不含配置和密钥，全部由环境注入。

> 构建与启动进程：`app/AGENTS.md`。前端命令与演示账号：`web/AGENTS.md`。

---

## 8. 提交与 CI

- **只在明确要求时提交。** 不要自行执行 `git commit` / `git push` / `git add`。
- **绝不执行会毁掉别人工作的 Git 命令**：`git reset --hard`、`git checkout .`、
  `git clean -fd`、`git stash`、`git commit --no-verify`、force push。
- 提交信息用祈使语气；推荐 Conventional Commits：`feat(feed): 显示「↑ N 条新内容」提示`。
- CI 门禁（`.github/workflows/`，以文件为准）：
  - `ci.yml`：`golangci-lint` / `go build` / `go vet` / `go test -race`。
  - `web-ci.yml`：`bun install --frozen-lockfile` / `lint` / `typecheck` / `test` / `build`。
- 不要绕过 hook 或跳过检查；修根因，而不是用跳过参数。

---

## 9. 信息优先级

来源冲突时：**源码与配置 > 本文件 > README > docs-hide**。`docs-ignore` 不参与。

---

## 10. 安全与合规红线（强制）

本项目以源码形式公开发布，所以进入仓库的任何东西都会被再分发。

- **绝对禁止**提交：第三方产品的截图/录屏/设计稿、第三方 logo 与品牌素材、
  未授权的图片/字体/音频、来源不明或授权不兼容的代码，以及**真实用户数据**
  （姓名、手机号、身份证号、头像等）。
- **不要照抄像素**：不逐像素复刻第三方产品界面，不复制其图标形状与文案，不声称与任何产品有关联。
- 添加依赖前先查许可证：**禁止** GPL/AGPL/LGPL/SSPL/BSL；MIT/ISC/Apache-2.0/BSD 可以；
  需要署名的（如 CC-BY）必须记录。
- 绝不提交密钥、证书或 `.env`；配置与密钥一律由环境注入。

---

## 11. 修改本文件

- 本文件是**活文档**。项目结构、命令或约定变化时应更新它——但**只在用户明确要求时**。
- 语言级细节属于各目录文件（`web/AGENTS.md` / `app/AGENTS.md` / `app/domain/<域>/AGENTS.md`
  （过渡期含 `app/identity/AGENTS.md`）/ `pkg/AGENTS.md`），不要让它们回流到这里。
