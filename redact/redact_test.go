package redact

import "testing"

func TestEnv(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
		want  string
	}{
		{"password key", "POSTGRES_PASSWORD", "hunter2", Redacted},
		{"token key", "GITHUB_TOKEN", "ghp_abc123", Redacted},
		{"api key with underscore", "MY_API_KEY", "abc", Redacted},
		{"auth key", "BASIC_AUTH", "user:pass", Redacted},
		{"jwt key", "JWT_SIGNING", "xyz", Redacted},
		{"connection string value", "DATABASE_URL", "postgres://user:pass@db:5432/app", Redacted},
		{"plain url without credentials", "ENDPOINT", "https://example.com/path", "https://example.com/path"},
		{"short pass suffix", "DB_PASS", "hunter2", Redacted},
		{"passphrase", "GPG_PASSPHRASE", "hunter2", Redacted},
		{"pwd suffix", "MYSQL_PWD", "hunter2", Redacted},
		{"generic key suffix", "ENCRYPTION_KEY", "abc", Redacted},
		{"numbered key", "SIGNING_KEY_2", "abc", Redacted},
		{"salt", "NONCE_SALT", "abc", Redacted},
		{"webhook", "SLACK_WEBHOOK_URL", "https://hooks.example.com/T0/B0/x", Redacted},
		{"url with password only", "REDIS_URL", "redis://:hunter2@cache:6379/0", Redacted},
		{"url with token only", "GIT_REMOTE", "https://abc123@git/r.git", Redacted},
		{"url with slash in password", "BROKER", "amqp://u:p/w@mq/vhost", Redacted},
		{"semicolon connection string", "ConnectionStrings__Default", "Server=db;User Id=sa;Password=hunter2;", Redacted},
		{"spaced connection string", "DB_CONN", "host = db; pwd = hunter2", Redacted},
		{"secret in option string", "JAVA_OPTS", "-Xmx1g -Dapp.password=hunter2", Redacted},
		{"working directory", "PWD", "/app", "/app"},
		{"previous working directory", "OLDPWD", "/", "/"},
		{"key as part of a word", "KEYBOARD_LAYOUT", "de", "de"},
		{"at sign outside userinfo", "DOCS", "https://example.com/@team/page", "https://example.com/@team/page"},
		{"mail address", "ADMIN_MAIL", "admin@example.com", "admin@example.com"},
		{"harmless var", "PATH", "/usr/local/bin:/usr/bin", "/usr/local/bin:/usr/bin"},
		{"harmless term", "TERM", "xterm-256color", "xterm-256color"},
		{"empty value stays empty", "SECRET_KEY", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Env(tt.key, tt.value); got != tt.want {
				t.Errorf("Env(%q, %q) = %q, want %q", tt.key, tt.value, got, tt.want)
			}
		})
	}
}

func TestEnvList(t *testing.T) {
	tests := []struct {
		name string
		envs []string
		want string
	}{
		{"no variables", nil, ""},
		{
			"masks only secrets",
			[]string{"PATH=/usr/bin", "POSTGRES_PASSWORD=hunter2", "DATABASE_URL=postgres://u:p@db/app", "LANG=C.UTF-8", "NOEQUALS"},
			"PATH=/usr/bin;POSTGRES_PASSWORD=" + Redacted + ";DATABASE_URL=" + Redacted + ";LANG=C.UTF-8;NOEQUALS",
		},
		{
			"masks a secret containing a semicolon completely",
			[]string{"API_TOKEN=abc;def", "LANG=C.UTF-8"},
			"API_TOKEN=" + Redacted + ";LANG=C.UTF-8",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EnvList(JoinEnv(tt.envs)); got != tt.want {
				t.Errorf("EnvList() = %q, want %q", got, tt.want)
			}
		})
	}
}
