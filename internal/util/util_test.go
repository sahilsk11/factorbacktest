package util

import (
	"os"
	"strings"
	"testing"
)

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("dataJockey", "data-jockey")
	t.Setenv("gpt", "gpt")
	t.Setenv("apiKey", "alpaca-key")
	t.Setenv("apiSecret", "alpaca-secret")
	t.Setenv("endpoint", "alpaca-endpoint")
}

func TestRuntimeConnectionStr(t *testing.T) {
	t.Setenv("PGCONNECT_TIMEOUT", "")
	if err := os.Unsetenv("PGCONNECT_TIMEOUT"); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		db   DbSecrets
		want string
	}{
		{
			name: "Neon URL",
			db:   DbSecrets{URL: "postgresql://user:pass@db.example.com/app?sslmode=require&channel_binding=require"},
			want: "postgresql://user:pass@db.example.com/app?connect_timeout=3&sslmode=require",
		},
		{
			name: "explicit URL timeout",
			db:   DbSecrets{URL: "postgres://db.example.com/app?connect_timeout=8"},
			want: "postgres://db.example.com/app?connect_timeout=8",
		},
		{
			name: "split fields",
			db:   DbSecrets{Host: "localhost", Port: "5432", User: "u", Password: "p", Database: "app"},
			want: "connect_timeout=3 host=localhost port=5432 user=u password=p dbname=app sslmode=disable",
		},
		{
			name: "explicit keyword timeout",
			db:   DbSecrets{URL: "host=localhost connect_timeout=8"},
			want: "connect_timeout=3 host=localhost connect_timeout=8",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.db.RuntimeConnectionStr(); got != tc.want {
				t.Fatalf("RuntimeConnectionStr() = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("explicit environment timeout", func(t *testing.T) {
		t.Setenv("PGCONNECT_TIMEOUT", "5")
		db := DbSecrets{URL: "postgres://db.example.com/app"}
		if got := db.RuntimeConnectionStr(); got != db.URL {
			t.Fatalf("RuntimeConnectionStr() = %q, want %q", got, db.URL)
		}
	})
}

func TestLoadSecretsFromEnvPrefersDatabaseURL(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("DATABASE_URL", "postgresql://user:pass@ep-test.us-east-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require")

	secrets, err := loadSecretsFromEnv()
	if err != nil {
		t.Fatalf("loadSecretsFromEnv() error = %v", err)
	}

	connStr := secrets.Db.ToConnectionStr()
	if !strings.Contains(connStr, "ep-test.us-east-1.aws.neon.tech") {
		t.Fatalf("connection string did not use DATABASE_URL: %q", connStr)
	}
	if strings.Contains(connStr, "channel_binding") {
		t.Fatalf("connection string still contains channel_binding: %q", connStr)
	}
	if !strings.Contains(connStr, "sslmode=require") {
		t.Fatalf("connection string should preserve sslmode=require: %q", connStr)
	}
}

func TestLoadSecretsFromEnvFallsBackToSplitDBFields(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("host", "db.example.com")
	t.Setenv("port", "5432")
	t.Setenv("user", "db-user")
	t.Setenv("password", "db-pass")
	t.Setenv("database", "app-db")
	t.Setenv("enableSsl", "false")

	secrets, err := loadSecretsFromEnv()
	if err != nil {
		t.Fatalf("loadSecretsFromEnv() error = %v", err)
	}

	want := "host=db.example.com port=5432 user=db-user password=db-pass dbname=app-db sslmode=disable"
	if got := secrets.Db.ToConnectionStr(); got != want {
		t.Fatalf("ToConnectionStr() = %q, want %q", got, want)
	}
}

func TestMigrationConnectionStrPrefersMigrateDatabaseURL(t *testing.T) {
	t.Setenv("MIGRATE_DATABASE_URL", "postgresql://migrator:pass@ep-migrate.us-east-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require")

	secrets := Secrets{
		Db: DbSecrets{
			URL: "postgresql://app:pass@ep-app.us-east-1.aws.neon.tech/neondb?sslmode=require",
		},
	}

	connStr := MigrationConnectionStr(secrets)
	if !strings.Contains(connStr, "ep-migrate.us-east-1.aws.neon.tech") {
		t.Fatalf("MigrationConnectionStr() did not use MIGRATE_DATABASE_URL: %q", connStr)
	}
	if strings.Contains(connStr, "channel_binding") {
		t.Fatalf("migration connection string still contains channel_binding: %q", connStr)
	}
}
