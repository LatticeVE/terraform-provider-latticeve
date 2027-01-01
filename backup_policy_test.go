package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestBackupPolicyResourceAndDataSources(t *testing.T) {
	const projectID = "11111111-1111-4111-8111-111111111111"
	const vmID = "22222222-2222-4222-8222-222222222222"
	const targetID = "33333333-3333-4333-8333-333333333333"
	const policyID = "44444444-4444-4444-8444-444444444444"
	const backupID = "55555555-5555-4555-8555-555555555555"

	basePolicies := "/api/v1/projects/" + projectID + "/backup-policies"
	baseBackups := "/api/v1/projects/" + projectID + "/backups"

	var mu sync.Mutex
	var policy map[string]any
	backup := map[string]any{
		"id":               backupID,
		"project_id":       projectID,
		"policy_id":        policyID,
		"backup_target_id": targetID,
		"source_type":      "vm",
		"source_id":        vmID,
		"source_name":      "app-01",
		"name":             "nightly-app-01",
		"object_key":       "backups/" + backupID + ".raw",
		"size_bytes":       1073741824,
		"sha256":           "abc123",
		"state":            "ready",
		"created_at":       "2027-01-01T00:00:00Z",
		"completed_at":     "2027-01-01T00:05:00Z",
		"updated_at":       "2027-01-01T00:05:00Z",
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePolicies:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			mu.Lock()
			enabled := true
			if v, ok := body["enabled"].(bool); ok {
				enabled = v
			}
			retCount := 7
			if v, ok := body["retention_count"].(float64); ok && v > 0 {
				retCount = int(v)
			}
			policy = map[string]any{
				"id":               policyID,
				"project_id":       projectID,
				"name":             body["name"],
				"source_type":      body["source_type"],
				"source_id":        body["source_id"],
				"backup_target_id": body["backup_target_id"],
				"interval_minutes": body["interval_minutes"],
				"retention_count":  retCount,
				"retention_days":   body["retention_days"],
				"quiesce":          body["quiesce"] == true,
				"enabled":          enabled,
				"next_run_at":      "2027-01-02T00:00:00Z",
				"created_at":       "2027-01-01T00:00:00Z",
				"updated_at":       "2027-01-01T00:00:00Z",
			}
			out := policy
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"backup_policy": out})
		case r.Method == http.MethodGet && r.URL.Path == basePolicies:
			mu.Lock()
			items := []any{}
			if policy != nil {
				items = append(items, policy)
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"backup_policies": items})
		case r.Method == http.MethodGet && r.URL.Path == basePolicies+"/"+policyID:
			mu.Lock()
			out := policy
			mu.Unlock()
			if out == nil {
				writeProblem(w, http.StatusNotFound, "not found")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"backup_policy": out})
		case r.Method == http.MethodPatch && r.URL.Path == basePolicies+"/"+policyID:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			mu.Lock()
			for k, v := range body {
				policy[k] = v
			}
			out := policy
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"backup_policy": out})
		case r.Method == http.MethodDelete && r.URL.Path == basePolicies+"/"+policyID:
			mu.Lock()
			policy = nil
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == baseBackups:
			writeJSON(w, http.StatusOK, map[string]any{"backups": []any{backup}})
		default:
			writeProblem(w, http.StatusNotFound, "not found: "+r.Method+" "+r.URL.Path)
		}
	}))
	defer srv.Close()

	client, err := NewClient(ClientConfig{Endpoint: srv.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	res := resourceBackupPolicy()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":       projectID,
		"name":             "nightly-app",
		"source_type":      "vm",
		"source_id":        vmID,
		"backup_target_id": targetID,
		"interval_minutes": 1440,
		"retention_count":  7,
		"retention_days":   30,
		"quiesce":          true,
		"enabled":          true,
	})
	if diags := res.CreateContext(ctx, d, client); diags.HasError() {
		t.Fatalf("CreateContext: %v", diags)
	}
	if d.Id() != policyID || d.Get("retention_count").(int) != 7 || !d.Get("quiesce").(bool) {
		t.Fatalf("unexpected state id=%q retention_count=%v quiesce=%v", d.Id(), d.Get("retention_count"), d.Get("quiesce"))
	}

	// Read
	if diags := res.ReadContext(ctx, d, client); diags.HasError() {
		t.Fatalf("ReadContext: %v", diags)
	}

	// Update (use real InstanceDiff so HasChange detects enabled: true -> false)
	diff, err := res.SimpleDiff(ctx, d.State(), terraform.NewResourceConfigRaw(map[string]any{
		"project_id":       projectID,
		"name":             "hourly-app",
		"source_type":      "vm",
		"source_id":        vmID,
		"backup_target_id": targetID,
		"interval_minutes": 60,
		"retention_count":  24,
		"retention_days":   14,
		"quiesce":          false,
		"enabled":          false,
	}), client)
	if err != nil {
		t.Fatalf("SimpleDiff: %v", err)
	}
	up, diags := res.Apply(ctx, d.State(), diff, client)
	if diags.HasError() {
		t.Fatalf("Apply update: %v", diags)
	}
	if up.Attributes["name"] != "hourly-app" || up.Attributes["interval_minutes"] != "60" || up.Attributes["enabled"] != "false" {
		t.Fatalf("unexpected updated state attrs=%v", up.Attributes)
	}

	// Data source: backup policies
	dsp := dataSourceBackupPolicies()
	ddp := schema.TestResourceDataRaw(t, dsp.Schema, map[string]any{
		"project_id":  projectID,
		"policy_id":   policyID,
		"source_type": "vm",
		"source_id":   vmID,
	})
	if diags := dsp.ReadContext(ctx, ddp, client); diags.HasError() {
		t.Fatalf("backup_policies ReadContext: %v", diags)
	}
	if len(ddp.Get("items").([]any)) != 1 {
		t.Fatalf("expected 1 backup policy, got %d", len(ddp.Get("items").([]any)))
	}

	// Data source: backups
	dsb := dataSourceBackups()
	ddb := schema.TestResourceDataRaw(t, dsb.Schema, map[string]any{
		"project_id":  projectID,
		"backup_id":   backupID,
		"source_type": "vm",
		"source_id":   vmID,
		"state":       "ready",
	})
	if diags := dsb.ReadContext(ctx, ddb, client); diags.HasError() {
		t.Fatalf("backups ReadContext: %v", diags)
	}
	if len(ddb.Get("items").([]any)) != 1 {
		t.Fatalf("expected 1 backup, got %d", len(ddb.Get("items").([]any)))
	}

	// Delete
	if diags := res.DeleteContext(ctx, res.Data(up), client); diags.HasError() {
		t.Fatalf("DeleteContext: %v", diags)
	}
}
