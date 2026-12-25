// Package config loads and validates commandcode-proxy configuration
// from environment variables (optionally seeded from a .env file).
package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// AuthMode selects how downstream clients authenticate.
type AuthMode string

const (
	// AuthManaged: downstream uses PROXY_API_KEY; upstream CC keys stay server-side.
	AuthManaged AuthMode = "managed"
	// AuthPassthrough: downstream sends its own CC key (legacy behavior).
	AuthPassthrough AuthMode = "passthrough"
)

// Config holds all runtime configuration.
type Config struct {
	// Upstream
	APIKeys    []string // key pool, fill-first order
	APIBase    string
	Version    string // reported x-command-code-version; empty = auto-refresh
	VersionPin string // forced version, overrides auto-refresh
	ZDR        bool   // request zero-data-retention upstream routing

	// Downstream auth
	AuthMode    AuthMode
	ProxyAPIKey string

	// Fingerprint
	FingerprintEnabled     bool
	FingerprintSessionIdle time.Duration
	FingerprintSeed        string
	FingerprintStateFile   string

	// Conversation identity cache; independent of fingerprint reporting.
	SessionSeed            string
	SessionCacheBackend    string
	SessionCacheTTL        time.Duration
	SessionCacheMaxEntries int
	SessionRedisURL        string
	SessionRedisPrefix     string
	SessionRedisTimeout    time.Duration
	SessionRedisRetry      time.Duration

	// Server
	Host                 string
	Port                 int
	ShutdownDrain        time.Duration
	MaxBodyBytes         int64
	MaxTokensClamp       int
	StreamIdleTimeout    time.Duration
	NonStreamIdleTimeout time.Duration
	JevUnlockMaxOptions  bool
	JevTimeout           time.Duration
	JevMaxResponseBytes  int64

	// Observability
	LogFormat         string // "json" or "text"
	LogLevel          string
	MetricsEnabled    bool
	CostHeaderEnabled bool
	DashboardEnabled  bool
	DashboardAPIKey   string
	DashboardRecent   int
}

// Load reads configuration from the environment. If a .env file exists in the
// working directory, its entries are loaded first (real env wins).
func Load() (*Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return nil, err
	}
	zdr, err := strconv.ParseBool(getEnv("CMD_ZDR", "0"))
	if err != nil {
		return nil, fmt.Errorf("config: CMD_ZDR must be a boolean (1/0 or true/false)")
	}
	unlock, err := strconv.ParseBool(getEnv("JEV_UNLOCK_MAX_OPTIONS", "false"))
	if err != nil {
		return nil, fmt.Errorf("config: JEV_UNLOCK_MAX_OPTIONS must be a boolean (1/0 or true/false)")
	}
	dashboard, err := strconv.ParseBool(getEnv("DASHBOARD_ENABLED", "false"))
	if err != nil {
		return nil, fmt.Errorf("config: DASHBOARD_ENABLED must be a boolean (1/0 or true/false)")
	}
	recent, err := positiveInt64("DASHBOARD_RECENT_REQUESTS", 100)
	if err != nil || recent > 1000 {
		return nil, fmt.Errorf("config: DASHBOARD_RECENT_REQUESTS must be between 1 and 1000")
	}
	jevTimeout, err := positiveInt64("JEV_TIMEOUT_SECONDS", 90)
	if err != nil {
		return nil, err
	}
	if jevTimeout > int64((1<<63-1)/time.Second) {
		return nil, fmt.Errorf("config: JEV_TIMEOUT_SECONDS is too large")
	}
	jevMaxResponse, err := positiveInt64("JEV_MAX_RESPONSE_BYTES", 8<<20)
	if err != nil {
		return nil, err
	}
	if jevMaxResponse == 1<<63-1 {
		return nil, fmt.Errorf("config: JEV_MAX_RESPONSE_BYTES is too large")
	}
	fingerprintIdle, err := positiveInt64("FINGERPRINT_SESSION_IDLE_SECONDS", 1800)
	if err != nil {
		return nil, err
	}
	if fingerprintIdle > int64((1<<63-1)/time.Second/2) {
		return nil, fmt.Errorf("config: FINGERPRINT_SESSION_IDLE_SECONDS is too large")
	}
	sessionTTL, err := positiveInt64("SESSION_CACHE_TTL_SECONDS", 86400)
	if err != nil || sessionTTL > 30*86400 {
		return nil, fmt.Errorf("config: SESSION_CACHE_TTL_SECONDS must be between 1 and 2592000")
	}
	sessionCapacity, err := positiveInt64("SESSION_CACHE_MAX_ENTRIES", 32768)
	if err != nil || sessionCapacity > 1000000 {
		return nil, fmt.Errorf("config: SESSION_CACHE_MAX_ENTRIES must be between 1 and 1000000")
	}
	redisTimeout, err := positiveInt64("SESSION_REDIS_TIMEOUT_MS", 200)
	if err != nil || redisTimeout > 5000 {
		return nil, fmt.Errorf("config: SESSION_REDIS_TIMEOUT_MS must be between 1 and 5000")
	}
	redisRetry, err := positiveInt64("SESSION_REDIS_RETRY_SECONDS", 5)
	if err != nil || redisRetry > 3600 {
		return nil, fmt.Errorf("config: SESSION_REDIS_RETRY_SECONDS must be between 1 and 3600")
	}
	redisURL := os.Getenv("SESSION_REDIS_URL")
	backend := "memory"
	if redisURL != "" {
		backend = "redis"
	}

	c := &Config{
		APIBase:                getEnv("COMMAND_CODE_API_BASE", "https://api.commandcode.ai"),
		Version:                os.Getenv("COMMAND_CODE_VERSION"),
		VersionPin:             os.Getenv("COMMAND_CODE_VERSION_PIN"),
		ZDR:                    zdr,
		AuthMode:               AuthMode(getEnv("AUTH_MODE", string(AuthManaged))),
		ProxyAPIKey:            os.Getenv("PROXY_API_KEY"),
		FingerprintEnabled:     getEnvBool("FINGERPRINT_ENABLED", false),
		FingerprintSessionIdle: time.Duration(fingerprintIdle) * time.Second,
		FingerprintSeed:        os.Getenv("FINGERPRINT_SEED"),
		FingerprintStateFile:   getEnv("FINGERPRINT_STATE_FILE", "./data/fingerprint.json"),
		SessionSeed:            getEnv("SESSION_SEED", os.Getenv("FINGERPRINT_SEED")),
		SessionCacheBackend:    getEnv("SESSION_CACHE_BACKEND", backend),
		SessionCacheTTL:        time.Duration(sessionTTL) * time.Second,
		SessionCacheMaxEntries: int(sessionCapacity),
		SessionRedisURL:        redisURL,
		SessionRedisPrefix:     getEnv("SESSION_REDIS_PREFIX", "commandcode:session:v2"),
		SessionRedisTimeout:    time.Duration(redisTimeout) * time.Millisecond,
		SessionRedisRetry:      time.Duration(redisRetry) * time.Second,
		Host:                   getEnv("HOST", "0.0.0.0"),
		ShutdownDrain:          time.Duration(getEnvInt("SHUTDOWN_DRAIN_SECONDS", 30)) * time.Second,
		MaxBodyBytes:           int64(getEnvInt("MAX_BODY_BYTES", 64*1024*1024)),
		MaxTokensClamp:         getEnvInt("MAX_TOKENS_CLAMP", 200000),
		StreamIdleTimeout:      time.Duration(getEnvInt("STREAM_IDLE_TIMEOUT_SECONDS", 30)) * time.Second,
		NonStreamIdleTimeout:   time.Duration(getEnvInt("NONSTREAM_IDLE_TIMEOUT_SECONDS", 90)) * time.Second,
		JevUnlockMaxOptions:    unlock,
		JevTimeout:             time.Duration(jevTimeout) * time.Second,
		JevMaxResponseBytes:    jevMaxResponse,
		LogFormat:              getEnv("LOG_FORMAT", "json"),
		LogLevel:               getEnv("LOG_LEVEL", "info"),
		MetricsEnabled:         getEnvBool("METRICS_ENABLED", true),
		CostHeaderEnabled:      getEnvBool("COST_HEADER_ENABLED", false),
		DashboardEnabled:       dashboard,
		DashboardAPIKey:        os.Getenv("DASHBOARD_API_KEY"),
		DashboardRecent:        int(recent),
	}
	c.Port = getEnvInt("PORT", 3050)

	for _, k := range strings.Split(os.Getenv("COMMAND_CODE_API_KEY"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			c.APIKeys = append(c.APIKeys, k)
		}
	}

	return c, c.Validate()
}

