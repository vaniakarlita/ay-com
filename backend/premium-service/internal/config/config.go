package config

import (
	"errors"
	"os"
	"strings"
)

type Config struct {
	Env                 string
	LogLevel            string
	GRPCPort            string
	DatabaseURL         string
	AuthAddr            string
	RabbitURL           string
	EncryptionKey       string
	StripeSecretKey     string
	StripeWebhookSecret string
	SupabaseURL         string
	SupabaseBucket      string
	MonthlyPriceID      string
	YearlyPriceID       string
}

func Load() *Config {
	env := get("APP_ENV", "development")
	defaultLevel := "debug"
	if env == "production" {
		defaultLevel = "info"
	}

	return &Config{
		Env:                 env,
		LogLevel:            get("LOG_LEVEL", defaultLevel),
		GRPCPort:            get("PREMIUM_GRPC_PORT", "50057"),
		DatabaseURL:         get("PREMIUM_DATABASE_URL", "postgres://premium_user:premium_pass@localhost:5439/premium_db?sslmode=disable"),
		AuthAddr:            get("AUTH_SERVICE_ADDR", "localhost:50051"),
		RabbitURL:           get("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
		EncryptionKey:       os.Getenv("PREMIUM_ENCRYPTION_KEY"),
		StripeSecretKey:     os.Getenv("STRIPE_SECRET_KEY"),
		StripeWebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"),
		SupabaseURL:         get("SUPABASE_URL", ""),
		SupabaseBucket:      get("SUPABASE_BUCKET", "media"),
		MonthlyPriceID:      os.Getenv("STRIPE_MONTHLY_PRICE_ID"),
		YearlyPriceID:       os.Getenv("STRIPE_YEARLY_PRICE_ID"),
	}
}

func (c *Config) Validate() error {
	if strings.TrimSpace(c.EncryptionKey) == "" {
		return errors.New("PREMIUM_ENCRYPTION_KEY is required")
	}
	if strings.TrimSpace(c.StripeSecretKey) == "" {
		return errors.New("STRIPE_SECRET_KEY is required")
	}
	if strings.HasPrefix(strings.TrimSpace(c.StripeSecretKey), "sk_live_") {
		return errors.New("live Stripe keys (sk_live_) are forbidden; use test mode keys")
	}
	if strings.TrimSpace(c.StripeWebhookSecret) == "" {
		return errors.New("STRIPE_WEBHOOK_SECRET is required")
	}
	return nil
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
