package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestBackupTargetResourceAndDataSource(t *testing.T) {
	const targetID = "55555555-5555-4555-8555-555555555555"

	var mu sync.Mutex
	var target map[string]any
	var storedSecret string
	var storedCA string
	var createBody map[string]any
	var patchBodies []map[string]any

	canonicalize := func(body map[string]any, obj map[string]any) {
		if v, ok := body["name"].(string); ok {
			obj["name"] = strings.TrimSpace(v)
		}
		if v, ok := body["description"].(string); ok {
			obj["description"] = strings.TrimSpace(v)
		}
		if v, ok := body["s3_endpoint"].(string); ok {
			obj["s3_endpoint"] = strings.TrimRight(strings.TrimSpace(v), "/")
		}
		if v, ok := body["s3_prefix"].(string); ok {
			obj["s3_prefix"] = strings.Trim(strings.TrimSpace(v), "/")
		}
		if v, ok := body["s3_region"].(string); ok {
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				obj["s3_region"] = trimmed
			}
		}
		if _, ok := obj["s3_region"]; !ok && toString(obj["kind"]) == "s3" {
			obj["s3_region"] = "us-east-1"
		}
		if v, ok := body["nfs_export_path"].(string); ok && strings.TrimSpace(v) != "" {
			obj["nfs_export_path"] = "/" + strings.TrimPrefix(strings.TrimSpace(v), "/")
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/backup-targets":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			mu.Lock()
			createBody = body
			if s, ok := body["s3_secret_access_key"].(string); ok {
				storedSecret = s
			}
			if ca, ok := body["s3_ca_cert_pem"].(string); ok {
				storedCA = ca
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
				"has_ca_cert":             storedCA != "",
				"nfs_server":              body["nfs_server"],
				"nfs_export_path":         body["nfs_export_path"],
				"created_at":              "2027-01-01T00:00:00Z",
				"updated_at":              "2027-01-01T00:00:00Z",
			}
			canonicalize(body, target)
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
			patchBodies = append(patchBodies, body)
			for k, v := range body {
				switch k {
				case "s3_secret_access_key":
					if s, ok := v.(string); ok && s != "" {
						storedSecret = s
						target["has_secret_key"] = true
					}
					continue
				case "s3_ca_cert_pem":
					if s, ok := v.(string); ok {
						storedCA = s
					}
					target["has_ca_cert"] = strings.TrimSpace(storedCA) != ""
					continue
				}
				target[k] = v
			}
			canonicalize(body, target)
			out := target
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"backup_target": out})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/backup-targets/"+targetID:
			mu.Lock()
			target = nil
			storedSecret = ""
			storedCA = ""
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
		"name":                 "  minio-main  ",
		"description":          "  primary backup target  ",
		"kind":                 "s3",
		"is_default":           true,
		"s3_endpoint":          "https://minio.lab.internal:9000///",
		"s3_bucket":            "latticeve-backups",
		"s3_prefix":            " /lab/ ",
		"s3_access_key_id":     "minio",
		"s3_secret_access_key": "top-secret",
		"s3_ca_cert_pem":       "-----BEGIN CERTIFICATE-----\nTESTCA\n-----END CERTIFICATE-----\n",
	})
	if diags := res.CreateContext(ctx, d, client); diags.HasError() {
		t.Fatalf("CreateContext: %v", diags)
	}
	if d.Id() != targetID || !d.Get("has_secret_key").(bool) || !d.Get("has_ca_cert").(bool) || storedSecret != "top-secret" {
		t.Fatalf("unexpected state id=%q has_secret_key=%v has_ca_cert=%v storedSecret=%q", d.Id(), d.Get("has_secret_key"), d.Get("has_ca_cert"), storedSecret)
	}
	if d.Get("name").(string) != "minio-main" || d.Get("description").(string) != "primary backup target" ||
		d.Get("s3_endpoint").(string) != "https://minio.lab.internal:9000" || d.Get("s3_prefix").(string) != "lab" {
		t.Fatalf("unexpected canonical state name=%q description=%q endpoint=%q prefix=%q",
			d.Get("name"), d.Get("description"), d.Get("s3_endpoint"), d.Get("s3_prefix"))
	}
	mu.Lock()
	if createBody["s3_endpoint"] != "https://minio.lab.internal:9000" || createBody["s3_prefix"] != "lab" ||
		createBody["name"] != "minio-main" || createBody["description"] != "primary backup target" {
		t.Fatalf("create payload was not normalized: %#v", createBody)
	}
	mu.Unlock()

	// Update name without secret/CA cert -> both preserved and omitted from PATCH.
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
	if up.Get("name").(string) != "minio-primary" || storedSecret != "top-secret" || storedCA == "" {
		t.Fatalf("update name=%q storedSecret=%q storedCA=%q", up.Get("name"), storedSecret, storedCA)
	}
	mu.Lock()
	if len(patchBodies) != 1 {
		t.Fatalf("expected 1 patch, got %d", len(patchBodies))
	}
	if _, ok := patchBodies[0]["s3_ca_cert_pem"]; ok {
		t.Fatalf("omitted CA cert was sent on update: %#v", patchBodies[0])
	}
	if _, ok := patchBodies[0]["s3_secret_access_key"]; ok {
		t.Fatalf("omitted secret was sent on update: %#v", patchBodies[0])
	}
	mu.Unlock()

	// Explicit CA cert update is forwarded.
	updatedCA := "-----BEGIN CERTIFICATE-----\nROTATEDCA\n-----END CERTIFICATE-----\n"
	up2 := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"name":             "minio-primary",
		"kind":             "s3",
		"is_default":       true,
		"s3_endpoint":      "https://minio.lab.internal:9000",
		"s3_bucket":        "latticeve-backups",
		"s3_prefix":        "lab",
		"s3_access_key_id": "minio",
		"s3_ca_cert_pem":   updatedCA,
	})
	up2.SetId(targetID)
	if diags := res.UpdateContext(ctx, up2, client); diags.HasError() {
		t.Fatalf("UpdateContext with CA cert: %v", diags)
	}
	mu.Lock()
	if len(patchBodies) != 2 || patchBodies[1]["s3_ca_cert_pem"] != updatedCA {
		t.Fatalf("CA cert update payload = %#v", patchBodies)
	}
	mu.Unlock()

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
