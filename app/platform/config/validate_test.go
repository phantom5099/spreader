package config

import "testing"

func validConfig() *Config {
	c := &Config{}
	c.Redis.Mode = "standalone"
	c.Redis.Addrs = []string{"127.0.0.1:6379"}
	c.JWT.ATTTLSec = 900
	c.JWT.RTTTLSec = 86400
	c.Login.StateTTLSeconds = 600
	c.Login.CodeTTLSeconds = 120
	c.OTP.TTLSeconds = 300
	c.OTP.CooldownSeconds = 60
	c.OTP.CodeLength = 6
	c.Captcha.ChallengeTTLSec = 300
	return c
}

func TestConfigValidate(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Config)
	}{
		{name: "refresh ttl", edit: func(c *Config) { c.JWT.RTTTLSec = c.JWT.ATTTLSec }},
		{name: "redis mode", edit: func(c *Config) { c.Redis.Mode = "unknown" }},
		{name: "otp code length", edit: func(c *Config) { c.OTP.CodeLength = 3 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := validConfig()
			tc.edit(c)
			if err := c.Validate(); err == nil {
				t.Fatal("Validate returned nil")
			}
		})
	}
}
