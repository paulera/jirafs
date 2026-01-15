package jira

import (
	"fmt"
	"os"
)

// Config holds the Jira configuration
type Config struct {
	URL      string
	User     string
	APIToken string
}

// LoadConfigFromEnv loads configuration from environment variables
func LoadConfigFromEnv() (*Config, error) {
	url := os.Getenv("JIRA_URL")
	if url == "" {
		return nil, fmt.Errorf("JIRA_URL environment variable not set")
	}

	user := os.Getenv("JIRA_USER")
	if user == "" {
		return nil, fmt.Errorf("JIRA_USER environment variable not set")
	}

	token := os.Getenv("JIRA_API_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("JIRA_API_TOKEN environment variable not set")
	}

	return &Config{
		URL:      url,
		User:     user,
		APIToken: token,
	}, nil
}
