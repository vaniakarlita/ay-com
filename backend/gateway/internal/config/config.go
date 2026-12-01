package config

import (
	"errors"
	"os"
)

const devAccessSecret = "dev-access-secret-do-not-use-in-production"

type Config struct {
	Env             string
	Port            string
	AuthAddr        string
	ThreadAddr      string
	UserAddr         string
	NotificationAddr string
	CommunityAddr    string
	MessageAddr      string
	PremiumAddr      string
	AIServiceURL     string
	AIInternalSecret string
	RedisAddr        string
	AllowedOrigin    string
	LogLevel        string
	JWTAccessSecret string
	SupabaseURL     string
	SupabaseKey     string
	SupabaseBucket  string
	RabbitURL       string
}

func Load() Config {
	env := get("APP_ENV", "development")
	defaultLevel := "debug"
	if env == "production" {
		defaultLevel = "info"
	}

	return Config{
		Env:             env,
		Port:            get("PORT", "8080"),
		AuthAddr:        get("AUTH_SERVICE_ADDR", "localhost:50051"),
		ThreadAddr:      get("THREAD_SERVICE_ADDR", "localhost:50052"),
		UserAddr:        get("USER_SERVICE_ADDR", "localhost:50053"),
		NotificationAddr: get("NOTIFICATION_SERVICE_ADDR", "localhost:50054"),
		CommunityAddr:    get("COMMUNITY_SERVICE_ADDR", "localhost:50055"),
		MessageAddr:      get("MESSAGE_SERVICE_ADDR", "localhost:50056"),
		PremiumAddr:      get("PREMIUM_SERVICE_ADDR", "localhost:50057"),
		AIServiceURL:     get("AI_SERVICE_URL", "http://localhost:5000"),
		AIInternalSecret: get("AI_INTERNAL_SECRET", "dev-ai-internal-secret"),
		RedisAddr:        get("REDIS_ADDR", "localhost:6379"),
		AllowedOrigin:   get("ALLOWED_ORIGIN", "http://localhost:5173"),
		LogLevel:        get("LOG_LEVEL", defaultLevel),
		JWTAccessSecret: get("JWT_ACCESS_SECRET", devAccessSecret),
		SupabaseURL:     get("SUPABASE_URL", ""),
		SupabaseKey:     get("SUPABASE_SERVICE_KEY", ""),
		SupabaseBucket:  get("SUPABASE_BUCKET", "media"),
		RabbitURL:       get("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
	}
}

func (c Config) Validate() error {
	if c.Env == "production" && c.JWTAccessSecret == devAccessSecret {
		return errors.New("JWT_ACCESS_SECRET must be set in production")
	}
	return nil
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}