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

func TestVPCDNSRecordResourceAndDataSource(t *testing.T) {
	const (
		projectID = "11111111-1111-4111-8111-111111111111"
		vpcID     = "22222222-2222-4222-8222-222222222222"
		recID     = "33333333-3333-4333-8333-333333333333"
		vmID      = "44444444-4444-4444-8444-444444444444"
	)

	var mu sync.Mutex
	records := map[string]map[string]any{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		basePath := "/api/v1/projects/" + projectID + "/vpcs/" + vpcID + "/dns-records"
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePath:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			mu.Lock()
			rec := map[string]any{
				"id":           recID,
				"vpc_id":       vpcID,
				"project_id":   projectID,
				"hostname":     strings.ToLower(toString(body["hostname"])),
				"ip_addresses": body["ip_addresses"],
				"created_at":   "2026-12-31T00:00:00Z",
				"updated_at":   "2026-12-31T00:00:00Z",
			}
			records[recID] = rec
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"record": rec})
		case r.Method == http.MethodGet && r.URL.Path == basePath:
			mu.Lock()
			list := make([]any, 0, len(records))
			overridden := false
			for _, rec := range records {
				list = append(list, rec)
				if toString(rec["hostname"]) == "web.app.internal" {
					overridden = true
				}
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{
				"records": list,
				"auto_records": []map[string]any{
					{
						"hostname":     "web.app.internal",
						"ip_addresses": []string{"10.20.1.5"},
						"source_type":  "vm",
						"source_id":    vmID,
						"source_name":  "web",
						"overridden":   overridden,
					},
				},
			})
		case r.Method == http.MethodDelete && r.URL.Path == basePath+"/"+recID:
			mu.Lock()
			delete(records, recID)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			writeProblem(w, http.StatusNotFound, "not found")
		}
	}))
	defer server.Close()

	client, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	// Create
	res := resourceVPCDNSRecord()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":   projectID,
		"vpc_id":       vpcID,
		"hostname":     "web.app.internal",
		"ip_addresses": []any{"10.20.9.9"},
	})
	if diags := res.CreateContext(ctx, d, client); diags.HasError() {
		t.Fatalf("CreateContext error: %v", diags)
	}
	if d.Id() != recID {
		t.Fatalf("id = %q, want %q", d.Id(), recID)
	}

	// Read
	if diags := res.ReadContext(ctx, d, client); diags.HasError() {
		t.Fatalf("ReadContext error: %v", diags)
	}
	if got := d.Get("hostname").(string); got != "web.app.internal" {
		t.Fatalf("hostname = %q, want web.app.internal", got)
	}

	// Import
	imp := schema.TestResourceDataRaw(t, res.Schema, nil)
	imp.SetId(projectID + "/" + vpcID + "/" + recID)
	imported, err := res.Importer.StateContext(ctx, imp, client)
	if err != nil || len(imported) != 1 || imported[0].Id() != recID {
		t.Fatalf("ImportState failed: imported=%v err=%v", imported, err)
	}
	if imported[0].Get("project_id").(string) != projectID || imported[0].Get("vpc_id").(string) != vpcID {
		t.Fatalf("imported parents mismatch: project_id=%q vpc_id=%q", imported[0].Get("project_id"), imported[0].Get("vpc_id"))
	}

	// Data source reads both records and auto_records with overridden=true
	ds := dataSourceVPCDNSRecords()
	dsData := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{
		"project_id": projectID,
		"vpc_id":     vpcID,
		"hostname":   "web.app.internal",
	})
	if diags := ds.ReadContext(ctx, dsData, client); diags.HasError() {
		t.Fatalf("dataSource ReadContext error: %v", diags)
	}
	if got := dsData.Get("records").([]any); len(got) != 1 {
		t.Fatalf("data source records len = %d, want 1", len(got))
	}
	auto := dsData.Get("auto_records").([]any)
	if len(auto) != 1 || !auto[0].(map[string]any)["overridden"].(bool) {
		t.Fatalf("unexpected data source auto_records: %+v", auto)
	}

	// Delete
	if diags := res.DeleteContext(ctx, d, client); diags.HasError() {
		t.Fatalf("DeleteContext error: %v", diags)
	}
	if len(records) != 0 {
		t.Fatalf("expected record deleted, remaining=%v", records)
	}
}
