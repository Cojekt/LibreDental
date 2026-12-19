package services

import (
	"encoding/json"
	"fmt"

	"github.com/zalando/go-keyring"
)

const keyringServiceName = "LibreDental"

const redactedSecret = "********"

// secretConfigKeys are the provider config fields that hold credentials. Their values are never
// returned to the frontend, which gets redactedSecret to show that one is stored. On save, a
// secret the frontend leaves out keeps its stored value; one it sends is stored as sent, so any
// value, "********" included, can be a real credential.
var secretConfigKeys = []string{"api_key", "password", "secret_access_key"}

// SecretsService manages secure storage of external credentials (like API keys)
// using the host OS's native keychain/credential vault.
type SecretsService struct{}

func NewSecretsService() *SecretsService {
	return &SecretsService{}
}

// GetProviderConfig reads a provider's configuration from the OS keychain, with secret fields
// redacted.
func (s *SecretsService) GetProviderConfig(providerName string) (map[string]string, error) {
	key := fmt.Sprintf("provider_config_%s", providerName)

	secretJSON, err := keyring.Get(keyringServiceName, key)
	if err != nil {
		if err == keyring.ErrNotFound {
			return make(map[string]string), nil
		}
		return nil, fmt.Errorf("failed to get secret from keychain: %w", err)
	}

	var config map[string]string
	if err := json.Unmarshal([]byte(secretJSON), &config); err != nil {
		return nil, fmt.Errorf("failed to parse secret config: %w", err)
	}

	for _, k := range secretConfigKeys {
		if config[k] != "" {
			config[k] = redactedSecret
		}
	}

	return config, nil
}

// SetProviderConfig stores a provider's configuration in the OS keychain as JSON; the
// keychain, not this service, protects it at rest. Secret fields left out of config keep
// their stored value; a secret sent with any value, including "" to clear it, replaces the
// stored one.
func (s *SecretsService) SetProviderConfig(providerName string, config map[string]string) error {
	key := fmt.Sprintf("provider_config_%s", providerName)
	if config == nil {
		config = map[string]string{}
	}

	var oldConfig map[string]string
	for _, k := range secretConfigKeys {
		if _, sent := config[k]; sent {
			continue
		}
		if oldConfig == nil {
			var err error
			if oldConfig, err = s.getRawProviderConfig(providerName); err != nil {
				return fmt.Errorf("failed to retrieve existing config to keep %s: %w", k, err)
			}
		}
		if old, ok := oldConfig[k]; ok {
			config[k] = old
		}
	}

	bytes, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal secret config: %w", err)
	}

	// Get existing secret first to restore if needed
	existingSecret, existingErr := keyring.Get(keyringServiceName, key)

	// Delete existing before set to avoid creating duplicate entries on Linux
	_ = keyring.Delete(keyringServiceName, key)

	if err := keyring.Set(keyringServiceName, key, string(bytes)); err != nil {
		if existingErr == nil {
			_ = keyring.Set(keyringServiceName, key, existingSecret)
		}
		return fmt.Errorf("failed to store secret in keychain: %w", err)
	}

	return nil
}

// getRawProviderConfig gets the unredacted config for internal use
func (s *SecretsService) getRawProviderConfig(providerName string) (map[string]string, error) {
	key := fmt.Sprintf("provider_config_%s", providerName)

	secretJSON, err := keyring.Get(keyringServiceName, key)
	if err != nil {
		if err == keyring.ErrNotFound {
			return make(map[string]string), nil
		}
		return nil, err
	}

	var config map[string]string
	if err := json.Unmarshal([]byte(secretJSON), &config); err != nil {
		return nil, err
	}
	return config, nil
}

// DeleteProviderConfig removes a provider's configuration from the keychain.
func (s *SecretsService) DeleteProviderConfig(providerName string) error {
	key := fmt.Sprintf("provider_config_%s", providerName)
	err := keyring.Delete(keyringServiceName, key)
	if err != nil && err != keyring.ErrNotFound {
		return fmt.Errorf("failed to delete secret from keychain: %w", err)
	}
	return nil
}
