package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestBackupTargetResourceAndDataSource(t *testing.T) {
	const targetID = "55555555-5555-4555-8555-555555555555"

	var mu sync.Mutex
	var target map[string]any
	var storedSecret string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/backup-targets":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			mu.Lock()
			if s, ok := body["s3_secret_access_key"].(string); ok {
				storedSecret = s
			}
			target = map[string]any{
				"id":                      targetID,
				"name":                    body["name"],
				"description":             body["description"],
				"kind":                    body["kind"],
				"enabled":                 true,
				"is_default":              body["is_default"] == true,
				"s3_endpoint":             body["s3_endpoint"],
				"s3_region":               "us-east-1",
				"s3_bucket":               body["s3_bucket"],
				"s3_prefix":               body["s3_prefix"],
				"s3_access_key_id":        body["s3_access_key_id"],
				"has_secret_key":          storedSecret != "",
				"s3_force_path_style":     true,
				"s3_insecure_skip_verify": false,
				"has_ca_cert":             false,
				"nfs_server":              body["nfs_server"],
				"nfs_export_path":         body["nfs_export_path"],
				"created_at":              "2027-01-01T00:00:00Z",
				"updated_at":              "2027-01-01T00:00:00Z",
			}
			out := target
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"backup_target": out})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/backup-targets/"+targetID:
			mu.Lock()
			out := target
			mu.Unlock()
			if out == nil {
				writeProblem(w, http.StatusNotFound, "not found")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"backup_target": out})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/backup-targets":
			mu.Lock()
			items := []any{}
			if target != nil {
				items = append(items, target)
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"backup_targets": items})
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/backup-targets/"+targetID:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			mu.Lock()
			for k, v := range body {
				if k == "s3_secret_access_key" {
					if s, ok := v.(string); ok && s != "" {
						storedSecret = s
						target["has_secret_key"] = true
					}
					continue
				}
				target[k] = v
			}
			out := target
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"backup_target": out})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/backup-targets/"+targetID:
			mu.Lock()
			target = nil
			storedSecret = ""
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			writeProblem(w, http.StatusNotFound, "not found")
		}
	}))
	defer srv.Close()

	client, err := NewClient(ClientConfig{Endpoint: srv.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	res := resourceBackupTarget()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"name":                 "minio-main",
		"kind":                 "s3",
		"is_default":           true,
		"s3_endpoint":          "https://minio.lab.internal:9000",
		"s3_bucket":            "latticeve-backups",
		"s3_prefix":            "lab",
		"s3_access_key_id":     "minio",
		"s3_secret_access_key": "top-secret",
	})
	if diags := res.CreateContext(ctx, d, client); diags.HasError() {
		t.Fatalf("CreateContext: %v", diags)
	}
	if d.Id() != targetID || !d.Get("has_secret_key").(bool) || storedSecret != "top-secret" {
		t.Fatalf("unexpected state id=%q has_secret_key=%v storedSecret=%q", d.Id(), d.Get("has_secret_key"), storedSecret)
	}

	// Update name without secret -> preserves storedSecret.
	up := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"name":             "minio-primary",
		"kind":             "s3",
		"is_default":       true,
		"s3_endpoint":      "https://minio.lab.internal:9000",
		"s3_bucket":        "latticeve-backups",
		"s3_prefix":        "lab",
		"s3_access_key_id": "minio",
	})
	up.SetId(targetID)
	if diags := res.UpdateContext(ctx, up, client); diags.HasError() {
		t.Fatalf("UpdateContext: %v", diags)
	}
	if up.Get("name").(string) != "minio-primary" || storedSecret != "top-secret" {
		t.Fatalf("update name=%q storedSecret=%q", up.Get("name"), storedSecret)
	}

	ds := dataSourceBackupTargets()
	dd := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{
		"target_id": targetID,
	})
	if diags := ds.ReadContext(ctx, dd, client); diags.HasError() {
		t.Fatalf("data source ReadContext: %v", diags)
	}
	if len(dd.Get("items").([]any)) != 1 {
		t.Fatalf("expected 1 backup target, got %d", len(dd.Get("items").([]any)))
	}

	if diags := res.DeleteContext(ctx, up, client); diags.HasError() {
		t.Fatalf("DeleteContext: %v", diags)
	}
}
