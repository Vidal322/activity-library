package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	Addr       string           `env:"ADDR"         envDefault:":8080"`
	AppBaseURL string           `env:"APP_BASE_URL" envDefault:"http://localhost:5173"`
	DB         DBConfig         `                                                      envPrefix:"DB_"`
	Session    SessionConfig    `                                                      envPrefix:"SESSION_"`
	Invitation InvitationConfig `                                                      envPrefix:"INVITATION_"`
	Mail       MailConfig       `                                                      envPrefix:"MAIL_"`
	CORS       CORSConfig       `                                                      envPrefix:"CORS_"`
	Upload     UploadConfig     `                                                      envPrefix:"UPLOAD_"`

	TrustProxyHeaders bool            `env:"TRUST_PROXY_HEADERS" envDefault:"false"`
	LoginRate         LoginRateConfig `                                                      envPrefix:"LOGIN_RATE_"`
}

type LoginRateConfig struct {
	PerIP          int           `env:"PER_IP"           envDefault:"10"`
	PerIPWindow    time.Duration `env:"PER_IP_WINDOW"    envDefault:"1m"`
	PerEmail       int           `env:"PER_EMAIL"        envDefault:"5"`
	PerEmailWindow time.Duration `env:"PER_EMAIL_WINDOW" envDefault:"15m"`
}

func (c LoginRateConfig) validate() error {
	var invalid []error
	if c.PerIP < 1 {
		invalid = append(invalid, fmt.Errorf("LOGIN_RATE_PER_IP must be at least 1, got %d", c.PerIP))
	}
	if c.PerEmail < 1 {
		invalid = append(invalid, fmt.Errorf("LOGIN_RATE_PER_EMAIL must be at least 1, got %d", c.PerEmail))
	}
	if c.PerIPWindow <= 0 {
		invalid = append(invalid, fmt.Errorf("LOGIN_RATE_PER_IP_WINDOW must be positive, got %s", c.PerIPWindow))
	}
	if c.PerEmailWindow <= 0 {
		invalid = append(invalid, fmt.Errorf("LOGIN_RATE_PER_EMAIL_WINDOW must be positive, got %s", c.PerEmailWindow))
	}
	return errors.Join(invalid...)
}

type UploadConfig struct {
	Dir      string `env:"DIR"       envDefault:"./uploads"`
	MaxBytes int64  `env:"MAX_BYTES" envDefault:"8388608"`
}

func (c UploadConfig) validate() error {
	var invalid []error
	if c.Dir == "" {
		invalid = append(invalid, errors.New("UPLOAD_DIR must not be empty"))
	}
	if c.MaxBytes < 1 {
		invalid = append(invalid, fmt.Errorf("UPLOAD_MAX_BYTES must be at least 1, got %d", c.MaxBytes))
	}
	return errors.Join(invalid...)
}

type CORSConfig struct {
	AllowedOrigins []string `env:"ALLOWED_ORIGINS" envDefault:"http://localhost:5173"`
}

func (c CORSConfig) validate() error {
	var invalid []error
	for _, origin := range c.AllowedOrigins {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Scheme+"://"+u.Host != origin {
			invalid = append(invalid, fmt.Errorf("CORS_ALLOWED_ORIGINS entry %q must be a scheme and host such as http://localhost:5173", origin))
		}
	}
	return errors.Join(invalid...)
}

type DBConfig struct {
	DSN      string `env:"DSN,required"`
	MaxConns int32  `env:"MAX_CONNS"    envDefault:"25"`
	MinConns int32  `env:"MIN_CONNS"    envDefault:"5"`
}

type SessionConfig struct {
	TTL          time.Duration `env:"TTL"           envDefault:"720h"`
	CookieSecure bool          `env:"COOKIE_SECURE" envDefault:"true"`
}

type InvitationConfig struct {
	TTL time.Duration `env:"TTL" envDefault:"168h"`
}

const (
	MailTransportLog  = "log"
	MailTransportSMTP = "smtp"
)

type MailConfig struct {
	Transport string        `env:"TRANSPORT" envDefault:"log"`
	Host      string        `env:"HOST"`
	Port      int           `env:"PORT"      envDefault:"587"`
	Username  string        `env:"USERNAME"`
	Password  string        `env:"PASSWORD"`
	From      string        `env:"FROM"`
	Timeout   time.Duration `env:"TIMEOUT"   envDefault:"10s"`
}

func (c MailConfig) validate() error {
	switch c.Transport {
	case MailTransportLog:
		return nil

	case MailTransportSMTP:
		var missing []error
		for _, field := range []struct{ name, value string }{
			{"MAIL_HOST", c.Host},
			{"MAIL_USERNAME", c.Username},
			{"MAIL_PASSWORD", c.Password},
			{"MAIL_FROM", c.From},
		} {
			if field.value == "" {
				missing = append(missing, fmt.Errorf("%s is required when MAIL_TRANSPORT=smtp", field.name))
			}
		}
		return errors.Join(missing...)

	default:
		return fmt.Errorf("MAIL_TRANSPORT must be %q or %q, got %q", MailTransportLog, MailTransportSMTP, c.Transport)
	}
}

func (c MailConfig) LogValue() slog.Value {
	password := "[redacted]"
	if c.Password == "" {
		password = "unset"
	}

	return slog.GroupValue(
		slog.String("transport", c.Transport),
		slog.String("host", c.Host),
		slog.Int("port", c.Port),
		slog.String("username", c.Username),
		slog.String("password", password),
		slog.String("from", c.From),
		slog.Duration("timeout", c.Timeout),
	)
}

// Load reads the process environment only. Populating that environment from a
// .env file is a development concern handled once, at startup, in main.
func Load() (Config, error) {
	var cfg Config
	err := env.Parse(&cfg)
	if err != nil {
		return cfg, err
	}

	return cfg, errors.Join(cfg.Mail.validate(), cfg.CORS.validate(), cfg.LoginRate.validate(), cfg.Upload.validate())
}

func (c DBConfig) LogValue() slog.Value {
	dsn := "[redacted]"
	if c.DSN == "" {
		dsn = "unset"
	}

	return slog.GroupValue(
		slog.String("dsn", dsn),
		slog.Int64("max_conns", int64(c.MaxConns)),
		slog.Int64("min_conns", int64(c.MinConns)),
	)
}

type BootstrapAdmin struct {
	Name     string `env:"BOOTSTRAP_ADMIN_NAME,required,notEmpty"`
	Email    string `env:"BOOTSTRAP_ADMIN_EMAIL,required,notEmpty"`
	Password string `env:"BOOTSTRAP_ADMIN_PASSWORD,required,notEmpty"`
}

func LoadBootstrapAdmin() (BootstrapAdmin, error) {
	var a BootstrapAdmin
	err := env.Parse(&a)

	return a, err
}

func (a BootstrapAdmin) LogValue() slog.Value {
	password := "[redacted]"
	if a.Password == "" {
		password = "unset"
	}

	return slog.GroupValue(
		slog.String("name", a.Name),
		slog.String("email", a.Email),
		slog.String("password", password),
	)
}
