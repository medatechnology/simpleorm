package postgres

import (
	"strings"
	"testing"
)

func TestDSNRoundTripPreservesConnectionFields(t *testing.T) {
	for _, password := range []string{"", "space secret", `quote'and\slash`, "dsn-injection dbname=wrong"} {
		cfg := NewConfig("/tmp/socket path", 5432, "testuser", password, "target database")
		cfg.ExtraParams["sslrootcert"] = "/tmp/cert path.pem"
		dsn, err := cfg.ToSimpleDSN()
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := ParseDSN(dsn)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Password != password || parsed.DBName != cfg.DBName || parsed.Host != cfg.Host || parsed.ExtraParams["sslrootcert"] != cfg.ExtraParams["sslrootcert"] {
			t.Fatal("DSN changed connection fields")
		}
	}
	cfg, err := ParseDSN("postgres://user:pass@[::1]:5433/db?sslmode=require&sslrootcert=%2Ftmp%2Fcert.pem")
	if err != nil || cfg.Host != "::1" || cfg.Port != 5433 || cfg.ExtraParams["sslrootcert"] != "/tmp/cert.pem" {
		t.Fatalf("URL lost connection parameters: %v", err)
	}
}

func TestDSNRejectsMalformedParametersWithoutEchoingSecrets(t *testing.T) {
	for _, dsn := range []string{
		"user=u dbname=d port=secret",
		"user=u dbname=d port=0",
		"user=u dbname=d connect_timeout=secret",
		"user=u dbname=d password='secret",
		"user=u dbname=d password='secret'garbage",
		"user=u dbname=d secret",
	} {
		_, err := ParseDSN(dsn)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid DSN accepted or echoed")
		}
	}
}
