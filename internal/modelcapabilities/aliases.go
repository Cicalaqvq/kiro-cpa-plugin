package modelcapabilities

import (
	"regexp"
	"strings"
)

var (
	dottedClaudeVersionPattern     = regexp.MustCompile(`^claude-([a-z]+)-(\d{1,2})\.(\d{1,2})$`)
	hyphenatedClaudeVersionPattern = regexp.MustCompile(`^claude-([a-z]+)-(\d{1,2})-(\d{1,2})$`)
)

// HyphenatedClaudeAlias converts a dotted Kiro Claude version ID (such as
// "claude-sonnet-5.6" or "claude-opus-4.6") into the hyphenated Anthropic form
// ("claude-sonnet-5-6", "claude-opus-4-6") that clients like Claude Desktop
// and Claude Code recognize natively for effort and thinking controls.
func HyphenatedClaudeAlias(modelID string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(modelID))
	matches := dottedClaudeVersionPattern.FindStringSubmatch(normalized)
	if len(matches) != 4 {
		return "", false
	}
	return "claude-" + matches[1] + "-" + matches[2] + "-" + matches[3], true
}

// CanonicalizeClaudeAlias converts a hyphenated Claude version alias (such as
// "claude-sonnet-5-6" or "claude-opus-5-5") back to Kiro's dotted canonical ID
// ("claude-sonnet-5.6", "claude-opus-5.5"). Dated IDs such as
// "claude-sonnet-4-20250514" do not match because minor versions are at most
// two digits.
func CanonicalizeClaudeAlias(modelID string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(modelID))
	matches := hyphenatedClaudeVersionPattern.FindStringSubmatch(normalized)
	if len(matches) != 4 {
		return "", false
	}
	return "claude-" + matches[1] + "-" + matches[2] + "." + matches[3], true
}
