// Package testutil provides real backing services for tests:
// an embedded PostgreSQL (fergusstrange/embedded-postgres) and an in-memory Redis (miniredis).
package testutil

import (
	"fmt"
	"net"
	"os"
	"path/filepath"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
)

// Postgres is a running embedded PostgreSQL instance.
type Postgres struct {
	DSN     string
	db      *embeddedpostgres.EmbeddedPostgres
	tempDir string
}

// StartPostgres starts a throwaway PostgreSQL on a free port. Binaries are downloaded once
// and cached in $EMBEDDED_PG_CACHE (default ~/.embedded-postgres-go). Call Stop when done,
// typically from TestMain.
func StartPostgres() (*Postgres, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	tempDir, err := os.MkdirTemp("", "keyload-pg-*")
	if err != nil {
		return nil, err
	}
	cfg := embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V16).
		Port(uint32(port)).
		Database("keyload_test").
		Username("keyload").
		Password("keyload").
		RuntimePath(filepath.Join(tempDir, "runtime")).
		DataPath(filepath.Join(tempDir, "data")).
		Logger(nil)
	if cache := os.Getenv("EMBEDDED_PG_CACHE"); cache != "" {
		cfg = cfg.CachePath(cache)
	}
	db := embeddedpostgres.NewDatabase(cfg)
	if err := db.Start(); err != nil {
		_ = os.RemoveAll(tempDir)
		return nil, err
	}
	return &Postgres{
		DSN:     fmt.Sprintf("postgres://keyload:keyload@127.0.0.1:%d/keyload_test?sslmode=disable", port),
		db:      db,
		tempDir: tempDir,
	}, nil
}

func (p *Postgres) Stop() error {
	err := p.db.Stop()
	_ = os.RemoveAll(p.tempDir)
	return err
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
