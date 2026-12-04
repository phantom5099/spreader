package http

import (
	stdhttp "net/http"

	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/phantom5099/spreader/app/platform/metrics"
)

// Register mounts identity transport routes and keeps route-level concerns out of the module assembler.
func Register(hs *khttp.Server, handler *Handler) {
	r := hs.Route("/v1")
	r.Handle(stdhttp.MethodPost, "/auth/otp:send", handler.SendOtp, metrics.Filter("POST /v1/auth/otp:send"))
	r.Handle(stdhttp.MethodPost, "/auth/login", handler.Login, metrics.Filter("POST /v1/auth/login"))
	r.Handle(stdhttp.MethodPost, "/auth/captcha:issue", handler.IssueCaptcha, metrics.Filter("POST /v1/auth/captcha:issue"))
	r.Handle(stdhttp.MethodPost, "/auth/token:refresh", handler.RefreshToken, metrics.Filter("POST /v1/auth/token:refresh"))
	r.Handle(stdhttp.MethodDelete, "/auth/session", handler.Logout, metrics.Filter("DELETE /v1/auth/session"))
	r.Handle(stdhttp.MethodGet, "/me", handler.GetMe, metrics.Filter("GET /v1/me"))
	r.Handle(stdhttp.MethodGet, "/auth/thirdparty/authorize", handler.ThirdPartyAuthorize, metrics.Filter("GET /v1/auth/thirdparty/authorize"))
	r.Handle(stdhttp.MethodGet, "/auth/thirdparty/callback", handler.ThirdPartyCallback, metrics.Filter("GET /v1/auth/thirdparty/callback"))
}
