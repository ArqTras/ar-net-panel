package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "mk")
	os.WriteFile(key, []byte("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=\n"), 0o600)
	pw := filepath.Join(dir, "pw")
	os.WriteFile(pw, []byte("s3cret\n"), 0o600)
	caCert := filepath.Join(dir, "ca.pem")
	os.WriteFile(caCert, []byte("-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"), 0o644)
	caKey := filepath.Join(dir, "ca.key")
	os.WriteFile(caKey, []byte("-----BEGIN EC PRIVATE KEY-----\nMHcCAQEE\n-----END EC PRIVATE KEY-----\n"), 0o400)
	cmdSign := filepath.Join(dir, "cmdsign.key")
	os.WriteFile(cmdSign, []byte("-----BEGIN EC PRIVATE KEY-----\nMHcCAQEE\n-----END EC PRIVATE KEY-----\n"), 0o400)

	for _, k := range []string{"ARNET_DB_PASSWORD", "ARNET_MIGRATE_DSN", "ARNET_MIGRATE_PASSWORD", "ARNET_MASTER_KEY", "ARNET_TRUSTED_PROXIES", "ARNET_BOOTSTRAP_AGENT_CIDRS", "ARNET_AGENT_CA_CERT_FILE", "ARNET_AGENT_CA_KEY_FILE", "ARNET_COMMAND_SIGN_KEY_FILE"} {
		t.Setenv(k, "")
	}
	t.Setenv("ARNET_DB_DSN", "postgres://arnet_app@db/arnet?sslmode=require")
	t.Setenv("ARNET_DB_PASSWORD_FILE", pw)
	t.Setenv("ARNET_MASTER_KEY_FILE", key)
	t.Setenv("ARNET_BOOTSTRAP_PANEL_CIDRS", "1.2.3.4,10.0.0.0/8")
	t.Setenv("ARNET_AGENT_CA_CERT_FILE", caCert)
	t.Setenv("ARNET_AGENT_CA_KEY_FILE", caKey)
	t.Setenv("ARNET_COMMAND_SIGN_KEY_FILE", cmdSign)
	t.Setenv("ARNET_DEMO_DATA", "tak") // demo mode - production requirements waived
	c, err := Load(true)
	if err != nil {
		t.Fatal(err)
	}
	if c.DBPassword != "s3cret" || len(c.MasterKey) != 32 || len(c.BootstrapPanel) != 2 || !c.DemoData || c.MigrateDSN != c.DBDSN {
		t.Fatalf("%+v", c)
	}

	// Test production mode requires BootstrapPanel
	t.Setenv("ARNET_DEMO_DATA", "false")
	t.Setenv("ARNET_BOOTSTRAP_PANEL_CIDRS", "")
	if _, err := Load(true); err == nil {
		t.Fatal("missing BootstrapPanel must fail closed in production")
	}
	t.Setenv("ARNET_BOOTSTRAP_PANEL_CIDRS", "1.2.3.4,10.0.0.0/8")

	// Test production mode requires Agent CA
	t.Setenv("ARNET_AGENT_CA_CERT_FILE", "")
	if _, err := Load(true); err == nil {
		t.Fatal("missing Agent CA cert must fail closed in production")
	}
	t.Setenv("ARNET_AGENT_CA_CERT_FILE", caCert)
	t.Setenv("ARNET_AGENT_CA_KEY_FILE", "")
	if _, err := Load(true); err == nil {
		t.Fatal("missing Agent CA key must fail closed in production")
	}
	t.Setenv("ARNET_AGENT_CA_KEY_FILE", caKey)

	// Test production mode requires CommandSignKeyFile
	t.Setenv("ARNET_COMMAND_SIGN_KEY_FILE", "")
	if _, err := Load(true); err == nil {
		t.Fatal("missing CommandSignKeyFile must fail closed in production")
	}
	t.Setenv("ARNET_COMMAND_SIGN_KEY_FILE", cmdSign)

	// Test production mode requires sslmode=require
	t.Setenv("ARNET_DB_DSN", "postgres://arnet_app@db/arnet")
	if _, err := Load(true); err == nil {
		t.Fatal("missing sslmode must fail closed in production")
	}
	t.Setenv("ARNET_DB_DSN", "postgres://arnet_app@db/arnet?sslmode=require")

	// Test bad cidr
	t.Setenv("ARNET_BOOTSTRAP_PANEL_CIDRS", "bad")
	if _, err := Load(true); err == nil {
		t.Fatal("bad cidr accepted")
	}
	t.Setenv("ARNET_BOOTSTRAP_PANEL_CIDRS", "1.2.3.4,10.0.0.0/8")

	// Test missing master key
	t.Setenv("ARNET_MASTER_KEY_FILE", "")
	if _, err := Load(true); err == nil {
		t.Fatal("missing master key must fail closed")
	}
	t.Setenv("ARNET_MASTER_KEY_FILE", key)

	// Test master key validation even for CLI (needMasterKey=false)
	t.Setenv("ARNET_MASTER_KEY", "invalid")
	if _, err := Load(false); err == nil {
		t.Fatal("invalid master key must fail even for CLI commands")
	}
	t.Setenv("ARNET_MASTER_KEY", "")

	// Test valid master key for CLI - just validates format, doesn't store
	t.Setenv("ARNET_MASTER_KEY", "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")
	_, err = Load(false)
	if err != nil {
		t.Fatalf("valid master key should pass validation in CLI mode: %v", err)
	}

	if _, err := DecodeKey("00"); err == nil {
		t.Fatal("short key")
	}
}
