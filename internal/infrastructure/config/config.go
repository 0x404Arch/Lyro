package config

import (
	"errors"
	"os"
	"strings"
	"time"
)

var ErrMissingGeniusToken = errors.New("GENIUS_TOKEN is required")

type Config struct {
	GeniusToken string
	HTTPTimeout time.Duration
}

func Load() (*Config, error) {
	token := strings.TrimSpace(os.Getenv("GENIUS_TOKEN"))

	if token == "" {
		return nil, ErrMissingGeniusToken
	}

	return &Config{
		GeniusToken: token,
		HTTPTimeout: 10 * time.Second,
	}, nil
}
