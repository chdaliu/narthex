// Package account holds the username/password coupling shared by the CLI,
// the server and the desktop client: the username is stored encrypted with
// a key derived from the session secret, so rotating the secret must
// re-encrypt it in the same step.
package account

import (
	"fmt"

	"narthex/internal/i18n"
	"narthex/internal/secretbox"
	"narthex/internal/store"
)

// ResolveUsername decrypts the stored login username, falling back to the
// default before an account has been saved.
func ResolveUsername(cfg *store.Config) (string, error) {
	if cfg.UsernameEnc == "" {
		return store.DefaultUsername, nil
	}
	name, err := secretbox.Decrypt(cfg.SessionSecret, cfg.UsernameEnc)
	if err != nil {
		return "", fmt.Errorf("%s", i18n.T(i18n.EN, "err.usernameDecrypt"))
	}
	return name, nil
}

// EncryptUsername stores username encrypted with the current session
// secret without rotating it (used by the pre-account config migration).
func EncryptUsername(cfg *store.Config, username string) error {
	enc, err := secretbox.Encrypt(cfg.SessionSecret, username)
	if err != nil {
		return err
	}
	cfg.UsernameEnc = enc
	return nil
}

// RotateSecret replaces the session secret and re-encrypts the username
// with the new key.
func RotateSecret(cfg *store.Config, username string) error {
	cfg.SessionSecret = store.RandomID(32)
	enc, err := secretbox.Encrypt(cfg.SessionSecret, username)
	if err != nil {
		return err
	}
	cfg.UsernameEnc = enc
	return nil
}
