package central

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"

	"gopkg.in/yaml.v3"
)

var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type agentFile struct {
	Agents []agentEntry `yaml:"agents"`
}

type agentEntry struct {
	ID       string `yaml:"id"`
	TokenEnv string `yaml:"token_env"`
}

func LoadAgents(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read agent configuration %q: %w", path, err)
	}

	var configuration agentFile
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&configuration); err != nil {
		return nil, fmt.Errorf("decode agent configuration %q: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("agent configuration %q must contain a single YAML document", path)
		}
		return nil, fmt.Errorf("decode agent configuration %q: %w", path, err)
	}
	if len(configuration.Agents) == 0 {
		return nil, fmt.Errorf("agent configuration %q contains no agents", path)
	}

	agents := make(map[string]string, len(configuration.Agents))
	for _, entry := range configuration.Agents {
		if !validAgentID(entry.ID) {
			return nil, fmt.Errorf("invalid agent id %q", entry.ID)
		}
		if _, exists := agents[entry.ID]; exists {
			return nil, fmt.Errorf("duplicate agent id %q", entry.ID)
		}
		if !envNamePattern.MatchString(entry.TokenEnv) {
			return nil, fmt.Errorf("agent %q has an invalid token_env", entry.ID)
		}
		token := os.Getenv(entry.TokenEnv)
		if len(token) < 32 {
			return nil, fmt.Errorf("environment variable %s must contain a token of at least 32 characters", entry.TokenEnv)
		}
		agents[entry.ID] = token
	}
	return agents, nil
}

func validAgentID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for i, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			(i > 0 && (r == '-' || r == '_')) {
			continue
		}
		return false
	}
	return true
}
