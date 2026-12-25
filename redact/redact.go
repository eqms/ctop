// Package redact masks secret-like values before they are rendered or
// logged. It is shared by the single-view Env widget and the debug
// container dump so both paths apply identical redaction.
package redact

import (
	"regexp"
	"strings"
)

// Redacted is the placeholder shown in place of a secret value.
const Redacted = "[REDACTED]"

// secretKeyPattern matches env var names that commonly hold credentials.
// Short words are only matched as a whole name segment, so that PWD, OLDPWD
// or KEYBOARD_LAYOUT stay readable.
var secretKeyPattern = regexp.MustCompile(`(?i)(secret|passwd|password|passphrase|token|api_?key|access_?key|private_?key|credential|auth|dsn|cert|cookie|jwt|webhook|pass(_|$)|_pwd(_|$)|_key(_|$)|(^|_)salt(_|$))`)

// credentialValuePatterns match values that embed credentials regardless of
// the key name.
var credentialValuePatterns = []*regexp.Regexp{
	// URL userinfo, e.g. postgres://user:pass@host, redis://:pass@host
	// or https://token@host
	regexp.MustCompile(`://([^/?#@\s]*:[^@\s]+|[^/?#@\s]+)@`),
	// key=value settings inside the value, e.g. Server=db;Password=x
	// or -Dapp.password=x
	regexp.MustCompile(`(?i)(password|passwd|passphrase|pwd|secret|token|key)\s*=\s*[^;&\s]`),
}

func hasCredentialValue(value string) bool {
	for _, p := range credentialValuePatterns {
		if p.MatchString(value) {
			return true
		}
	}
	return false
}

// Env returns the value of a single KEY=VALUE pair, masked if the key looks
// secret-like or the value embeds credentials.
func Env(key, value string) string {
	if value == "" {
		return value
	}
	if secretKeyPattern.MatchString(key) || hasCredentialValue(value) {
		return Redacted
	}
	return value
}

// envSeparator cannot occur inside an env var, unlike a semicolon.
const envSeparator = "\x00"

// JoinEnv packs KEY=VALUE pairs into the single string stored in container
// meta under "[ENV-VAR]". Use SplitEnv to get the pairs back.
func JoinEnv(envs []string) string {
	return strings.Join(envs, envSeparator)
}

// SplitEnv returns the KEY=VALUE pairs packed by JoinEnv.
func SplitEnv(joined string) []string {
	if joined == "" {
		return nil
	}
	return strings.Split(joined, envSeparator)
}

// EnvList masks secret-like values in a string packed by JoinEnv and returns
// the pairs semicolon-joined for display.
func EnvList(joined string) string {
	parts := SplitEnv(joined)
	for i, env := range parts {
		key, value, found := strings.Cut(env, "=")
		if !found {
			continue
		}
		parts[i] = key + "=" + Env(key, value)
	}
	return strings.Join(parts, ";")
}
