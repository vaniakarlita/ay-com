package config

import "os"

type Config struct {
	Env         string
	LogLevel    string
	GRPCPort    string
	DatabaseURL string
	RedisAddr   string
	RabbitURL   string
}

func Load() *Config {
	env := get("APP_ENV", "development")
	defaultLevel := "debug"
	if env == "production" {
		defaultLevel = "info"
	}

	return &Config{
		Env:         env,
		LogLevel:    get("LOG_LEVEL", defaultLevel),
		GRPCPort:    get("COMMUNITY_GRPC_PORT", "50055"),
		DatabaseURL: get("COMMUNITY_DATABASE_URL", "postgres://community_user:community_pass@localhost:5437/community_db?sslmode=disable"),
		RedisAddr:   get("REDIS_ADDR", "localhost:6379"),
		RabbitURL:   get("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
	}
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
