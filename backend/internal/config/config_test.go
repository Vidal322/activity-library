package config

import (
	"bytes"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// testDSN carries a recognisable password so the redaction tests can assert on
// its absence.
const testDSN = "postgres://user:hunter2@localhost:5432/activity_library?sslmode=disable"

// envKeys lists every variable Load reads, plus the unprefixed DSN that
// it must ignore. setEnv clears all of them so a test never inherits a value
// from the developer's shell or from a sibling test.
var envKeys = []string{
	"ADDR",
	"DB_DSN", "DB_MAX_CONNS", "DB_MIN_CONNS",
	"SESSION_TTL", "SESSION_COOKIE_SECURE",
	"INVITATION_TTL", "APP_BASE_URL", "CORS_ALLOWED_ORIGINS",
	"MAIL_TRANSPORT", "MAIL_HOST", "MAIL_PORT", "MAIL_USERNAME",
	"MAIL_PASSWORD", "MAIL_FROM", "MAIL_TIMEOUT",
	// The unprefixed spellings the prefix tests set. They are listed so that
	// clearing happens for them too: a stray TTL in a developer's shell would
	// otherwise be read straight into SessionConfig if the envPrefix tag were
	// ever dropped, and the test guarding that would pass for the wrong reason.
	"DSN", "TTL", "COOKIE_SECURE",
	"BOOTSTRAP_ADMIN_NAME", "BOOTSTRAP_ADMIN_EMAIL", "BOOTSTRAP_ADMIN_PASSWORD",
	"TRUST_PROXY_HEADERS", "LOGIN_RATE_PER_IP", "LOGIN_RATE_PER_IP_WINDOW",
	"LOGIN_RATE_PER_EMAIL", "LOGIN_RATE_PER_EMAIL_WINDOW",
	"UPLOAD_DIR", "UPLOAD_MAX_BYTES",
}

// setEnv installs exactly the given variables and removes the rest.
//
// t.Setenv records the original value and restores it during cleanup, including
// unsetting variables that were not present to begin with. Calling it before
// os.Unsetenv therefore registers that restore while still letting the test see
// a genuinely absent variable, which is what the required check keys off.
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()

	for _, key := range envKeys {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	for key, value := range vars {
		t.Setenv(key, value)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}

	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q, want %q", cfg.Addr, ":8080")
	}
	if cfg.DB.DSN != testDSN {
		t.Errorf("DB.DSN = %q, want %q", cfg.DB.DSN, testDSN)
	}
	if cfg.DB.MaxConns != 25 {
		t.Errorf("DB.MaxConns = %d, want 25", cfg.DB.MaxConns)
	}
	if cfg.DB.MinConns != 5 {
		t.Errorf("DB.MinConns = %d, want 5", cfg.DB.MinConns)
	}
	if cfg.Session.TTL != 720*time.Hour {
		t.Errorf("Session.TTL = %v, want 720h", cfg.Session.TTL)
	}
	// The direction of this default is the point, not the value. Secure is the
	// one cookie attribute that differs between a laptop and production, and a
	// deployment that forgets the variable has to end up with the cookie
	// restricted to HTTPS rather than sent in cleartext.
	if !cfg.Session.CookieSecure {
		t.Error("Session.CookieSecure = false, want true — the default has to fail closed")
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	setEnv(t, map[string]string{
		"ADDR":                  ":9999",
		"DB_DSN":                testDSN,
		"DB_MAX_CONNS":          "40",
		"SESSION_TTL":           "30m",
		"SESSION_COOKIE_SECURE": "false",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}

	if cfg.Addr != ":9999" {
		t.Errorf("Addr = %q, want %q — the environment must win over envDefault", cfg.Addr, ":9999")
	}
	if cfg.DB.MaxConns != 40 {
		t.Errorf("DB.MaxConns = %d, want 40 — the environment must win over envDefault", cfg.DB.MaxConns)
	}
	if cfg.Session.TTL != 30*time.Minute {
		t.Errorf("Session.TTL = %v, want 30m — the environment must win over envDefault", cfg.Session.TTL)
	}
	if cfg.Session.CookieSecure {
		t.Error("Session.CookieSecure = true, want false — the environment must win over envDefault")
	}
}

// TestLoadConfigRejectsUnitlessTTL pins the duration parse. A bare number is
// read as nanoseconds by time.ParseDuration's callers elsewhere and would be a
// silent near-zero TTL here, so it has to fail at startup instead.
func TestLoadConfigRejectsUnitlessTTL(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN, "SESSION_TTL": "2592000"})

	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted SESSION_TTL without a unit, want an error")
	}
}

