package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ThanatosXingYu/TeleNexux/internal/auth"
)

func TestNewHTTPServerAppliesConnectionLimits(t *testing.T) {
	handler := http.NewServeMux()
	server := newHTTPServer("127.0.0.1:9487", handler)
	if server.Addr != "127.0.0.1:9487" || server.Handler != handler {
		t.Fatalf("server address or handler was not applied: %+v", server)
	}
	if server.ReadHeaderTimeout != 5*time.Second ||
		server.ReadTimeout != 30*time.Second ||
		server.WriteTimeout != 45*time.Second ||
		server.IdleTimeout != 2*time.Minute ||
		server.MaxHeaderBytes != 1<<20 {
		t.Fatalf("server connection limits = %+v", server)
	}
}

func TestResetAdministratorPasswordReadsCredentialFile(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	manager, err := auth.NewManager(authPath)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	if err := manager.Setup("admin", "old-password"); err != nil {
		t.Fatalf("Setup() error = %v", err)
	}
	t.Setenv("AUTH_PATH", authPath)

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdin pipe: %v", err)
	}
	oldStdin := os.Stdin
	os.Stdin = reader
	t.Cleanup(func() {
		os.Stdin = oldStdin
		_ = reader.Close()
	})
	if _, err := writer.WriteString("tiny7\n"); err != nil {
		t.Fatalf("write test password: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close test password pipe: %v", err)
	}

	if err := resetAdministratorPassword([]string{"admin"}); err != nil {
		t.Fatalf("resetAdministratorPassword() error = %v", err)
	}
	reloaded, err := auth.NewManager(authPath)
	if err != nil {
		t.Fatalf("reload manager error = %v", err)
	}
	if err := reloaded.Login("admin", "tiny7"); err != nil {
		t.Fatalf("Login() with reset password error = %v", err)
	}
}
