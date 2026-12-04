// server 进程入口：加载配置、建立基础设施、装配模块、托管生命周期。
// 只做装配与开关，业务规则一律在模块内部。
package main

import (
	"context"
	"flag"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	kratos "github.com/go-kratos/kratos/v3"
	_ "github.com/go-kratos/kratos/v3/encoding/json" // 注册 application/json codec：Bind/Result 依赖它
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/phantom5099/spreader/app/identity"
	"github.com/phantom5099/spreader/app/platform/config"
	"github.com/phantom5099/spreader/app/platform/httpx"
	"github.com/phantom5099/spreader/app/platform/metrics"
)

func main() {
	os.Exit(run())
}

const (
	// defaultRequestTimeout 请求总预算兜底：配置缺省时的上界。
	// 必须大于 login 包内最宽的 budgetExternal（8s），否则路由级预算会被外层提前截断。
	defaultRequestTimeout = 10 * time.Second
	// cleanupInterval 过期数据清理周期。
	cleanupInterval = 6 * time.Hour
	// cleanupTimeout 单轮过期数据清理的上界：正常 <1s，超时只是防挂死。
	cleanupTimeout = 5 * time.Minute
	// cleanupJitter 首轮启动抖动上限：多副本同时启动时把删除错开，不至于同一秒抢同一批行。
	cleanupJitter = 30 * time.Second
)

// run 装配并运行进程，返回退出码（defer 在此全部收敛）。
func run() int {
	confPath := flag.String("conf", "", "config file path (required unless SERVER_CONF is set)")
	httpAddr := flag.String("http", "", "http listen address (overrides config)")
	flag.Parse()
	if v := os.Getenv("SERVER_CONF"); v != "" {
		*confPath = v
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	if *confPath == "" {
		log.Error("config path required: pass -conf or set SERVER_CONF")
		return 1
	}

	cfg, err := config.Load(*confPath)
	if err != nil {
		log.Error("load config", "err", err)
		return 1
	}
	if err := cfg.Validate(); err != nil {
		log.Error("validate config", "err", err)
		return 1
	}
	production := strings.ToLower(config.Env("APP_ENV")) == "production"
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// ── 基础设施 ──────────────────────────────────────────────
	infra, err := identity.OpenInfra(ctx, cfg)
	if err != nil {
		log.Error("infra", "err", err)
		return 1
	}
	defer infra.Close()

	// ── 管理端点：/metrics + /debug/pprof（严禁公网；集群环境放宽给采集器）──
	admin, err := metrics.StartAdmin(ctx, firstNonEmptyStr(cfg.Metrics.Addr, "127.0.0.1:9100"), log)
	if err != nil {
		log.Error("metrics server", "err", err)
		return 1
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := admin.Shutdown(shutdownCtx); err != nil {
			log.Error("metrics server shutdown", "err", err)
		}
	}()
	metrics.RegisterPGPoolContext(ctx, infra.PGPoolStats)

	startCleanup(ctx, log, infra)

	// ── 模块装配 ──────────────────────────────────────────────
	mod, err := identity.New(identity.Deps{Config: cfg, Infra: infra, Log: log, Production: production})
	if err != nil {
		log.Error("identity", "err", err)
		return 1
	}

	// ── HTTP ─────────────────────────────────────────────────
	// 解析顺序：flag > 配置文件 > 内置兜底。
	httpListen := *httpAddr
	if httpListen == "" {
		httpListen = firstNonEmptyStr(cfg.Server.HTTPAddr, "127.0.0.1:8000")
	}
	reqTimeout := requestTimeout(cfg)
	if reqTimeout < identity.MaxRequestBudget {
		// 配置小于最宽的路由预算时，路由内部设的 deadline 永远不会先到，等于白设。
		log.Warn("request timeout below widest route budget: route budgets will be truncated",
			"configured", reqTimeout.String(), "required_min", identity.MaxRequestBudget.String())
	}
	hs := khttp.NewServer(
		khttp.Address(httpListen),
		// 请求总预算上界。kratos 默认仅 1s，而 SendOtp 路径要跑 6-7 次 Redis + 一次（可能降级的
		// 两次）外部短信/邮件调用，1s 必然超时。此处只做兜底，各路由的真实预算在 login/handler.go 内收窄。
		khttp.Timeout(reqTimeout),
		// 手写路由不走 kratos 的 ctx.Middleware 链，横切设施必须挂在 net/http 层（Filter）。
		// metrics 是 per-route 的（见 identity.Register），这里挂 request ID 与 panic 兜底。
		khttp.Filter(httpx.RequestIDMiddleware),
		khttp.Filter(httpx.Recovery(log)),
		khttp.ErrorEncoder(httpx.ProblemEncoder()),
	)
	mod.Register(hs)
	// 进程级健康检查：与业务路径分开，探针不占用模块的 URL 命名空间。
	hs.Route("").GET("/healthz", func(ctx khttp.Context) error {
		return ctx.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}, metrics.Filter("GET /healthz"))
	hs.Route("").GET("/readyz", func(ctx khttp.Context) error {
		checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := infra.Ready(checkCtx); err != nil {
			return err
		}
		return ctx.JSON(http.StatusOK, map[string]string{"status": "ready"})
	}, metrics.Filter("GET /readyz"))

	app := kratos.New(
		kratos.Name("spreader"),
		kratos.Context(ctx),
		kratos.Server(hs),
	)
	if err := app.Run(); err != nil {
		log.Error("app run", "err", err)
		return 1
	}
	return 0
}

// startCleanup 后台过期数据清理：抖动后先跑首轮，此后每 cleanupInterval 一轮。
//
// 首轮不比 ticker 更早是必要的：进程因扩缩容/发布频繁重启时，纯 ticker 可能永远等不到
// 第一个 6 小时。多副本同时启动靠抖动错开，删除本身已按 SKIP LOCKED 分批，各自不重叠。
func startCleanup(ctx context.Context, log *slog.Logger, infra *identity.Infra) {
	run := func() {
		// 每轮独立超时：清理卡在慢库上必须能自行退出，否则这个 goroutine 再也回不到 ctx.Done()。
		cctx, cancel := context.WithTimeout(ctx, cleanupTimeout)
		st, err := infra.CleanupExpired(cctx)
		cancel()
		// 出错时计数仍含已提交的批次，照常上报：卡住的时候最需要看到「删了多少」。
		metrics.CleanupDeleted("sessions", st.Sessions)
		metrics.CleanupDeleted("login_audit", st.LoginAudit)
		switch {
		case err != nil:
			log.Error("cleanup expired", "err", err,
				"deleted_sessions", st.Sessions, "deleted_audit", st.LoginAudit)
		case st.Sessions+st.LoginAudit > 0:
			log.Info("cleanup expired",
				"deleted_sessions", st.Sessions, "deleted_audit", st.LoginAudit)
		}
	}

	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(rand.Int64N(int64(cleanupJitter)))):
		}
		run()
		t := time.NewTicker(cleanupInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				run()
			}
		}
	}()
}

// firstNonEmptyStr 返回第一个非空字符串（配置兜底链）。
func firstNonEmptyStr(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// requestTimeout 请求总预算：配置优先，缺省取兜底上界。
// 各路由必须在此值之内自行收窄（见 login 的 budgetLocal / budgetExternal）。
func requestTimeout(cfg *config.Config) time.Duration {
	if s := cfg.Server.RequestTimeoutSeconds; s > 0 {
		return time.Duration(s) * time.Second
	}
	return defaultRequestTimeout
}