// TestLoadConfigRequiresDSN is the test that matters most: a constraint that
// never rejects anything is indistinguishable from no constraint at all.
func TestLoadConfigRequiresDSN(t *testing.T) {
	setEnv(t, nil)

	_, err := Load()
	if err == nil {
		t.Fatal("Load() succeeded with DB_DSN unset, want an error")
	}
	if !strings.Contains(err.Error(), "DB_DSN") {
		t.Errorf("error %q does not name DB_DSN, so it may be reporting a different problem", err)
	}
}

// TestLoadConfigIgnoresUnprefixedDSN guards the envPrefix tag. An earlier
// version of the library ignored both the prefix and the nested struct
// entirely, which left the DSN empty while reporting no error at all.
func TestLoadConfigIgnoresUnprefixedDSN(t *testing.T) {
	setEnv(t, map[string]string{"DSN": testDSN})

	cfg, err := Load()
	if err == nil {
		t.Fatalf("Load() read the DSN from DSN rather than DB_DSN, giving %q", cfg.DB.DSN)
	}
}

// TestLoadConfigIgnoresUnprefixedSessionVars is the SESSION_ counterpart of the
// test above, and guards a mistake that was actually made: the nested struct
// was added without its envPrefix tag, and env/v11 walked into it anyway and
// read the fields under their bare names. Nothing failed — TTL and
// COOKIE_SECURE are ordinary enough words for something else in a shell or a
// container image to own one.
func TestLoadConfigIgnoresUnprefixedSessionVars(t *testing.T) {
	setEnv(t, map[string]string{
		"DB_DSN":        testDSN,
		"TTL":           "1h",
		"COOKIE_SECURE": "false",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}

	if cfg.Session.TTL != 720*time.Hour {
		t.Errorf("Session.TTL = %v, want the 720h default — it was read from TTL rather than SESSION_TTL", cfg.Session.TTL)
	}
	if !cfg.Session.CookieSecure {
		t.Error("Session.CookieSecure = false — it was read from COOKIE_SECURE rather than SESSION_COOKIE_SECURE")
	}
}

func TestDBConfigLogValueDoesNotLeakDSN(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	logger.Info("config loaded", "db", DBConfig{DSN: testDSN})

	output := buf.String()
	if strings.Contains(output, "hunter2") {
		t.Errorf("log output leaked the DSN password: %s", output)
	}
	if strings.Contains(output, "localhost") {
		t.Errorf("log output leaked the DSN host: %s", output)
	}
	if !strings.Contains(output, "[redacted]") {
		t.Errorf("log output = %s, want it to contain [redacted]", output)
	}
}

// TestDBConfigLogValueReportsPoolSizes guards the reason LogValue is a group
// rather than a bare string: redacting the whole struct also hid the pool
// sizes, which are not secret and are what a connection-exhaustion
// investigation starts from.
func TestDBConfigLogValueReportsPoolSizes(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	logger.Info("config loaded", "db", DBConfig{DSN: testDSN, MaxConns: 25, MinConns: 5})

	output := buf.String()
	for _, want := range []string{"db.max_conns=25", "db.min_conns=5"} {
		if !strings.Contains(output, want) {
			t.Errorf("log output = %s, want it to contain %s", output, want)
		}
	}
}

func TestDBConfigLogValueReportsUnset(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	logger.Info("config loaded", "db", DBConfig{})

	if output := buf.String(); !strings.Contains(output, "unset") {
		t.Errorf("log output = %s, want it to contain unset", output)
	}
}

func TestLoadConfigMailDefaults(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}

	if cfg.Mail.Transport != MailTransportLog {
		t.Errorf("Mail.Transport = %q, want %q", cfg.Mail.Transport, MailTransportLog)
	}
	if cfg.Mail.Port != 587 {
		t.Errorf("Mail.Port = %d, want 587", cfg.Mail.Port)
	}
	if cfg.Mail.Timeout != 10*time.Second {
		t.Errorf("Mail.Timeout = %v, want 10s", cfg.Mail.Timeout)
	}
	if cfg.AppBaseURL != "http://localhost:5173" {
		t.Errorf("AppBaseURL = %q, want http://localhost:5173", cfg.AppBaseURL)
	}
}

