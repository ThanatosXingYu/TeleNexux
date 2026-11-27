package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ThanatosXingYu/TeleNexux/internal/auth"
	"github.com/ThanatosXingYu/TeleNexux/internal/operations"
	"github.com/ThanatosXingYu/TeleNexux/internal/web"
)

func TestNotificationSilenceRequiresMonitorOperate(t *testing.T) {
	ctx := context.Background()
	store, err := operations.Open(ctx, filepath.Join(t.TempDir(), "silence.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	manager, err := auth.NewTestManager("silence-owner", "test")
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := web.New()
	if err != nil {
		t.Fatal(err)
	}
	handler := New(nil, nil, nil, nil, manager, renderer.Handler(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil, store, nil).Handler()
	const path = "/api/v1/monitor/notifications/silence"
	for _, role := range []string{auth.RoleViewer, auth.RoleOperator, auth.RoleAdministrator} {
		t.Run(role, func(t *testing.T) {
			if _, err := manager.CreateUser(role, "test", role); err != nil {
				t.Fatal(err)
			}
			token, session, err := manager.CreateUserSession(role, role)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(authenticatedTestHandler{next: handler, token: token, csrf: session.CSRF})
			defer server.Close()
			for _, tc := range []struct {
				method, body string
				status       int
			}{
				{http.MethodPut, `{"minutes":0}`, 422},
				{http.MethodPut, `{"minutes":15}`, 200},
				{http.MethodDelete, "", 200},
			} {
				req, err := http.NewRequest(tc.method, server.URL+path, strings.NewReader(tc.body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/json")
				resp, err := server.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				if err := resp.Body.Close(); err != nil {
					t.Fatal(err)
				}
				want := tc.status
				if role == auth.RoleViewer {
					want = 403
				}
				if resp.StatusCode != want {
					t.Fatalf("%s = %d want %d", tc.method, resp.StatusCode, want)
				}
			}
			events, err := store.ListAuditEvents(ctx, operations.AuditFilter{Actor: role, ResourceType: "notification_silence"})
			if err != nil || len(events.Items) != 3 {
				t.Fatalf("silence audit count = %d, %v", len(events.Items), err)
			}
		})
	}
}
