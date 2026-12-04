// Command e2eserver runs a throwaway KeyDispatch for the Playwright tests in e2e/: it starts an
// embedded PostgreSQL (fresh database every run), then the built binary with test-only secrets
// and the initial admin, and stops both on SIGINT / SIGTERM. Redis is not used (in-process
// fallbacks). Started by e2e/playwright.config.ts; see README「端到端测试」.
//
//	go run ./tools/e2eserver -bin ./keydispatch -addr 127.0.0.1:3399
package main

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/touwaeriol/newapi-keyload/testutil"
)

func randomSecret() string {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		log.Fatal(err)
	}
	return hex.EncodeToString(buf)
}

func main() {
	bin := flag.String("bin", "./keydispatch", "KeyDispatch binary built with the frontend (make build)")
	addr := flag.String("addr", "127.0.0.1:3399", "listen address (only the port is used)")
	adminUser := flag.String("admin-username", "admin", "initial admin username")
	adminPassword := flag.String("admin-password", "e2e-admin-password", "initial admin password (test only)")
	flag.Parse()

	_, port, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("invalid -addr: %v", err)
	}
	if _, err := os.Stat(*bin); err != nil {
		log.Fatalf("binary %s not found: run `make build` first (%v)", *bin, err)
	}

	pg, err := testutil.StartPostgres()
	if err != nil {
		log.Fatalf("start embedded postgres: %v", err)
	}
	defer func() { _ = pg.Stop() }()

	cmd := exec.Command(*bin)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(),
		"PORT="+port,
		"GIN_MODE=release",
		"SQL_DSN="+pg.DSN,
		"REDIS_CONN_STRING=",
		"SESSION_SECRET="+randomSecret(),
		"CRYPTO_SECRET="+randomSecret(),
		"SESSION_COOKIE_SECURE=false",
		"SYNC_ENABLED=false",
		"INITIAL_ADMIN_USERNAME="+*adminUser,
		"INITIAL_ADMIN_PASSWORD="+*adminPassword,
	)
	if err := cmd.Start(); err != nil {
		log.Fatalf("start %s: %v", *bin, err)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-stop:
		_ = cmd.Process.Signal(syscall.SIGTERM)
		<-done
	case err := <-done:
		_ = pg.Stop()
		log.Fatalf("keydispatch exited: %v", err)
	}
}