func TestLoadConfigSMTP(t *testing.T) {
	setEnv(t, map[string]string{
		"DB_DSN":         testDSN,
		"MAIL_TRANSPORT": "smtp",
		"MAIL_HOST":      "smtp.example.com",
		"MAIL_PORT":      "465",
		"MAIL_USERNAME":  "sender@example.com",
		"MAIL_PASSWORD":  "app-password",
		"MAIL_FROM":      "sender@example.com",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}

	if cfg.Mail.Host != "smtp.example.com" || cfg.Mail.Port != 465 || cfg.Mail.Password != "app-password" {
		t.Errorf("Mail = %+v, want the values from the environment", cfg.Mail)
	}
}

func TestLoadConfigSMTPRequiresCredentials(t *testing.T) {
	setEnv(t, map[string]string{
		"DB_DSN":         testDSN,
		"MAIL_TRANSPORT": "smtp",
		"MAIL_HOST":      "smtp.example.com",
	})

	_, err := Load()
	if err == nil {
		t.Fatal("Load() accepted MAIL_TRANSPORT=smtp without credentials, want an error")
	}
	for _, name := range []string{"MAIL_USERNAME", "MAIL_PASSWORD", "MAIL_FROM"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}
	if strings.Contains(err.Error(), "MAIL_HOST") {
		t.Errorf("error %q names MAIL_HOST, which was set", err)
	}
}

func TestLoadConfigRejectsUnknownMailTransport(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN, "MAIL_TRANSPORT": "sendgrid"})

	_, err := Load()
	if err == nil {
		t.Fatal("Load() accepted an unknown MAIL_TRANSPORT, want an error")
	}
	if !strings.Contains(err.Error(), "MAIL_TRANSPORT") {
		t.Errorf("error %q does not name MAIL_TRANSPORT", err)
	}
}

func TestMailConfigLogValueDoesNotLeakPassword(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	logger.Info("config loaded", "mail", MailConfig{
		Transport: MailTransportSMTP,
		Host:      "smtp.example.com",
		Password:  "hunter2",
	})

	output := buf.String()
	if strings.Contains(output, "hunter2") {
		t.Errorf("log output leaked the mail password: %s", output)
	}
	for _, want := range []string{"mail.password=[redacted]", "mail.host=smtp.example.com"} {
		if !strings.Contains(output, want) {
			t.Errorf("log output = %s, want it to contain %s", output, want)
		}
	}
}

func TestLoadConfigCORSDefaultsToViteDevServer(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !slices.Equal(cfg.CORS.AllowedOrigins, []string{"http://localhost:5173"}) {
		t.Errorf("AllowedOrigins = %v", cfg.CORS.AllowedOrigins)
	}
}

