package postgres

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/lib/pq"
	"time"
)

// Default configuration values
const (
	DefaultHost            = "localhost"
	DefaultPort            = 5432
	DefaultSSLMode         = "disable"
	DefaultConnectTimeout  = 10 * time.Second
	DefaultQueryTimeout    = 30 * time.Second
	DefaultMaxOpenConns    = 25
	DefaultMaxIdleConns    = 5
	DefaultConnMaxLifetime = 5 * time.Minute
	DefaultConnMaxIdleTime = 10 * time.Minute
	DefaultApplicationName = "simpleorm"
)

// PostgresConfig holds the configuration for PostgreSQL database connection
type PostgresConfig struct {
	// Connection parameters
	Host     string // Database host (default: "localhost")
	Port     int    // Database port (default: 5432)
	User     string // Database user (required)
	Password string // Database password (required)
	DBName   string // Database name (required)
	SSLMode  string // SSL mode: "disable", "require", "verify-ca", "verify-full" (default: "disable")

	// Connection pooling
	MaxOpenConns    int           // Maximum number of open connections (default: 25)
	MaxIdleConns    int           // Maximum number of idle connections (default: 5)
	ConnMaxLifetime time.Duration // Maximum lifetime of a connection (default: 5 minutes)
	ConnMaxIdleTime time.Duration // Maximum idle time of a connection (default: 10 minutes)

	// Timeouts
	ConnectTimeout time.Duration // Connection timeout (default: 10 seconds)
	QueryTimeout   time.Duration // Query execution timeout (default: 30 seconds)

	// Additional parameters
	ApplicationName string            // Application name for logging (default: "simpleorm")
	SearchPath      string            // Schema search path (optional)
	Timezone        string            // Timezone (optional, e.g., "UTC")
	ExtraParams     map[string]string // Additional connection parameters (optional)
}

// NewDefaultConfig creates a new PostgresConfig with default values
func NewDefaultConfig() *PostgresConfig {
	return &PostgresConfig{
		Host:            DefaultHost,
		Port:            DefaultPort,
		SSLMode:         DefaultSSLMode,
		MaxOpenConns:    DefaultMaxOpenConns,
		MaxIdleConns:    DefaultMaxIdleConns,
		ConnMaxLifetime: DefaultConnMaxLifetime,
		ConnMaxIdleTime: DefaultConnMaxIdleTime,
		ConnectTimeout:  DefaultConnectTimeout,
		QueryTimeout:    DefaultQueryTimeout,
		ApplicationName: DefaultApplicationName,
		ExtraParams:     make(map[string]string),
	}
}

// NewConfig creates a new PostgresConfig with the specified database credentials
// and applies default values for other settings
func NewConfig(host string, port int, user, password, dbName string) *PostgresConfig {
	config := NewDefaultConfig()
	config.Host = host
	config.Port = port
	config.User = user
	config.Password = password
	config.DBName = dbName
	return config
}

// Validate checks if the configuration is valid
func (c *PostgresConfig) Validate() error {
	if c.User == "" {
		return fmt.Errorf("%w: user is required", ErrPostgresInvalidConfig)
	}
	if c.DBName == "" {
		return fmt.Errorf("%w: database name is required", ErrPostgresInvalidConfig)
	}
	if c.Host == "" {
		c.Host = DefaultHost
	}
	if c.Port <= 0 || c.Port > 65535 {
		c.Port = DefaultPort
	}
	if c.SSLMode == "" {
		c.SSLMode = DefaultSSLMode
	}
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = DefaultMaxOpenConns
	}
	if c.MaxIdleConns <= 0 {
		c.MaxIdleConns = DefaultMaxIdleConns
	}
	if c.MaxIdleConns > c.MaxOpenConns {
		c.MaxIdleConns = c.MaxOpenConns
	}
	if c.ConnMaxLifetime <= 0 {
		c.ConnMaxLifetime = DefaultConnMaxLifetime
	}
	if c.ConnMaxIdleTime <= 0 {
		c.ConnMaxIdleTime = DefaultConnMaxIdleTime
	}
	if c.ConnectTimeout <= 0 {
		c.ConnectTimeout = DefaultConnectTimeout
	}
	if c.QueryTimeout <= 0 {
		c.QueryTimeout = DefaultQueryTimeout
	}
	if c.ApplicationName == "" {
		c.ApplicationName = DefaultApplicationName
	}

	// Validate SSL mode
	validSSLModes := map[string]bool{
		"disable":     true,
		"require":     true,
		"verify-ca":   true,
		"verify-full": true,
		"prefer":      true,
		"allow":       true,
	}
	if !validSSLModes[c.SSLMode] {
		return fmt.Errorf("%w: invalid SSL mode '%s'", ErrPostgresInvalidConfig, c.SSLMode)
	}

	return nil
}

