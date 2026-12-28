package config

import "os"

// Config menyimpan konfigurasi aplikasi yang dibaca dari environment variable.
type Config struct {
	Port string
}

// Load membaca konfigurasi dari environment dengan nilai default yang aman.
func Load() Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	return Config{
		Port: port,
	}
}
