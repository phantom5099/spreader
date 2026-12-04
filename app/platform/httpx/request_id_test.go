package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestIDMiddlewareSetsHeaderAndContext(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestID(r.Context()) == "" {
			t.Fatal("request id missing from context")
		}
	})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	res := httptest.NewRecorder()
	RequestIDMiddleware(next).ServeHTTP(res, req)
	if res.Header().Get(requestIDHeader) == "" {
		t.Fatal("request id missing from response header")
	}
}
