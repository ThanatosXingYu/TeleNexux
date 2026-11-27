package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ThanatosXingYu/TeleNexux/internal/auth"
	"github.com/ThanatosXingYu/TeleNexux/internal/operations"
	"github.com/ThanatosXingYu/TeleNexux/internal/web"
)

func TestCaseSnapshotReadAndWriteRoutes(t *testing.T) {
	ctx := context.Background()
	service, err := operations.Open(ctx, filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	})
	c, err := service.CreateCase(ctx, operations.CaseCreateInput{Title: "Review", Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.IngestBatch(ctx, operations.IngestBatchInput{BatchID: "src", AccountID: 1, PeerType: "user", PeerID: 2, Source: "test", Complete: true, Messages: []operations.MessageRecord{
		{AccountID: 1, PeerType: "user", PeerID: 2, MessageID: 7, Text: "fixture text not for the source-chain response", SentAt: time.Now().UTC()},
	}})
	if err != nil {
		t.Fatal(err)
	}
	events, err := service.ListEvidenceEvents(ctx, 1, "user", 2, 7, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("source fixture: %v", err)
	}
	manager, adminToken, csrf := isolatedTestAuthentication(t)
	if _, err := manager.CreateUser("capture-reader", "read-only-test", auth.RoleViewer); err != nil {
		t.Fatal(err)
	}
	viewerToken, viewer, err := manager.CreateUserSession("capture-reader", auth.RoleViewer)
	if err != nil {
		t.Fatal(err)
	}
	site, err := web.New()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(&fakeAccountService{}, nil, nil, nil, manager, site.Handler(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil, service, nil).Handler())
	t.Cleanup(server.Close)
	input := fmt.Sprintf(`{"kind":"report","days":7,"expected_version":%d}`, c.Version)
	snapshots := fmt.Sprintf("/api/v1/cases/%d/snapshots", c.ID)
	sourceChain := "/api/v1/cases/source-chain?kind=evidence&id=" + url.QueryEscape(events[0].EventID)
	for _, test := range []struct {
		name, method, path, token, csrf, body string
		status                                int
	}{
		{"anonymous source", "GET", sourceChain, "", "", "", http.StatusUnauthorized},
		{"viewer source", "GET", sourceChain, viewerToken, viewer.CSRF, "", http.StatusOK},
		{"viewer save", "POST", snapshots, viewerToken, viewer.CSRF, input, http.StatusForbidden},
		{"missing csrf", "POST", snapshots, adminToken, "", input, http.StatusForbidden},
		{"reject client-supplied report", "POST", snapshots, adminToken, csrf, `{"kind":"report","report":{"total":100}}`, http.StatusBadRequest},
		{"save authoritative report", "POST", snapshots, adminToken, csrf, input, http.StatusCreated},
		{"prevent replay", "POST", snapshots, adminToken, csrf, input, http.StatusConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			req, err := http.NewRequest(test.method, server.URL+test.path, strings.NewReader(test.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			if test.token != "" {
				req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: test.token})
			}
			req.Header.Set(auth.CSRFHeader, test.csrf)
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil || resp.StatusCode != test.status {
				t.Fatalf("status %d: %s, error %v", resp.StatusCode, body, err)
			}
			if test.status == http.StatusOK {
				var chain operations.CaseSourceChain
				if err := json.Unmarshal(body, &chain); err != nil || chain.Evidence.EventID != events[0].EventID || chain.Batch.ID != "src" || strings.Contains(string(body), "fixture text") {
					t.Fatalf("unexpected source response: %v", err)
				}
			}
		})
	}
}
