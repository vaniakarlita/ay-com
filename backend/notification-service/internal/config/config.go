package config

import "os"

type Config struct {
	Env       string
	LogLevel  string
	Port      string
	GRPCPort  string
	DBURL     string
	RedisAddr string
	RabbitURL string
	UserAddr  string
	AuthAddr  string
	SMTPHost  string
	SMTPPort  string
	SMTPUser  string
	SMTPPass  string
	From      string
}

func Load() Config {
	env := get("APP_ENV", "development")
	defaultLevel := "debug"
	if env == "production" {
		defaultLevel = "info"
	}

	return Config{
		Env:       env,
		LogLevel:  get("LOG_LEVEL", defaultLevel),
		Port:      get("PORT", "8084"),
		GRPCPort:  get("GRPC_PORT", "50054"),
		DBURL:     get("NOTIFICATION_DB_URL", "postgres://notification_user:notification_pass@localhost:5436/notification_db?sslmode=disable"),
		RedisAddr: get("REDIS_ADDR", "localhost:6379"),
		RabbitURL: get("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
		UserAddr:  get("USER_SERVICE_ADDR", "localhost:50053"),
		AuthAddr:  get("AUTH_SERVICE_ADDR", "localhost:50051"),
		SMTPHost:  get("SMTP_HOST", "localhost"),
		SMTPPort:  get("SMTP_PORT", "1025"),
		SMTPUser:  get("SMTP_USER", ""),
		SMTPPass:  get("SMTP_PASS", ""),
		From:      get("SMTP_FROM", "AY.com <no-reply@ay.com>"),
	}
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}