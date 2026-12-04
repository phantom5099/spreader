# AGENTS.md — app/（Go 后端）工作约定

> 本目录采用**路线 A 二维分层矩阵**（横向职责分层 × 垂直业务分域）。
> 开发期全部代码在单进程 `app/cmd/server` 中装配运行；高流量期按第一级横层直接拆分为
> `app/cmd/{api,admin,realtime,worker}` 独立扩容进程，业务域**永远**不按进程拆分。
> 改动本目录下的文件时，**本文件优先于根 `AGENTS.md`**；领域目录若有专属 `AGENTS.md`，以更近者为准。

## 二维目录结构（横层 × 纵域）

```
app/
├── arch_test.go               # 静态架构门禁：单向层间依赖、协议隔离与包命名检查
├── cmd/
│   └── server/main.go         # 默认单进程装配入口（配置、基础设施、依赖注入、生命周期；高流量期增配 api/admin/realtime/worker）
├── configs/                   # 进程运行配置（base 叠加，不含密钥）
├── edge/                      # 横层 1：接入与跨域编排层（唯一持有 HTTP/WS 路由与传输 DTO）
│   ├── client/                # C 端 /v1/* 路由、DTO 校验、多端裁剪与跨域并发水合
│   ├── admin/                 # 管理端 /v1/admin/* 路由（可挂独立内网端口）与跨域检索处置编排
│   └── realtime/              # WebSocket 长连接网关、心跳扫描与分片下行广播
├── job/                       # 横层 2：异步任务与批处理层（outbox / fanout / moderation / searchsync / lifecycle）
├── domain/                    # 横层 3：纯垂直原子领域层（零 HTTP 路由依赖，同层严禁互调）
│   └── <domain>/
│       ├── <domain>.go        # 唯一公开面：Deps / New / 领域用例 / 纯 Go 领域类型与哨兵错误
│       ├── infra.go           # 可选：该域自持的连接池与生命周期
│       └── internal/          # 从域外不可达——编译器强制
│           ├── <subpkg>/      # 领域模型、业务用例与仓储接口（model.go / service.go / repository.go）
│           └── platform/      # 适配器实现：postgres / redis / 外部通道客户端
└── platform/                  # 横层 4：进程级技术底座，不认识任何领域类型
    ├── config/                # 配置加载、base 叠加与环境校验
    ├── metrics/               # 按路由 RED 指标、/metrics 与 pprof 管理端口
    └── httpx/                 # 请求限幅、panic 恢复、RequestID、problem+json 编码器
```

- **目录跟着代码走，绝不预置空目录**：只有当某个接入特性、异步任务或领域包落下第一行代码时才创建对应目录。
- **子目录内禁止再建 `cmd/` 或 `configs/`**：进程入口只在 `app/cmd/`，配置只在 `app/configs/`。
- **过渡期说明**：现有 `app/identity/` 正在向 `app/domain/identity/` + `app/edge/client/auth/` + `app/job/lifecycle/` 拆迁（`PR-0.2` 完成后移除顶层 `app/identity/`）。

## 单向依赖铁律与静态门禁（`app/arch_test.go`）

层间调用方向严格单向向下，每次 `go test` 自动执行静态 AST/包导入门禁校验：

```
app/cmd/* ──► { app/edge/*, app/job/* } ──► app/domain/* ──► app/platform/* ──► pkg/*
```

四条硬性红线（违反即测试红灯拒合）：

1. **原子域零横向耦合**：任何 `app/domain/<x>` **禁止 import** 任何兄弟域 `app/domain/<y>`。
2. **领域层协议无关**：任何 `app/domain/*` **禁止 import** `app/edge/*`、`app/job/*`、`app/cmd/*` 及 Kratos HTTP 传输包（`kratos/v3/transport/http`）；除 `internal/platform/` 出站客户端外，领域核心代码**禁止 import** `net/http`。
3. **接入面物理隔离**：`app/edge/client`、`app/edge/admin`、`app/edge/realtime` 三者**禁止互相 import**，且均不得反向 import `app/job/*` 或 `app/cmd/*`；`app/job/*` 同样不得 import `app/edge/*` 或 `app/cmd/*`。
4. **禁建无归属垃圾桶包**：`app/` 与 `pkg/` 下禁止创建 `common`、`shared`、`util`、`utils`、`models`、`orchestrator` 目录或包。