// ToDSN converts the PostgresConfig to a Data Source Name (DSN) connection string
// Format: postgres://user:password@host:port/dbname?param1=value1&param2=value2
func (c *PostgresConfig) ToDSN() (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}

	// Build the base DSN
	userInfo := url.UserPassword(c.User, c.Password)
	hostPort := fmt.Sprintf("%s:%d", c.Host, c.Port)

	u := &url.URL{
		Scheme: "postgres",
		User:   userInfo,
		Host:   hostPort,
		Path:   c.DBName,
	}

	// Build query parameters
	params := url.Values{}

	// SSL mode
	params.Set("sslmode", c.SSLMode)

	// Connect timeout (in seconds)
	if c.ConnectTimeout > 0 {
		params.Set("connect_timeout", fmt.Sprintf("%d", int(c.ConnectTimeout.Seconds())))
	}

	// Application name
	if c.ApplicationName != "" {
		params.Set("application_name", c.ApplicationName)
	}

	// Search path
	if c.SearchPath != "" {
		params.Set("search_path", c.SearchPath)
	}

	// Timezone
	if c.Timezone != "" {
		params.Set("timezone", c.Timezone)
	}

	// Add extra parameters
	for key, value := range c.ExtraParams {
		params.Set(key, value)
	}

	u.RawQuery = params.Encode()

	return u.String(), nil
}

