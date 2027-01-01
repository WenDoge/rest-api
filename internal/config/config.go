package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
)

var (
	ErrNoJWT               = errors.New("JWTSecret is required")
	ErrInvalidDuration     = errors.New("invalid duration value")
	ErrNonPositiveDuration = errors.New("non-positive duration value")
)

type Config struct {
	DatabaseURL  string
	Port         string
	JWTSecret    string
	CookieSecure bool
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
}

const (
	DefaultAccessTTL  = 15 * time.Minute
	DefaultRefreshTTL = 7 * 24 * time.Hour
)

func LoadConfig() (*Config, error) {
	if err := godotenv.Load(); err != nil {

		log.Print(err)

		return nil, err
	}

	if os.Getenv("JWT_SECRET") == "" || os.Getenv("JWT_SECRET") == "change-me" {
		return nil, ErrNoJWT
	}

	accessTTL, err := getDuration(os.Getenv("ACCESS_TTL"), DefaultAccessTTL)
	if err != nil {
		return nil, err
	}

	refreshTTL, err := getDuration(os.Getenv("REFRESH_TTL"), DefaultRefreshTTL)
	if err != nil {
		return nil, err
	}

	config := &Config{
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		Port:         os.Getenv("PORT"),
		JWTSecret:    os.Getenv("JWT_SECRET"),
		CookieSecure: os.Getenv("COOKIE_SECURE") == "true",
		AccessTTL:    accessTTL,
		RefreshTTL:   refreshTTL,
	}

	return config, nil
}

func getDuration(value string, def time.Duration) (time.Duration, error) {
	if value == "" {
		return def, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("value: %v: %w", value, ErrInvalidDuration)
	}

	if duration <= 0 {
		return 0, fmt.Errorf("value: %v: %w", value, ErrNonPositiveDuration)
	}

	return duration, nil
}