## 横向各层职责与协作边界

### 1. `edge/`（薄接入与跨域编排层）

- **HTTP/WS 契约唯一归属地**：所有路由注册、HTTP 请求/响应 DTO、路径/查询参数解析只存在于 `edge/`。
- **拒绝多余中间层**：`edge/{client,admin}` 只设一层薄 Handler / Assembler，**不再套一层 `edge service`**。单域接口直接完成 `HTTP DTO → domain 调用 → HTTP DTO`。
- **跨域读聚合零 $N+1$**：信息流、个人主页、综合搜索等跨多域视图，在 `edge` Handler 内用 `errgroup.WithContext` 并发调用各 `domain` 的批量读取方法（`BatchGet*`）组装，严禁在循环内单条查库或调域。
- **禁止跨 `domain` 数据库大事务**：跨域同步写（如发布动态）先并发调用相关域做只读前置校验（如媒资就绪、关系与黑名单），随后只调用**唯一主归属域**执行本地单域事务（同事务写业务表与 `outbox_events`）。

### 2. `job/`（异步流处理与长流程 Saga）

- 跨多域状态推进与后台批处理统一收口至 `job/`：`outbox`（事务发件箱 `SKIP LOCKED` 中继）、`fanout`（普通创作者收件箱写扩散与分片计数批量落库）、`moderation`（异步机审流水线）、`searchsync`（检索索引与热榜同步）、`lifecycle`（冲突账号合并迁移、注销冷静期到期清理、限时内容与处罚到期处理）。
- 所有任务消费逻辑必须按**至少一次投递（At-Least-Once）**设计幂等保护。

### 3. `domain/`（纯垂直原子领域层）

规划中的 10 个原子业务域（等第一行代码落下时再创建 `app/domain/<domain>/`）：

| 原子域 | 职责与状态归属 |
| --- | --- |
| `identity` | 账号、登录（登录即注册）、验证码、会话令牌、资料与 `@handle`、绑定合并状态机、注销冷静期、用户设置（过渡期位于 `app/identity`，细节见 `app/identity/AGENTS.md`） |
| `relation` | 关注、粉丝、全局双向黑名单（Block）、用户/话题静音（Mute）、5 级可见范围规则判定 |
| `media` | SHA-256 秒传去重、S3 分片直传任务与预签名、魔数校验、转码状态与多档位 HLS 元数据 |
| `content` | 文字/多图/短视频/引用动态生命周期、24h 限时动态截断、敏感标记、LWW 草稿箱 |
| `feed` | 粉丝收件箱读写、大 V 发件箱归并、推荐多路召回与时间序降级、负反馈撤销、浏览与点赞历史 |
| `interaction` | 点赞、收藏、分片计数缓冲、两层评论树、`@` 提及记录、多场景统一举报受理 |
| `message` | 单聊/群聊会话与成员角色、幂等消息落库、会话级单调 `seq_id`、已读水位线、限时撤回 |
| `notification` | 站内通知存储、同类互动时间窗聚合去重、免打扰时段判定、外部推送通道抽象 |
| `search` | 话题归一化与关注、时间衰减热榜、`postgres_fts` / `opensearch` 双驱动全文检索与联想词 |
| `moderation` | 独立管理员凭据、机审规则扫描器、待审队列、内容与账号分级处置记录、申诉流转、防篡改哈希链审计日志 |

域内子包按业务资源内聚，**不含 HTTP `handler.go`**：

| 文件 | 职责 |
| --- | --- |
| `model.go` | 纯 Go 领域对象、值类型、状态机与业务不变量；不带传输层或 ORM tag |
| `service.go` | 领域用例与原子业务规则 |
| `repository.go` | **只声明**该领域所需的存储/缓存/外部通道接口；实现放在 `internal/platform/` |
| `errors.go` | 领域哨兵错误与公开业务错误码常量（`ErrorReason`） |

一个文件够用就不要拆；等职责增长后再按上表拆分。

## 依赖倒置：抽象归调用者

核心原则：**接口属于使用它的一方，而不是实现它的一方。**