// ToSimpleDSN converts the PostgresConfig to a simple DSN connection string
// Format: host=localhost port=5432 user=postgres password=secret dbname=mydb sslmode=disable
func (c *PostgresConfig) ToSimpleDSN() (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	params := map[string]string{
		"host": c.Host, "port": strconv.Itoa(c.Port), "user": c.User,
		"password": c.Password, "dbname": c.DBName, "sslmode": c.SSLMode,
	}
	if c.ConnectTimeout > 0 {
		params["connect_timeout"] = strconv.Itoa(int(c.ConnectTimeout.Seconds()))
	}
	for key, value := range map[string]string{"application_name": c.ApplicationName, "search_path": c.SearchPath, "timezone": c.Timezone} {
		if value != "" {
			params[key] = value
		}
	}
	for key, value := range c.ExtraParams {
		params[key] = value
	}
	parts := make([]string, 0, len(params))
	escape := strings.NewReplacer(`\`, `\\`, `'`, `\'`)
	for key, value := range params {
		if key == "" || strings.ContainsAny(key, " =\t\r\n\\'") {
			return "", fmt.Errorf("%w: invalid parameter name", ErrPostgresInvalidDSN)
		}
		// Empty and whitespace-containing values must not consume the next DSN field.
		if value == "" || strings.ContainsAny(value, " \t\r\n\\'") {
			value = "'" + escape.Replace(value) + "'"
		}
		parts = append(parts, key+"="+value)
	}
	return strings.Join(parts, " "), nil
}

// Clone creates a deep copy of the PostgresConfig
func (c *PostgresConfig) Clone() *PostgresConfig {
	clone := &PostgresConfig{
		Host:            c.Host,
		Port:            c.Port,
		User:            c.User,
		Password:        c.Password,
		DBName:          c.DBName,
		SSLMode:         c.SSLMode,
		MaxOpenConns:    c.MaxOpenConns,
		MaxIdleConns:    c.MaxIdleConns,
		ConnMaxLifetime: c.ConnMaxLifetime,
		ConnMaxIdleTime: c.ConnMaxIdleTime,
		ConnectTimeout:  c.ConnectTimeout,
		QueryTimeout:    c.QueryTimeout,
		ApplicationName: c.ApplicationName,
		SearchPath:      c.SearchPath,
		Timezone:        c.Timezone,
		ExtraParams:     make(map[string]string),
	}

	// Copy extra params
	for key, value := range c.ExtraParams {
		clone.ExtraParams[key] = value
	}

	return clone
}

// WithSSLMode sets the SSL mode and returns the config for method chaining
func (c *PostgresConfig) WithSSLMode(mode string) *PostgresConfig {
	c.SSLMode = mode
	return c
}

// WithConnectionPool sets the connection pool parameters and returns the config for method chaining
func (c *PostgresConfig) WithConnectionPool(maxOpen, maxIdle int, maxLifetime, maxIdleTime time.Duration) *PostgresConfig {
	c.MaxOpenConns = maxOpen
	c.MaxIdleConns = maxIdle
	c.ConnMaxLifetime = maxLifetime
	c.ConnMaxIdleTime = maxIdleTime
	return c
}

// WithTimeouts sets the timeout parameters and returns the config for method chaining
func (c *PostgresConfig) WithTimeouts(connectTimeout, queryTimeout time.Duration) *PostgresConfig {
	c.ConnectTimeout = connectTimeout
	c.QueryTimeout = queryTimeout
	return c
}

// WithApplicationName sets the application name and returns the config for method chaining
func (c *PostgresConfig) WithApplicationName(name string) *PostgresConfig {
	c.ApplicationName = name
	return c
}

// WithSearchPath sets the schema search path and returns the config for method chaining
func (c *PostgresConfig) WithSearchPath(path string) *PostgresConfig {
	c.SearchPath = path
	return c
}

// WithTimezone sets the timezone and returns the config for method chaining
func (c *PostgresConfig) WithTimezone(tz string) *PostgresConfig {
	c.Timezone = tz
	return c
}

// WithExtraParam adds an extra connection parameter and returns the config for method chaining
func (c *PostgresConfig) WithExtraParam(key, value string) *PostgresConfig {
	if c.ExtraParams == nil {
		c.ExtraParams = make(map[string]string)
	}
	c.ExtraParams[key] = value
	return c
}

// String returns a safe string representation of the config (without password)
func (c *PostgresConfig) String() string {
	return fmt.Sprintf("PostgreSQL{host=%s, port=%d, user=%s, dbname=%s, sslmode=%s}",
		c.Host, c.Port, c.User, c.DBName, c.SSLMode)
}

// ParseDSN parses a PostgreSQL DSN connection string and returns a PostgresConfig
// Supports both URL format and key=value format
func ParseDSN(dsn string) (*PostgresConfig, error) {
	config := NewDefaultConfig()
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		var err error
		dsn, err = pq.ParseURL(dsn)
		if err != nil {
			return nil, fmt.Errorf("%w: malformed URL", ErrPostgresInvalidDSN)
		}
	}
	params, err := parseDSNParams(dsn)
	if err != nil {
		return nil, err
	}
	for key, value := range params {
		switch key {
		case "host":
			config.Host = value
		case "user":
			config.User = value
		case "password":
			config.Password = value
		case "dbname":
			config.DBName = value
		case "sslmode":
			config.SSLMode = value
		case "application_name":
			config.ApplicationName = value
		case "search_path":
			config.SearchPath = value
		case "timezone":
			config.Timezone = value
		case "port":
			n, e := strconv.Atoi(value)
			if e != nil || n <= 0 || n > 65535 {
				return nil, fmt.Errorf("%w: invalid port", ErrPostgresInvalidDSN)
			}
			config.Port = n
		case "connect_timeout":
			n, e := strconv.ParseInt(value, 10, 32)
			if e != nil || n <= 0 {
				return nil, fmt.Errorf("%w: invalid connect_timeout", ErrPostgresInvalidDSN)
			}
			config.ConnectTimeout = time.Duration(n) * time.Second
		default:
			config.ExtraParams[key] = value
		}
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	return config, nil
}

// parseDSNParams handles libpq single-quoted values and backslash escapes.
func parseDSNParams(dsn string) (map[string]string, error) {
	params := make(map[string]string)
	invalid := func() (map[string]string, error) {
		return nil, fmt.Errorf("%w: malformed parameters", ErrPostgresInvalidDSN)
	}
	input := []rune(dsn)
	for i := 0; i < len(input); {
		for i < len(input) && unicode.IsSpace(input[i]) {
			i++
		}
		if i == len(input) {
			break
		}
		start := i
		for i < len(input) && input[i] != '=' && !unicode.IsSpace(input[i]) {
			i++
		}
		key := string(input[start:i])
		for i < len(input) && unicode.IsSpace(input[i]) {
			i++
		}
		if key == "" || i == len(input) || input[i] != '=' {
			return invalid()
		}
		i++
		for i < len(input) && unicode.IsSpace(input[i]) {
			i++
		}
		quoted := i < len(input) && input[i] == '\''
		if quoted {
			i++
		}
		var value strings.Builder
		closed := !quoted
		for i < len(input) {
			c := input[i]
			if c == '\\' {
				i++
				if i == len(input) {
					return invalid()
				}
				value.WriteRune(input[i])
				i++
				continue
			}
			if quoted && c == '\'' {
				i++
				closed = true
				break
			}
			if !quoted && unicode.IsSpace(c) {
				break
			}
			value.WriteRune(c)
			i++
		}
		if !closed || i < len(input) && !unicode.IsSpace(input[i]) {
			return invalid()
		}
		params[key] = value.String()
	}
	return params, nil
}
