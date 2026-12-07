package quebecrequests_test

import (
	"context"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/jeffersongoncalves/laravel-go-privacy"
	"github.com/jeffersongoncalves/laravel-go-quebec"
	"github.com/jeffersongoncalves/laravel-go-quebec-requests"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func newApp(t *testing.T, env map[string]string) (*laraveltest.Client, context.Context, *quebecrequests.Package) {
	t.Helper()
	vars := map[string]string{
		"APP_KEY":         "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"QUEBEC_HASH_KEY": "quebec-secret",
		"DATABASE_URL":    "sqlite::memory:",
	}
	for k, v := range env {
		vars[k] = v
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{
			quebec.New(func(cfg *privacy.Config) {
				cfg.Models = []privacy.Model{
					{Name: "User", Table: "users", Fields: []privacy.Field{{Column: "email", Anonymize: privacy.Mask}}},
					{Name: "Order", Table: "orders", Fields: []privacy.Field{{Column: "address"}}},
				}
			}),
			quebecrequests.New(func(cfg *quebecrequests.Config) {
				cfg.Related = []quebecrequests.Related{{Model: "Order", Column: "user_id"}}
			}),
		},
	}, laraveltest.Env(vars), laraveltest.RefreshDatabase, laraveltest.FakeDisk())
	ctx := client.Context()
	return client, ctx, quebecrequests.From(ctx)
}

func seed(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, err := range []error{
		schema.Create(ctx, "users", func(t *schema.Blueprint) { t.ID(); t.String("email").Nullable() }),
		schema.Create(ctx, "orders", func(t *schema.Blueprint) {
			t.ID()
			t.BigInteger("user_id")
			t.String("address").Nullable()
		}),
		db.Table("users").Insert(ctx, db.Values{"email": "ana@example.com"}),
		db.Table("orders").Insert(ctx, db.Values{"user_id": 1, "address": "Rue A, 1"}),
		db.Table("orders").Insert(ctx, db.Values{"user_id": 1, "address": "Rue B, 2"}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestAccessExportsAndDeletionErases(t *testing.T) {
	client, ctx, requests := newApp(t, nil)
	seed(t, ctx)
	ana := privacy.NewSubject("User", 1)

	data := must(requests.Export(ctx, ana))
	if data["User"][0]["email"] != "ana@example.com" || len(data["Order"]) != 2 {
		t.Fatalf("export = %v", data)
	}

	access := must(requests.Open(ctx, quebecrequests.Access, nil, quebecrequests.Requester{}))
	if d := time.Until(access.DueAt); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Errorf("due in %v: 30 days (s. 32)", d)
	}
	if requests.Fulfil(ctx, &access, "") == nil {
		t.Error("not verified yet")
	}
	if err := requests.Verify(ctx, &access, &ana); err != nil {
		t.Fatal(err)
	}
	if err := requests.Fulfil(ctx, &access, "Sent by email"); err != nil {
		t.Fatal(err)
	}
	if access.Status != quebecrequests.Completed || access.ExportPath == nil || *access.ExportPath != "quebec/requests/request-1.json" {
		t.Errorf("access = %+v", access)
	}
	file := must(client.Disk("local").Get(ctx, *access.ExportPath))
	if !strings.Contains(string(file), "Rue B, 2") {
		t.Errorf("file = %s", file)
	}
	if requests.Fulfil(ctx, &access, "") == nil {
		t.Error("already closed")
	}

	deletion := must(requests.Open(ctx, quebecrequests.Deletion, &ana, quebecrequests.Requester{}))
	if err := requests.Verify(ctx, &deletion, nil); err != nil {
		t.Fatal(err)
	}
	if err := requests.Fulfil(ctx, &deletion, ""); err != nil {
		t.Fatal(err)
	}
	data = must(requests.Export(ctx, ana))
	if data["User"][0]["email"] != "a**************" || data["Order"][0]["address"] != nil {
		t.Errorf("erased = %v", data)
	}
}

func TestManualRequestsAndOverdue(t *testing.T) {
	client, ctx, requests := newApp(t, map[string]string{"QUEBEC_REQUESTS_DEADLINE_DAYS": "0"})
	deindex := must(requests.Open(ctx, quebecrequests.Deindexation, nil, quebecrequests.Requester{
		Name: "Ana", Email: "ana@example.com", Details: "Please de-index my old profile."}))
	if err := requests.Verify(ctx, &deindex, &privacy.Subject{Kind: "User", ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if requests.Fulfil(ctx, &deindex, "") == nil {
		t.Error("answered by hand")
	}
	client.Travel(time.Minute)
	if n := len(must(quebecrequests.Overdue(ctx))); n != 1 {
		t.Errorf("overdue = %d: deadline of 0 days", n)
	}
	client.Command("quebec:requests-overdue").AssertSuccessful().AssertErrorOutputContains("1 overdue")
	if requests.Extend(ctx, &deindex, "Too many links") == nil {
		t.Error("no extension in the private sector act")
	}
	if err := requests.Complete(ctx, &deindex, "Link de-indexed."); err != nil {
		t.Fatal(err)
	}
	if n := len(must(quebecrequests.Overdue(ctx))); n != 0 {
		t.Errorf("overdue after complete = %d", n)
	}

	rectification := must(requests.Open(ctx, quebecrequests.Rectification, nil, quebecrequests.Requester{}))
	if err := requests.Reject(ctx, &rectification, "Identity not confirmed"); err != nil {
		t.Fatal(err)
	}
	if rectification.Status != quebecrequests.Rejected || requests.Complete(ctx, &rectification, "") == nil {
		t.Errorf("rejected = %+v", rectification)
	}
}

func TestExtendOnceWhenConfigured(t *testing.T) {
	_, ctx, requests := newApp(t, map[string]string{"QUEBEC_REQUESTS_EXTENSION_DAYS": "15"})
	r := must(requests.Open(ctx, quebecrequests.Access, nil, quebecrequests.Requester{}))
	due := r.DueAt
	if err := requests.Extend(ctx, &r, "Large export"); err != nil {
		t.Fatal(err)
	}
	if r.ExtendedAt == nil || r.ExtensionReason == nil || *r.ExtensionReason != "Large export" || !r.DueAt.Equal(due.AddDate(0, 0, 15)) {
		t.Errorf("extended = %+v", r)
	}
	if requests.Extend(ctx, &r, "Again") == nil {
		t.Error("only once")
	}
}
