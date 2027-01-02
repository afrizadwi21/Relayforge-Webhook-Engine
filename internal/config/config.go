package config

import "os"

type Config struct {
	Port          string
	DatabaseURL   string
	RedisAddr     string
	WebhookSecret string
}

func Load() Config {
	return Config{
		Port:          getEnv("PORT", "8080"),
		DatabaseURL:   getEnv("DATABASE_URL", "postgres://relayforge:relayforge_dev_password@localhost:5444/relayforge?sslmode=disable"),
		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6380"),
		WebhookSecret: getEnv("WEBHOOK_SECRET", "relayforge_dev_secret"),
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
