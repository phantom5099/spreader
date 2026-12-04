package http

import (
	"context"
	"io"
	"log/slog"

	"github.com/phantom5099/spreader/app/identity/internal/login"
)

type fakeStrategy struct {
	user  *login.User
	isNew bool
}

func (f *fakeStrategy) Type() string { return "phone_otp" }
func (f *fakeStrategy) VerifyCredential(context.Context, *login.LoginInput) (*login.User, bool, error) {
	return f.user, f.isNew, nil
}

type fakePolicy struct{}

func (fakePolicy) Evaluate(context.Context, login.SceneContext) (bool, error) { return false, nil }

type fakeSessions struct{ issued int }

func (f *fakeSessions) Issue(context.Context, string, int64, string, string) (string, string, int64, error) {
	f.issued++
	return "access", "refresh", 900, nil
}
func (f *fakeSessions) Refresh(context.Context, string, string) (string, string, int64, string, error) {
	return "", "", 0, "", nil
}
func (f *fakeSessions) Revoke(context.Context, login.AuthInfo) error { return nil }
func (f *fakeSessions) Authenticate(context.Context, string) (*login.AuthInfo, error) {
	return nil, nil
}

type fakeEvents struct{}

func (fakeEvents) UserCreated(context.Context, string)                            {}
func (fakeEvents) LoginSucceeded(context.Context, *login.LoginEvent)              {}
func (fakeEvents) LoginFailed(context.Context, *login.LoginEvent)                 {}
func (fakeEvents) SessionRevoked(context.Context, string, string, string, string) {}

type loginHarness struct {
	svc      *login.Service
	strategy *fakeStrategy
	sessions *fakeSessions
}

func newLoginHarness() *loginHarness {
	strategy := &fakeStrategy{user: &login.User{ID: "u-1", Status: login.UserStatusActive}}
	sessions := &fakeSessions{}
	return &loginHarness{
		svc: login.NewService(login.Deps{
			Strategies: map[string]login.LoginStrategy{"phone_otp": strategy},
			Sessions:   sessions,
			Events:     fakeEvents{},
			Policy:     fakePolicy{},
			Log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		}),
		strategy: strategy,
		sessions: sessions,
	}
}
