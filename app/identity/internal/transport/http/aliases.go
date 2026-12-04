// Package http 身份模块的 HTTP 传输适配：路由挂载、DTO 转换与错误映射。
package http

import "github.com/phantom5099/spreader/app/identity/internal/login"

type Service = login.Service
type UserRepository = login.UserRepository
type SessionIssuer = login.SessionIssuer
type HumanVerifier = login.HumanVerifier
type AuthInfo = login.AuthInfo
type ChallengeResponse = login.ChallengeResponse
type ChallengeRequest = login.ChallengeRequest
type Challenge = login.Challenge
type ChallengeScene = login.ChallengeScene
type LoginInput = login.LoginInput
type ThirdPartyCredential = login.ThirdPartyCredential
type User = login.User
type Error = login.Error
type CaptchaKind = login.CaptchaKind
type ChallengeResult = login.ChallengeResult
type ErrorReason = login.ErrorReason

const (
	SceneLogin   = login.SceneLogin
	SceneOTPSend = login.SceneOTPSend

	ReasonUnsupportedLoginType  = login.ReasonUnsupportedLoginType
	ReasonOtpSendTooFrequent    = login.ReasonOtpSendTooFrequent
	ReasonOtpDailyLimitExceeded = login.ReasonOtpDailyLimitExceeded
	ReasonOtpInvalid            = login.ReasonOtpInvalid
	ReasonInvalidCredentials    = login.ReasonInvalidCredentials
	ReasonAccountLocked         = login.ReasonAccountLocked
	ReasonAccountBanned         = login.ReasonAccountBanned
	ReasonOauthStateInvalid     = login.ReasonOauthStateInvalid
	ReasonRefreshTokenReused    = login.ReasonRefreshTokenReused
	ReasonTokenExpired          = login.ReasonTokenExpired
	ReasonCaptchaRequired       = login.ReasonCaptchaRequired
	ReasonCaptchaFailed         = login.ReasonCaptchaFailed
	ReasonCaptchaLocked         = login.ReasonCaptchaLocked
	ReasonRequestBodyTooLarge   = login.ReasonRequestBodyTooLarge
	ReasonChannelUnavailable    = login.ReasonChannelUnavailable
	ReasonThirdPartyAuthFailed  = login.ReasonThirdPartyAuthFailed
	ReasonBadRequest            = login.ReasonBadRequest
	ReasonTooManyAttempts       = login.ReasonTooManyAttempts
	UserStatusActive            = login.UserStatusActive
)

var (
	EBadRequest           = login.EBadRequest
	EUnsupportedLoginType = login.EUnsupportedLoginType
	EOauthStateInvalid    = login.EOauthStateInvalid
	ETokenInvalid         = login.ETokenInvalid
	ERequestBodyTooLarge  = login.ERequestBodyTooLarge
)
