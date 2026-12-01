package api_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/soerenschneider/barnacle/internal/audit"
	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/web"
	"github.com/soerenschneider/barnacle/pkg/api"
)

// TestClient runs the generated client against the server, behind a base path like a reverse proxy would.
func TestClient(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{AuditDir: root, LootDir: filepath.Join(root, "loot")}

	a := audit.NewSimpleAudit()
	a.Timestamp = time.Date(2026, 11, 28, 20, 15, 0, 0, time.UTC)
	a.AddFilesMoved(audit.FileMove{From: "/loot/a.mkv", To: "/movies/A (2024)/A.mkv"})
	if err := a.WriteToFile(filepath.Join(root, "audit_20261128_201500.json")); err != nil {
		t.Fatal(err)
	}

	srv, err := web.New(cfg, web.Options{BasePath: "/barnacle", ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	c, err := api.NewClientWithResponses(ts.URL+"/barnacle", api.WithHTTPClient(ts.Client()))
	if err != nil {
		t.Fatal(err)
	}

	health, err := c.GetHealthWithResponse(t.Context())
	if err != nil || health.JSON200 == nil || health.JSON200.Status != api.HealthStatusOk || !health.JSON200.ReadOnly {
		t.Fatalf("health: %v %s", err, body(health))
	}

	year := int32(2026)
	audits, err := c.ListAuditsWithResponse(t.Context(), &api.ListAuditsParams{Year: &year})
	if err != nil || audits.StatusCode() != http.StatusOK || audits.JSON200 == nil {
		t.Fatalf("list: %v %s", err, body(audits))
	}
	got := audits.JSON200
	if got.Total != 1 || len(got.Items) != 1 || got.Items[0].Id != "20261128_201500" ||
		len(got.Items[0].FilesMoved) != 1 || got.Items[0].FilesMoved[0].To != "/movies/A (2024)/A.mkv" {
		t.Errorf("unexpected audits: %+v", got)
	}

	op, err := c.GetOperationWithResponse(t.Context(), "20261128_201500", api.OperationKindMoved, 0)
	if err != nil || op.JSON200 == nil || *op.JSON200.To != "/movies/A (2024)/A.mkv" || len(op.JSON200.Actions) != 0 {
		t.Errorf("operation: %v %s", err, body(op))
	}
	restore, err := c.RestoreWithResponse(t.Context(), "20261128_201500", api.OperationKindMoved, 0)
	if err != nil || restore.JSON403 == nil {
		t.Errorf("restore on a read-only server: %v %s", err, body(restore))
	}

	month := int32(11)
	bad, err := c.ListAuditsWithResponse(t.Context(), &api.ListAuditsParams{Month: &month})
	if err != nil || bad.StatusCode() != http.StatusBadRequest || bad.JSON400 == nil || bad.JSON400.Error == "" {
		t.Errorf("month without year: %v %s", err, body(bad))
	}
}

func body(r interface{ Status() string }) string {
	if r == nil {
		return "<nil>"
	}
	return r.Status()
}
