// Secrets storage stub - platform-specific implementations provide real implementations.
// This file provides the cross-platform interface.
package config

import "errors"

// SecretKey is the name used to store the API token.
const SecretKey = "vibegateway_api_token"

// ErrSecretNotFound is returned when no secret is stored.
var ErrSecretNotFound = errors.New("secret not found")

// SecretStore abstracts credential storage.
type SecretStore interface {
	// GetSecret retrieves the API token.
	GetSecret(key string) (string, error)
	// SetSecret stores the API token securely.
	SetSecret(key, value string) error
	// DeleteSecret removes the stored secret.
	DeleteSecret(key string) error
}
