package gormdb

import (
	"errors"
	"sync"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Driver identifies the database engine.
type Driver string

const (
	MySQL      Driver = "mysql"
	PostgreSQL Driver = "postgres"
)

// Sentinel errors returned by this package. Callers can match them with
// errors.Is. ErrRecordNotFound aliases gorm.ErrRecordNotFound so that both
// this package's helpers and raw GORM calls compare equal.
var (
	// ErrDSNRequired is returned by Connect when Config.DSN is empty.
	ErrDSNRequired = errors.New("gormdb: DSN is required")

	// ErrNotConnected is returned by operations that need an established
	// connection when Connect has not been called (or Close was called).
	ErrNotConnected = errors.New("gormdb: not connected; call Connect first")

	// ErrUnsupportedDriver is returned for an unknown Config.Driver.
	ErrUnsupportedDriver = errors.New("gormdb: unsupported driver")
)

// DBClient wraps a *gorm.DB with connection management, read-replica
// support, pool configuration, and optional connection monitoring.
// Use NewDBClient to create one, or use the package-level functions
// that operate on a default global instance.
type DBClient struct {
	db         *gorm.DB
	mu         sync.RWMutex // protects all fields below
	clientName string
	dbConfig   Config

	monitoringEnabled     bool
	monitoringLogInterval time.Duration
	stopMonitor           func() // cancels the monitoring goroutine's context; nil when not running
}

// NewDBClient creates a new DBClient with the given name and config.
// Call Connect on the returned client to establish the connection.
//
//	dbc := gormdb.NewDBClient("orders-db", gormdb.Config{
//	    Driver: gormdb.PostgreSQL,
//	    DSN:    "host=localhost user=app dbname=orders ...",
//	})
//	if err := dbc.Connect(ctx); err != nil { ... }
func NewDBClient(name string, config Config) *DBClient {
	return &DBClient{
		clientName: name,
		dbConfig:   applyDefaults(config),
	}
}

// Config holds everything needed to open a primary database connection,
// optionally register read replicas, and tune the connection pool.
type Config struct {
	// Driver selects the SQL dialect (MySQL or PostgreSQL).
	Driver Driver

	// DSN is the primary (writer) data-source name. Required.
	DSN string

	// Connection pool tuning for the primary connection.
	// Zero values are replaced with safe defaults by applyDefaults.
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxIdleTime time.Duration
	ConnMaxLifetime time.Duration

	// Replica holds optional read-replica DSNs and their own pool settings.
	Replica ReplicaConfig

	// SlowQueryThreshold is the duration after which a SQL query is logged
	// at WARN level as a "slow query". Default: 200 ms.
	// Zero means use the default; set a very large value to effectively disable.
	SlowQueryThreshold time.Duration

	// GormLogLevel controls the verbosity of the built-in GORM logger.
	// Uses gormlogger.Silent / Error / Warn / Info constants.
	// Default: gormlogger.Warn (logs errors and slow queries).
	GormLogLevel gormlogger.LogLevel

	// GormConfig is forwarded to gorm.Open. If nil, a default &gorm.Config{}
	// is used.
	GormConfig *gorm.Config
}

// ReplicaConfig holds DSNs and pool settings for read replicas.
// All replicas share the same Driver as the primary connection.
type ReplicaConfig struct {
	DSN             []string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxIdleTime time.Duration
	ConnMaxLifetime time.Duration
}

func applyDefaults(config Config) Config {
	if config.MaxOpenConns <= 0 {
		config.MaxOpenConns = 10
	}
	if config.MaxIdleConns <= 0 {
		config.MaxIdleConns = 5
	}
	if config.ConnMaxIdleTime <= 0 {
		config.ConnMaxIdleTime = 3 * time.Minute
	}
	if config.ConnMaxLifetime <= 0 {
		config.ConnMaxLifetime = 10 * time.Minute
	}

	if len(config.Replica.DSN) > 0 {
		if config.Replica.MaxOpenConns <= 0 {
			config.Replica.MaxOpenConns = 10
		}
		if config.Replica.MaxIdleConns <= 0 {
			config.Replica.MaxIdleConns = 5
		}
		if config.Replica.ConnMaxIdleTime <= 0 {
			config.Replica.ConnMaxIdleTime = 3 * time.Minute
		}
		if config.Replica.ConnMaxLifetime <= 0 {
			config.Replica.ConnMaxLifetime = 10 * time.Minute
		}
	}

	if config.SlowQueryThreshold == 0 {
		config.SlowQueryThreshold = 200 * time.Millisecond
	}

	if config.GormLogLevel == 0 {
		config.GormLogLevel = gormlogger.Warn
	}

	// Ensure GormConfig is initialized.
	if config.GormConfig == nil {
		config.GormConfig = &gorm.Config{}
	}

	// Use the structured JSON logger when no custom logger has been set.
	if config.GormConfig.Logger == nil {
		config.GormConfig.Logger = &GormLogger{
			SlowThreshold:             config.SlowQueryThreshold,
			LogLevel:                  config.GormLogLevel,
			IgnoreRecordNotFoundError: true,
		}
	}

	return config
}