func TestLoadConfigCORSReadsCommaSeparatedOrigins(t *testing.T) {
	setEnv(t, map[string]string{
		"DB_DSN":               testDSN,
		"CORS_ALLOWED_ORIGINS": "http://localhost:5173,https://app.example.com",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []string{"http://localhost:5173", "https://app.example.com"}
	if !slices.Equal(cfg.CORS.AllowedOrigins, want) {
		t.Errorf("AllowedOrigins = %v, want %v", cfg.CORS.AllowedOrigins, want)
	}
}

func TestLoadConfigCORSRejectsWildcard(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN, "CORS_ALLOWED_ORIGINS": "*"})

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
		t.Fatalf("Load() error = %v, want one naming CORS_ALLOWED_ORIGINS", err)
	}
}

func TestLoadConfigCORSRejectsMalformedOrigins(t *testing.T) {
	for _, value := range []string{
		"http://localhost:5173/",
		"localhost:5173",
		"ftp://localhost:5173",
		"https://app.example.com/path",
		"http://localhost:5173, https://app.example.com",
	} {
		t.Run(value, func(t *testing.T) {
			setEnv(t, map[string]string{"DB_DSN": testDSN, "CORS_ALLOWED_ORIGINS": value})

			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
				t.Fatalf("Load() error = %v, want one naming CORS_ALLOWED_ORIGINS", err)
			}
		})
	}
}

var bootstrapVars = map[string]string{
	"BOOTSTRAP_ADMIN_NAME":     "Ana Marques",
	"BOOTSTRAP_ADMIN_EMAIL":    "ana@example.test",
	"BOOTSTRAP_ADMIN_PASSWORD": "correct horse battery",
}

func TestLoadBootstrapAdminReadsTheVariables(t *testing.T) {
	setEnv(t, bootstrapVars)

	a, err := LoadBootstrapAdmin()
	if err != nil {
		t.Fatalf("LoadBootstrapAdmin() returned an unexpected error: %v", err)
	}
	if a.Name != "Ana Marques" || a.Email != "ana@example.test" || a.Password != "correct horse battery" {
		t.Errorf("LoadBootstrapAdmin() = %+v", a)
	}
}

func TestLoadBootstrapAdminRequiresEveryVariable(t *testing.T) {
	for missing := range bootstrapVars {
		t.Run(missing, func(t *testing.T) {
			vars := map[string]string{}
			for k, v := range bootstrapVars {
				if k != missing {
					vars[k] = v
				}
			}
			setEnv(t, vars)

			_, err := LoadBootstrapAdmin()
			if err == nil {
				t.Fatal("LoadBootstrapAdmin() returned no error")
			}
			if !strings.Contains(err.Error(), missing) {
				t.Errorf("error %q does not name %s", err, missing)
			}
		})
	}
}

func TestLoadBootstrapAdminRejectsAnEmptyValue(t *testing.T) {
	vars := map[string]string{}
	for k, v := range bootstrapVars {
		vars[k] = v
	}
	vars["BOOTSTRAP_ADMIN_NAME"] = ""
	setEnv(t, vars)

	if _, err := LoadBootstrapAdmin(); err == nil {
		t.Fatal("LoadBootstrapAdmin() accepted an empty name")
	}
}

func TestLoadIgnoresTheBootstrapVariables(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN})

	if _, err := Load(); err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}
}

func TestBootstrapAdminLogValueRedactsThePassword(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	logger.Info("bootstrap", "admin", BootstrapAdmin{Name: "Ana", Email: "ana@example.test", Password: "hunter2"})

	out := buf.String()
	if !strings.Contains(out, "[redacted]") || strings.Contains(out, "hunter2") {
		t.Errorf("log output %q leaks or omits the redaction", out)
	}
}