// Validate enforces fail-fast invariants at startup.
func (c *Config) Validate() error {
	if len(c.APIKeys) == 0 {
		return fmt.Errorf("config: COMMAND_CODE_API_KEY is required (comma-separated for key pool)")
	}
	switch c.AuthMode {
	case AuthManaged:
		if c.ProxyAPIKey == "" {
			return fmt.Errorf("config: PROXY_API_KEY is required when AUTH_MODE=managed")
		}
	case AuthPassthrough:
	default:
		return fmt.Errorf("config: AUTH_MODE must be %q or %q, got %q", AuthManaged, AuthPassthrough, c.AuthMode)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("config: PORT out of range: %d", c.Port)
	}
	if c.MaxBodyBytes <= 0 {
		return fmt.Errorf("config: MAX_BODY_BYTES must be positive")
	}
	if c.LogFormat != "json" && c.LogFormat != "text" {
		return fmt.Errorf("config: LOG_FORMAT must be \"json\" or \"text\", got %q", c.LogFormat)
	}
	if c.DashboardEnabled && c.DashboardAPIKey != "" && strings.TrimSpace(c.DashboardAPIKey) == "" {
		return fmt.Errorf("config: DASHBOARD_API_KEY must not contain only whitespace; leave it empty to disable dashboard authentication")
	}
	switch c.SessionCacheBackend {
	case "", "memory", "off":
	case "redis":
		if c.SessionRedisURL == "" {
			return fmt.Errorf("config: SESSION_REDIS_URL is required for redis")
		}
		if strings.TrimSpace(c.SessionSeed) == "" {
			return fmt.Errorf("config: shared Redis sessions require SESSION_SEED or FINGERPRINT_SEED shared by all Pods")
		}
	default:
		return fmt.Errorf("config: SESSION_CACHE_BACKEND must be memory, redis or off")
	}
	if len(c.SessionRedisPrefix) > 128 {
		return fmt.Errorf("config: SESSION_REDIS_PREFIX is too long")
	}
	for _, ch := range c.SessionRedisPrefix {
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == ':' || ch == '_' || ch == '-' {
			continue
		}
		return fmt.Errorf("config: SESSION_REDIS_PREFIX must contain only letters, digits, colons, underscores or hyphens")
	}
	return nil
}

// Addr returns the listen address.
func (c *Config) Addr() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// loadDotEnv seeds environment variables from a .env file. Existing
// environment variables take precedence; malformed lines are skipped.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("config: open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	return sc.Err()
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func positiveInt64(key string, fallback int64) (int64, error) {
	n, err := strconv.ParseInt(getEnv(key, strconv.FormatInt(fallback, 10)), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("config: %s must be a positive integer", key)
	}
	return n, nil
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}
