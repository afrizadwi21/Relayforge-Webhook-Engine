package config

import "os"

// Config menyimpan konfigurasi aplikasi yang dibaca dari environment variable.
type Config struct {
	Port        string
	DatabaseURL string
}

// Load membaca konfigurasi dari environment dengan nilai default yang aman.
func Load() Config {
	return Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: getEnv("DATABASE_URL", "postgres://relayforge:relayforge_dev_password@localhost:5444/relayforge?sslmode=disable"),
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
