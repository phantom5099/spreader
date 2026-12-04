package login

// ErrorReason is the stable public business error code type.
type ErrorReason string

const (
	ReasonUnsupportedLoginType  ErrorReason = "IAM_UNSUPPORTED_LOGIN_TYPE"
	ReasonOtpSendTooFrequent    ErrorReason = "IAM_OTP_SEND_TOO_FREQUENT"
	ReasonOtpDailyLimitExceeded ErrorReason = "IAM_OTP_DAILY_LIMIT_EXCEEDED"
	ReasonOtpInvalid            ErrorReason = "IAM_OTP_INVALID"
	ReasonInvalidCredentials    ErrorReason = "IAM_INVALID_CREDENTIALS"
	ReasonAccountLocked         ErrorReason = "IAM_ACCOUNT_LOCKED"
	ReasonAccountBanned         ErrorReason = "IAM_ACCOUNT_BANNED"
	ReasonOauthStateInvalid     ErrorReason = "IAM_OAUTH_STATE_INVALID"
	ReasonRefreshTokenReused    ErrorReason = "IAM_REFRESH_TOKEN_REUSED"
	ReasonTokenExpired          ErrorReason = "IAM_TOKEN_EXPIRED"
	ReasonCaptchaRequired       ErrorReason = "IAM_CAPTCHA_REQUIRED"
	ReasonCaptchaFailed         ErrorReason = "IAM_CAPTCHA_FAILED"
	ReasonCaptchaLocked         ErrorReason = "IAM_CAPTCHA_LOCKED"
	ReasonRequestBodyTooLarge   ErrorReason = "IAM_REQUEST_BODY_TOO_LARGE"
	ReasonChannelUnavailable    ErrorReason = "IAM_CHANNEL_UNAVAILABLE"
	ReasonThirdPartyAuthFailed  ErrorReason = "IAM_THIRDPARTY_AUTH_FAILED"
	ReasonBadRequest            ErrorReason = "IAM_BAD_REQUEST"
	ReasonTooManyAttempts       ErrorReason = "IAM_TOO_MANY_ATTEMPTS"
)
