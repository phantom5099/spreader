// Package session 会话域：AT(JWT) 签发与鉴权、RT 族轮换、重放检测与撤销。
package session

import (
	"errors"
	"fmt"
)

// DependencyError classifies storage and cache failures without exposing driver types.
type DependencyError struct {
	Operation string
	Cause     error
}

func (e *DependencyError) Error() string {
	return fmt.Sprintf("%s: dependency unavailable", e.Operation)
}
func (e *DependencyError) Unwrap() error { return e.Cause }

// WrapDependency converts storage and cache failures into a domain-facing DependencyError.
func WrapDependency(operation string, err error) error {
	if err == nil {
		return nil
	}
	return &DependencyError{Operation: operation, Cause: err}
}

// ErrNotFound 会话不存在（非当前令牌）。
var ErrNotFound = notFoundError{}

type notFoundError struct{}

func (notFoundError) Error() string { return "not found" }

// ErrNotFound 判断。
func IsNotFound(err error) bool { return errors.Is(err, ErrNotFound) }

// ETokenInvalidMsg AT 无效/过期（HTTP 401，retryable）。
func ETokenInvalidMsg(msg string) error { return tokenError{msg} }

type tokenError struct{ msg string }

func (e tokenError) Error() string { return e.msg }
