package account_test

import (
	"testing"

	"narthex/internal/account"
	"narthex/internal/store"
)

func TestRotateSecretReencryptsUsername(t *testing.T) {
	cfg := &store.Config{SessionSecret: store.RandomID(32)}
	if err := account.EncryptUsername(cfg, "alice"); err != nil {
		t.Fatal(err)
	}
	if got, err := account.ResolveUsername(cfg); err != nil || got != "alice" {
		t.Fatalf("resolve = %q, %v", got, err)
	}
	old := cfg.SessionSecret
	if err := account.RotateSecret(cfg, "alice"); err != nil {
		t.Fatal(err)
	}
	if cfg.SessionSecret == old {
		t.Fatal("session secret was not rotated")
	}
	if got, err := account.ResolveUsername(cfg); err != nil || got != "alice" {
		t.Fatalf("resolve after rotation = %q, %v", got, err)
	}
}
