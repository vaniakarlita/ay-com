package config

import "os"

type Config struct {
	Env            string
	LogLevel       string
	GRPCPort       string
	DatabaseURL    string
	RedisAddr      string
	UserAddr       string
	SupabaseURL    string
	SupabaseBucket string
}

func Load() *Config {
	env := get("APP_ENV", "development")
	defaultLevel := "debug"
	if env == "production" {
		defaultLevel = "info"
	}

	return &Config{
		Env:            env,
		LogLevel:       get("LOG_LEVEL", defaultLevel),
		GRPCPort:       get("MESSAGE_GRPC_PORT", "50056"),
		DatabaseURL:    get("MESSAGE_DATABASE_URL", "postgres://message_user:message_pass@localhost:5438/message_db?sslmode=disable"),
		RedisAddr:      get("REDIS_ADDR", "localhost:6379"),
		UserAddr:       get("USER_SERVICE_ADDR", "localhost:50053"),
		SupabaseURL:    get("SUPABASE_URL", ""),
		SupabaseBucket: get("SUPABASE_BUCKET", "media"),
	}
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