```
app/domain/<dom>/<dom>.go（或 app/cmd/*）   <- 装配点：构造具体实现并注入调用方
   ├──────────► internal/<subpkg>/          声明 XxxRepository 接口（使用方，零存储依赖）
   └──────────► internal/platform/<store>/  实现 XxxRepository
                        │
                        └── import ──────► internal/<subpkg>/（满足接口、返回领域类型）
```

- **接口由调用者声明**：领域存储接口定义在 `internal/<subpkg>/repository.go`；跨层依赖由 `edge/` 或 `job/` 消费方声明窄接口，在 `cmd/` 注入。**禁止**在 `platform/` 或被调用侧「为了方便 mock」反向定义宽接口。
- **核心领域子包永不 import `internal/platform/`**：`internal/platform/` import `internal/<subpkg>/` 是域内**唯一允许的反向 import**（依赖倒置接缝）。
- **构造函数返回具体类型**，不返回接口；只有一个实现且无需测试替身时，不提前抽空洞接口。
- **驱动错误不外泄**：`internal/platform/` 必须在内部将 `pgx`、`redis` 等驱动错误映射为领域哨兵错误，上层永远不对底层驱动分支。

## 跨包共享：没有共享层

每份状态或概念有且只有一个归属包。跨包协作只有三种合法姿势，**绝不新建 `shared`/`common` 包**：

| 你需要什么 | 怎么拿 |
| --- | --- |
| 标识 / 值类型 / 枚举 / 业务错误码 | 直接引用归属域公开包导出的类型（如 `identity.UserID`） |
| 另一域的部分数据投影 | **消费方在自己包内定义窄投影结构体与转换函数**（防腐层） |
| 另一域的行为能力 | **消费方在 `edge/` 或 `job/` 内声明窄接口**，由 `cmd/` 装配注入 |

`pkg/` 仅承载零业务语义的**纯技术基础设施库**（限流器、Singleflight、事件总线接口等，见 `pkg/AGENTS.md`），严禁塞入任何领域模型。

## 后端改动的落点

| 你想做什么 | 去哪里 |
| --- | --- |
| C 端路由、HTTP DTO、单域适配或跨域并发水合 | `app/edge/client/<feature>/` |
| 管理后台 `/v1/admin/*` 路由与跨域处置编排 | `app/edge/admin/<feature>/` |
| WebSocket 握手鉴权、心跳与下行路由 | `app/edge/realtime/` |
| Outbox 中继、异步事件消费、定时批处理任务 | `app/job/<worker>/` |
| 原子业务模型、状态机、用例与**仓储接口** | `app/domain/<domain>/internal/<subpkg>/`（经 `<domain>.go` 导出） |
| 数据库 SQL、迁移、缓存脚本、外部通道具体实现 | `app/domain/<domain>/internal/platform/<store>/` |
| 跨层依赖装配与进程生命周期 | `app/cmd/server/main.go`（及 `app/cmd/*`） |
| 配置结构体、校验规则与环境 YAML | `app/platform/config/`、`app/configs/` |
| 静态架构依赖守卫 | `app/arch_test.go` |

## Go 代码约定

- 用 `make fmt` 格式化（`gofmt` + `goimports`）；内部 import 分组前缀固定为 `github.com/phantom5099/spreader`。
- 必须通过 `golangci-lint`（根 `.golangci.yml`，启用 `errcheck` / `errorlint` / `govet` / `revive` / `staticcheck` / `gocritic` 等）。
- 错误处理：用 `%w` 包装，用 `errors.Is` / `errors.As` 判定；哨兵错误变量统一以 `Err` 开头（`errname`）。
- 包注释与导出标识符注释满足 `revive`，每个注释块最多 3 行（根 `AGENTS.md` §4.1）。

## 命令

```bash
# 仓库级门禁（根 Makefile）
make check         # build -> vet -> lint -> test -race（扫描 ./app/... ./pkg/...）
make fmt           # gofmt + goimports
make lint-fix      # golangci-lint --fix

# 静态架构边界测试
go test ./app/

# 单个域或接入包测试（绝不用 ./...）
go test ./app/domain/<domain>/...
go test ./app/edge/client/...

# 构建并启动单进程服务
go build -o bin/server ./app/cmd/server
./bin/server -conf app/configs/server.yaml
curl http://127.0.0.1:8000/healthz   # => {"status":"ok"}
```
