package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestDataSourceSecondaryStorage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/secondary-storage" {
			writeProblem(w, http.StatusNotFound, "not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"secondary_storage": map[string]any{
				"configured":      true,
				"state":           "ready",
				"path":            "/var/lib/latticeve/templates",
				"filesystem_type": "nfs4",
				"remote":          true,
				"total_bytes":     1099511627776,
				"used_bytes":      21474836480,
				"available_bytes": 1078036791296,
				"artifacts_bytes": 18253611008,
				"templates_count": 3,
				"templates_bytes": 12884901888,
				"isos_count":      2,
				"isos_bytes":      5300000000,
				"kernels_count":   2,
				"kernels_bytes":   68709120,
			},
		})
	}))
	defer server.Close()

	client, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}

	ds := dataSourceSecondaryStorage()
	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{})
	if diags := ds.ReadContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("read secondary storage failed: %v", diags)
	}
	if d.Id() != "/var/lib/latticeve/templates" {
		t.Fatalf("id = %q, want /var/lib/latticeve/templates", d.Id())
	}
	if !d.Get("configured").(bool) || d.Get("state").(string) != "ready" || d.Get("filesystem_type").(string) != "nfs4" || !d.Get("remote").(bool) {
		t.Fatalf("unexpected secondary storage attrs: configured=%v state=%v fs=%v remote=%v",
			d.Get("configured"), d.Get("state"), d.Get("filesystem_type"), d.Get("remote"))
	}
	if d.Get("templates_count").(int) != 3 || d.Get("isos_count").(int) != 2 || d.Get("kernels_count").(int) != 2 {
		t.Fatalf("unexpected artifact counts: templates=%v isos=%v kernels=%v",
			d.Get("templates_count"), d.Get("isos_count"), d.Get("kernels_count"))
	}
}
