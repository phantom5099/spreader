package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

// 超时的 problem 形状：非业务错误，但必须让客户端区分「可重试」与「真失败」。
const (
	StatusTimeout  = http.StatusGatewayTimeout
	ReasonTimeout  = "IAM_TIMEOUT"
	ReasonInternal = "INTERNAL"
	internalDetail = "internal server error"
	timeoutDetail  = "请求处理超时，请重试"
)

// ProblemEncoder 按 RFC 9457 输出 application/problem+json：
// 业务码放扩展成员 code，retryable / challenge 一并作为扩展成员。
func ProblemEncoder() khttp.EncodeErrorFunc {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		if requestID := RequestID(r.Context()); requestID != "" {
			w.Header().Set(requestIDHeader, requestID)
		}
		// 超时（含被 %w 包装过的）必须单独映射。走 kerrors.FromError 只会得到 500 + 空 code：
		// 客户端无法判断是否该重试，而且 se.Message 会把 "context deadline exceeded" 原样回给前端。
		if errors.Is(err, context.DeadlineExceeded) {
			meta := map[string]any{"retryable": true}
			if requestID := RequestID(r.Context()); requestID != "" {
				meta["request_id"] = requestID
			}
			encodeProblem(w, StatusTimeout, ReasonTimeout, timeoutDetail, meta)
			return
		}
		se := kerrors.FromError(err)
		if se.Code >= http.StatusInternalServerError && se.Reason == "" {
			// Unknown causes remain attached for internal logging while the wire contract stays stable.
			se = kerrors.New(http.StatusInternalServerError, ReasonInternal, internalDetail).WithCause(err)
		}
		meta := make(map[string]any, len(se.Metadata))
		for key, value := range se.Metadata {
			switch key {
			case "retryable":
				meta[key] = value == "true"
			case "challenge":
				meta[key] = json.RawMessage(value)
			default:
				meta[key] = value
			}
		}
		if requestID := RequestID(r.Context()); requestID != "" {
			meta["request_id"] = requestID
		}
		encodeProblem(w, int(se.Code), se.Reason, se.Message, meta)
	}
}

// encodeProblem 写 problem+json 响应体；challenge 原样嵌入，其余元数据平铺为扩展成员。
func encodeProblem(w http.ResponseWriter, status int, code, detail string, meta map[string]any) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	body := map[string]any{
		"type":   "about:blank",
		"title":  http.StatusText(status),
		"status": status,
		"code":   code,
		"detail": detail,
	}
	for k, v := range meta {
		if k == "challenge" {
			body[k] = v // 挑战对象原样嵌入
			continue
		}
		body[k] = v
	}
	_ = json.NewEncoder(w).Encode(body)
}
