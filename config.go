package main

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Products  []ProductConfig `yaml:"products"`
	Sources   SourcesConfig   `yaml:"sources"`
	Anthropic AnthropicConfig `yaml:"anthropic"`
	Email     EmailConfig     `yaml:"email"`
	Schedule  ScheduleConfig  `yaml:"schedule"`
}

type ProductConfig struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Keywords    []string `yaml:"keywords"`
	Subreddits  []string `yaml:"subreddits"`
}

type SourcesConfig struct {
	Reddit  RedditConfig  `yaml:"reddit"`
	Twitter TwitterConfig `yaml:"twitter"`
}

type RedditConfig struct {
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
}

type TwitterConfig struct {
	BearerToken string `yaml:"bearer_token"`
}

type AnthropicConfig struct {
	APIKey string `yaml:"api_key"`
}

type EmailConfig struct {
	SMTPHost string `yaml:"smtp_host"`
	SMTPPort int    `yaml:"smtp_port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	From     string `yaml:"from"`
	To       string `yaml:"to"`
}

type ScheduleConfig struct {
	Interval string `yaml:"interval"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return &cfg, nil
}

func (c *Config) Validate() error {
	if len(c.Products) == 0 {
		return fmt.Errorf("at least one product is required")
	}
	for i, p := range c.Products {
		if p.Name == "" {
			return fmt.Errorf("product %d: name is required", i)
		}
		if len(p.Keywords) == 0 {
			return fmt.Errorf("product %q: at least one keyword is required", p.Name)
		}
	}
	if c.Anthropic.APIKey == "" {
		return fmt.Errorf("anthropic.api_key is required")
	}
	return nil
}
