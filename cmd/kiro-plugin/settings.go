package main

import (
	"net/url"
	"strings"
	"time"

	kiroauth "github.com/nguyenha935/kiro-cpa-plugin/internal/auth/kiro"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/pluginapi"
)

type pluginSettingsData struct {
	MinTokenInterval      string `yaml:"min_token_interval"`
	MaxTokenInterval      string `yaml:"max_token_interval"`
	SuspendCooldown       string `yaml:"suspend_cooldown"`
	MaxConcurrentRequests int    `yaml:"max_concurrent_requests"`
	LoginBaseURL          string `yaml:"login_base_url"`
}

func (s pluginSettingsData) isZero() bool {
	return s.MinTokenInterval == "" && s.MaxTokenInterval == "" && s.SuspendCooldown == "" && s.MaxConcurrentRequests == 0 && s.LoginBaseURL == ""
}

func defaultPluginSettings() pluginSettingsData {
	return pluginSettingsData{
		MinTokenInterval:      kiroauth.DefaultMinTokenInterval.String(),
		MaxTokenInterval:      kiroauth.DefaultMaxTokenInterval.String(),
		SuspendCooldown:       kiroauth.DefaultSuspendCooldown.String(),
		MaxConcurrentRequests: kiroauth.DefaultMaxConcurrent,
	}
}

func (s pluginSettingsData) normalized() pluginSettingsData {
	defaults := defaultPluginSettings()
	minInterval, minErr := time.ParseDuration(s.MinTokenInterval)
	if minErr != nil || minInterval <= 0 {
		s.MinTokenInterval = defaults.MinTokenInterval
		minInterval = kiroauth.DefaultMinTokenInterval
	}
	maxInterval, maxErr := time.ParseDuration(s.MaxTokenInterval)
	if maxErr != nil || maxInterval < minInterval {
		s.MaxTokenInterval = s.MinTokenInterval
	}
	suspend, suspendErr := time.ParseDuration(s.SuspendCooldown)
	if suspendErr != nil || suspend <= 0 {
		s.SuspendCooldown = defaults.SuspendCooldown
	}
	if s.MaxConcurrentRequests == 0 {
		s.MaxConcurrentRequests = defaults.MaxConcurrentRequests
	}
	s.LoginBaseURL, _ = normalizeLoginBaseURL(s.LoginBaseURL)
	return s
}

// normalizeLoginBaseURL reduces a configured sign-in base to scheme and host,
// or "relative" when the operator explicitly opts into a relative sign-in link.
// It reports false for a value it had to drop: anything else, because a path,
// query, fragment or credentials would end up in front of the page path or in a
// link the user copies around.
func normalizeLoginBaseURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	if strings.EqualFold(raw, "relative") {
		return "relative", true
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.HasSuffix(raw, "#") {
		return "", false
	}
	return u.Scheme + "://" + u.Host, true
}

func (s pluginSettingsData) rateLimiterConfig() kiroauth.RateLimiterConfig {
	s = s.normalized()
	minInterval, _ := time.ParseDuration(s.MinTokenInterval)
	maxInterval, _ := time.ParseDuration(s.MaxTokenInterval)
	suspendCooldown, _ := time.ParseDuration(s.SuspendCooldown)
	return kiroauth.RateLimiterConfig{
		MinTokenInterval: minInterval,
		MaxTokenInterval: maxInterval,
		SuspendCooldown:  suspendCooldown,
		MaxConcurrent:    s.MaxConcurrentRequests,
	}
}

func pluginConfigFields() []pluginapi.ConfigField {
	return []pluginapi.ConfigField{
		{Name: "min_token_interval", Type: pluginapi.ConfigFieldTypeString, Description: "Minimum delay between requests for one credential. Default: 1s."},
		{Name: "max_token_interval", Type: pluginapi.ConfigFieldTypeString, Description: "Maximum jittered delay between requests for one credential. Default: 2s."},
		{Name: "suspend_cooldown", Type: pluginapi.ConfigFieldTypeString, Description: "How long a credential stays out of rotation after Kiro reports it suspended. Default: 1h."},
		{Name: "max_concurrent_requests", Type: pluginapi.ConfigFieldTypeString, Description: "Maximum concurrent in-flight requests per credential (negative disables the cap). Default: 3."},
		{Name: "login_base_url", Type: pluginapi.ConfigFieldTypeString, Description: "Scheme and host the sign-in link starts with (for example https://cpa.example.com), or 'relative' to emit a path relative to the Management Center. Default: empty, uses the origin of the host callback URL."},
	}
}
