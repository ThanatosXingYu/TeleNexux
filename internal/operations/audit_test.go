package operations

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestSensitiveAuditFiltersBeforeLimit(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	samples := []struct{ id, method, route string }{
		{"config", "PUT", "/api/v1/settings"},
		{"hold", "POST", "/api/v1/retention/legal-holds"},
		{"summary", "GET", "/api/v1/evidence/manifest"},
		{"remove", "POST", "/api/v1/accounts/{id}/chats/{peerType}/{peerID}/messages/delete"},
		{"role", "PATCH", "/api/v1/auth/users/{username}"},
		{"review", "GET", "/api/v1/audit/events"},
		{"routine", "GET", "/api/v1/monitor/notifications"},
	}
	for _, s := range samples {
		if err := service.RecordAudit(ctx, AuditEventInput{RequestID: s.id, Actor: "reader", Role: "viewer", Method: s.method, Route: s.route, StatusCode: 403}); err != nil {
			t.Fatal(err)
		}
	}
	for category, want := range map[string][]string{
		"all": {"review", "role"}, "settings": {"config"}, "audit": {"review"}, "summary": {"summary"},
		"deletion": {"remove"}, "access": {"role"}, "retention": {"hold"},
	} {
		t.Run(category, func(t *testing.T) {
			page, err := service.ListAuditEvents(ctx, AuditFilter{Activity: category, Limit: 2})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range page.Items {
				got = append(got, e.RequestID)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("events = %v, want %v", got, want)
			}
		})
	}
	if _, err := service.ListAuditEvents(ctx, AuditFilter{Activity: "unsupported"}); !errors.Is(err, ErrAuditActivity) {
		t.Fatalf("invalid category error = %v", err)
	}
}

func TestAuditEventsAreRecordedAndAppendOnly(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	input := AuditEventInput{
		RequestID:    "request-1",
		Actor:        "admin",
		Role:         "administrator",
		Method:       "GET",
		Route:        "/api/v1/accounts/{id}/chats",
		ResourceType: "account",
		ResourceID:   "42",
		ClientIP:     "127.0.0.1",
		StatusCode:   200,
	}
	if err := service.RecordAudit(ctx, input); err != nil {
		t.Fatalf("RecordAudit() error = %v", err)
	}
	page, err := service.ListAuditEvents(ctx, AuditFilter{Limit: 10})
	if err != nil {
		t.Fatalf("ListAuditEvents() error = %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("ListAuditEvents() = %+v", page)
	}
	item := page.Items[0]
	if item.RequestID != input.RequestID || item.Actor != "admin" ||
		item.Outcome != "success" || item.ResourceID != "42" {
		t.Fatalf("audit event = %+v", item)
	}
	if !item.OccurredAt.Equal(now) {
		t.Fatalf("OccurredAt = %s, want %s", item.OccurredAt, now)
	}

	if _, err := service.db.ExecContext(
		ctx,
		`UPDATE audit_events SET actor = 'other' WHERE sequence = ?`,
		item.Sequence,
	); err == nil {
		t.Fatal("audit event update unexpectedly succeeded")
	}
	if _, err := service.db.ExecContext(
		ctx,
		`DELETE FROM audit_events WHERE sequence = ?`,
		item.Sequence,
	); err == nil {
		t.Fatal("audit event deletion unexpectedly succeeded")
	}
}

func TestAuditEventRequiresIdentityAndClassifiesDeniedRequests(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	if err := service.RecordAudit(ctx, AuditEventInput{
		RequestID:  "request-denied",
		Actor:      "admin",
		Role:       "administrator",
		Method:     "POST",
		Route:      "/api/v1/accounts",
		StatusCode: 403,
	}); err != nil {
		t.Fatalf("RecordAudit() error = %v", err)
	}
	page, err := service.ListAuditEvents(ctx, AuditFilter{Limit: 10})
	if err != nil {
		t.Fatalf("ListAuditEvents() error = %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Outcome != "denied" {
		t.Fatalf("audit events = %+v", page.Items)
	}
	if err := service.RecordAudit(ctx, AuditEventInput{
		RequestID:  "missing-actor",
		Role:       "administrator",
		Method:     "POST",
		Route:      "/api/v1/accounts",
		StatusCode: 200,
	}); err == nil {
		t.Fatal("RecordAudit() accepted a missing actor")
	}
}

func TestAuditAccountFilterIncludesOnlyOwnedResources(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	for _, row := range []struct{ kind, id string }{
		{"account", "42"}, {"chat", "42/user/123"}, {"account", "420"},
		{"chat", "420/user/123"}, {"chat", "101/user/42"}, {"case", "42"},
	} {
		if err := service.RecordAudit(ctx, AuditEventInput{
			RequestID: row.kind + "-" + row.id, Actor: "reader", Role: "viewer",
			Method: "GET", Route: "/api/v1/test", StatusCode: 200,
			ResourceType: row.kind, ResourceID: row.id,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		kind string
		want []string
	}{
		{"", []string{"42/user/123", "42"}},
		{"chat", []string{"42/user/123"}},
	} {
		page, err := service.ListAuditEvents(ctx, AuditFilter{AccountID: 42, ResourceType: test.kind})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, item := range page.Items {
			got = append(got, item.ResourceID)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("resource type %q returned %v, want %v", test.kind, got, test.want)
		}
	}
}

func TestAuditEventsSupportInvestigationFilters(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	base := time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC)
	inputs := []AuditEventInput{
		{
			RequestID:    "account-read",
			Actor:        "alice",
			Role:         "operator",
			Method:       "GET",
			Route:        "/api/v1/accounts/42",
			ResourceType: "account",
			ResourceID:   "42",
			StatusCode:   200,
		},
		{
			RequestID:    "account-write",
			Actor:        "bob",
			Role:         "operator",
			Method:       "POST",
			Route:        "/api/v1/accounts",
			ResourceType: "account",
			ResourceID:   "43",
			StatusCode:   202,
		},
		{
			RequestID:    "audit-denied",
			Actor:        "carol",
			Role:         "viewer",
			Method:       "GET",
			Route:        "/api/v1/audit/events",
			ResourceType: "api",
			ResourceID:   "",
			StatusCode:   403,
		},
	}
	for index, input := range inputs {
		service.now = func() time.Time { return base.Add(time.Duration(index) * time.Minute) }
		if err := service.RecordAudit(ctx, input); err != nil {
			t.Fatalf("RecordAudit() error = %v", err)
		}
	}
	tests := []struct {
		name   string
		filter AuditFilter
		want   string
	}{
		{
			name: "account and outcome",
			filter: AuditFilter{
				ResourceType: "account",
				Outcome:      "success",
				Method:       "POST",
			},
			want: "account-write",
		},
		{
			name:   "actor and time range",
			filter: AuditFilter{Actor: "carol", OccurredFrom: base.Add(2 * time.Minute)},
			want:   "audit-denied",
		},
		{
			name:   "method",
			filter: AuditFilter{Method: "GET", ResourceID: "42"},
			want:   "account-read",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			page, err := service.ListAuditEvents(ctx, test.filter)
			if err != nil {
				t.Fatalf("ListAuditEvents() error = %v", err)
			}
			if len(page.Items) != 1 || page.Items[0].RequestID != test.want {
				t.Fatalf("audit items = %+v, want %q", page.Items, test.want)
			}
		})
	}
}