func TestLoadConfigLoginRateDefaults(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}

	if cfg.LoginRate.PerIP != 10 {
		t.Errorf("LoginRate.PerIP = %d, want 10", cfg.LoginRate.PerIP)
	}
	if cfg.LoginRate.PerIPWindow != time.Minute {
		t.Errorf("LoginRate.PerIPWindow = %v, want 1m", cfg.LoginRate.PerIPWindow)
	}
	if cfg.LoginRate.PerEmail != 5 {
		t.Errorf("LoginRate.PerEmail = %d, want 5", cfg.LoginRate.PerEmail)
	}
	if cfg.LoginRate.PerEmailWindow != 15*time.Minute {
		t.Errorf("LoginRate.PerEmailWindow = %v, want 15m", cfg.LoginRate.PerEmailWindow)
	}
	if cfg.TrustProxyHeaders {
		t.Error("TrustProxyHeaders = true, want false")
	}
}

func TestLoadConfigLoginRateOverrides(t *testing.T) {
	setEnv(t, map[string]string{
		"DB_DSN":                      testDSN,
		"LOGIN_RATE_PER_IP":           "20",
		"LOGIN_RATE_PER_IP_WINDOW":    "30s",
		"LOGIN_RATE_PER_EMAIL":        "7",
		"LOGIN_RATE_PER_EMAIL_WINDOW": "1h",
		"TRUST_PROXY_HEADERS":         "true",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}

	if cfg.LoginRate.PerIP != 20 {
		t.Errorf("LoginRate.PerIP = %d, want 20", cfg.LoginRate.PerIP)
	}
	if cfg.LoginRate.PerIPWindow != 30*time.Second {
		t.Errorf("LoginRate.PerIPWindow = %v, want 30s", cfg.LoginRate.PerIPWindow)
	}
	if cfg.LoginRate.PerEmail != 7 {
		t.Errorf("LoginRate.PerEmail = %d, want 7", cfg.LoginRate.PerEmail)
	}
	if cfg.LoginRate.PerEmailWindow != time.Hour {
		t.Errorf("LoginRate.PerEmailWindow = %v, want 1h", cfg.LoginRate.PerEmailWindow)
	}
	if !cfg.TrustProxyHeaders {
		t.Error("TrustProxyHeaders = false, want true")
	}
}

func TestLoadConfigRejectsNonPositiveLoginRates(t *testing.T) {
	cases := []map[string]string{
		{"LOGIN_RATE_PER_IP": "0"},
		{"LOGIN_RATE_PER_IP": "-1"},
		{"LOGIN_RATE_PER_EMAIL": "0"},
		{"LOGIN_RATE_PER_IP_WINDOW": "0s"},
		{"LOGIN_RATE_PER_EMAIL_WINDOW": "-1m"},
	}

	for _, c := range cases {
		var name string
		vars := map[string]string{"DB_DSN": testDSN}
		for k, v := range c {
			name = k
			vars[k] = v
		}

		t.Run(name+"="+vars[name], func(t *testing.T) {
			setEnv(t, vars)

			_, err := Load()
			if err == nil {
				t.Fatal("Load() succeeded, want an error")
			}
			if !strings.Contains(err.Error(), name) {
				t.Errorf("error %q does not name %s", err, name)
			}
		})
	}
}

func TestLoadConfigUploadDefaults(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}
	if cfg.Upload.Dir != "./uploads" {
		t.Errorf("Upload.Dir = %q, want ./uploads", cfg.Upload.Dir)
	}
	if cfg.Upload.MaxBytes != 8<<20 {
		t.Errorf("Upload.MaxBytes = %d, want %d", cfg.Upload.MaxBytes, 8<<20)
	}
}

func TestLoadConfigUploadOverrides(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN, "UPLOAD_DIR": "/data/up", "UPLOAD_MAX_BYTES": "1024"})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned an unexpected error: %v", err)
	}
	if cfg.Upload.Dir != "/data/up" || cfg.Upload.MaxBytes != 1024 {
		t.Errorf("Upload = %+v, want /data/up and 1024", cfg.Upload)
	}
}

func TestLoadConfigRejectsBadUploadSize(t *testing.T) {
	setEnv(t, map[string]string{"DB_DSN": testDSN, "UPLOAD_MAX_BYTES": "0"})

	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted UPLOAD_MAX_BYTES=0")
	}
}
