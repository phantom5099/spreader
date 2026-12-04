package config

import "fmt"

// Validate checks cross-field runtime constraints that cannot be expressed by YAML types.
func (c *Config) Validate() error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	if c.Server.RequestTimeoutSeconds < 0 {
		return fmt.Errorf("server.request_timeout_seconds must be non-negative")
	}
	if c.JWT.ATTTLSec <= 0 || c.JWT.RTTTLSec <= 0 {
		return fmt.Errorf("jwt token TTLs must be positive")
	}
	if c.JWT.RTTTLSec <= c.JWT.ATTTLSec {
		return fmt.Errorf("jwt.rt_ttl_seconds must exceed jwt.at_ttl_seconds")
	}
	if c.Login.StateTTLSeconds <= 0 || c.Login.CodeTTLSeconds <= 0 {
		return fmt.Errorf("login state and code TTL must be positive")
	}
	if c.OTP.TTLSeconds <= 0 || c.OTP.CooldownSeconds <= 0 {
		return fmt.Errorf("otp TTL and cooldown must be positive")
	}
	if c.OTP.CodeLength < 4 || c.OTP.CodeLength > 10 {
		return fmt.Errorf("otp.code_length must be between 4 and 10")
	}
	if c.Password.MaxFails < 0 || c.Password.FailWindowSec < 0 || c.Password.LockSec < 0 {
		return fmt.Errorf("password limits must be non-negative")
	}
	if c.Captcha.ChallengeTTLSec <= 0 {
		return fmt.Errorf("captcha.challenge_ttl_seconds must be positive")
	}
	if c.Redis.Mode != "standalone" && c.Redis.Mode != "cluster" && c.Redis.Mode != "sentinel" {
		return fmt.Errorf("redis.mode must be standalone, cluster, or sentinel")
	}
	if len(c.Redis.Addrs) == 0 {
		return fmt.Errorf("redis.addrs must not be empty")
	}
	if c.Redis.Mode == "sentinel" && c.Redis.MasterName == "" {
		return fmt.Errorf("redis.master_name is required in sentinel mode")
	}
	if c.Redis.Mode == "cluster" && c.Redis.DB != 0 {
		return fmt.Errorf("redis.db must be zero in cluster mode")
	}
	return nil
}
