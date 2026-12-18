package config

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
)

type Config struct {
	Server *ServerConfig
	DB     *DBConfig
	Redis  *RedisConfig
}

type ServerConfig struct {
	Host         string
	Port         string
	Mode         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
	// RequestTimeout must be below WriteTimeout.
	RequestTimeout time.Duration
	SearchTimeout  time.Duration
	// SearchMaxDBQueries leaves the rest of the pool to other endpoints.
	SearchMaxDBQueries int
	SearchQueueTimeout time.Duration
}

func (c ServerConfig) Addr() string {
	return net.JoinHostPort(c.Host, c.Port)
}

type DBConfig struct {
	Driver          string
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type RedisConfig struct {
	Host         string
	Port         string
	DB           int
	Password     string
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

func (c RedisConfig) Addr() string {
	return net.JoinHostPort(c.Host, c.Port)
}

func InitConfig() Config {
	err := godotenv.Load()
	if errors.Is(err, fs.ErrNotExist) {
		log.Print("No .env file found, using environment variables only")
	} else if err != nil {
		log.Fatalf("Error loading .env file: %s", err.Error())
	}

	serverConf := ServerConfig{
		Host:               getEnv("SERVER_HOST", ""),
		Port:               getEnv("SERVER_PORT", "8080"),
		Mode:               getEnv("SERVER_MODE", gin.DebugMode),
		ReadTimeout:        getEnvDuration("SERVER_READ_TIMEOUT", 10*time.Second),
		WriteTimeout:       getEnvDuration("SERVER_WRITE_TIMEOUT", 10*time.Second),
		IdleTimeout:        getEnvDuration("SERVER_IDLE_TIMEOUT", 60*time.Second),
		RequestTimeout:     getEnvDuration("REQUEST_TIMEOUT", 5*time.Second),
		SearchTimeout:      getEnvDuration("SEARCH_TIMEOUT", 5*time.Second),
		SearchMaxDBQueries: getEnvInt("SEARCH_MAX_DB_QUERIES", 12),
		SearchQueueTimeout: getEnvDuration("SEARCH_QUEUE_TIMEOUT", time.Second),
	}

	switch serverConf.Mode {
	case gin.DebugMode, gin.ReleaseMode, gin.TestMode:
	default:
		log.Fatalf("Invalid SERVER_MODE %q: must be one of debug, release, test", serverConf.Mode)
	}

	if serverConf.RequestTimeout <= 0 || serverConf.RequestTimeout >= serverConf.WriteTimeout {
		log.Fatalf("Invalid REQUEST_TIMEOUT %s: must be greater than 0 and less than SERVER_WRITE_TIMEOUT (%s)", serverConf.RequestTimeout, serverConf.WriteTimeout)
	}

	if serverConf.SearchTimeout <= 0 || serverConf.SearchTimeout > serverConf.RequestTimeout {
		log.Fatalf("Invalid SEARCH_TIMEOUT %s: must be greater than 0 and at most REQUEST_TIMEOUT (%s)", serverConf.SearchTimeout, serverConf.RequestTimeout)
	}

	if serverConf.SearchQueueTimeout <= 0 || serverConf.SearchQueueTimeout >= serverConf.SearchTimeout {
		log.Fatalf("Invalid SEARCH_QUEUE_TIMEOUT %s: must be greater than 0 and less than SEARCH_TIMEOUT (%s)", serverConf.SearchQueueTimeout, serverConf.SearchTimeout)
	}

	dbconf := DBConfig{
		Driver:          os.Getenv("DB_DRIVER"),
		Host:            os.Getenv("DB_HOST"),
		Port:            os.Getenv("DB_PORT"),
		Name:            os.Getenv("DB_NAME"),
		User:            os.Getenv("DB_USER"),
		Password:        os.Getenv("DB_PASSWORD"),
		MaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 25),
		MaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 25),
		ConnMaxLifetime: getEnvDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute),
	}

	// 0 means an unlimited pool, which has no share to protect.
	if serverConf.SearchMaxDBQueries < 1 || (dbconf.MaxOpenConns > 0 && serverConf.SearchMaxDBQueries >= dbconf.MaxOpenConns) {
		log.Fatalf("Invalid SEARCH_MAX_DB_QUERIES %d: must be at least 1 and less than DB_MAX_OPEN_CONNS (%d)", serverConf.SearchMaxDBQueries, dbconf.MaxOpenConns)
	}

	// The cache is optional, so keep its timeouts short: a dead Redis must not
	// eat the SEARCH_TIMEOUT budget before the query falls back to Postgres.
	redisConf := RedisConfig{
		Host:         getEnv("REDIS_HOST", "localhost"),
		Port:         getEnv("REDIS_PORT", "6379"),
		DB:           getEnvInt("REDIS_DB", 0),
		Password:     os.Getenv("REDIS_PASSWORD"),
		DialTimeout:  getEnvDuration("REDIS_DIAL_TIMEOUT", 200*time.Millisecond),
		ReadTimeout:  getEnvDuration("REDIS_READ_TIMEOUT", 100*time.Millisecond),
		WriteTimeout: getEnvDuration("REDIS_WRITE_TIMEOUT", 100*time.Millisecond),
	}

	return Config{Server: &serverConf, DB: &dbconf, Redis: &redisConf}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}

	d, err := time.ParseDuration(value)
	if err != nil {
		log.Fatalf("Invalid %s %q: must be a duration like 10s or 1m", key, value)
	}
	return d
}

func getEnvInt(key string, fallback int) int {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		log.Fatalf("Invalid %s %q: must be a non-negative integer", key, value)
	}
	return n
}

func Connect(cfg DBConfig) (*sqlx.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.Host,
		cfg.Port,
		cfg.User,
		cfg.Password,
		cfg.Name,
	)

	db, err := sqlx.Connect(cfg.Driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	return db, nil
}

func ConnectRedis(cfg RedisConfig) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:         cfg.Addr(),
		Password:     cfg.Password,
		DB:           cfg.DB,
		Protocol:     2,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	})
}
