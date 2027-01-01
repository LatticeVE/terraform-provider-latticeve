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

func TestK3sClusterAutoHealCreateUpdateAndDataSource(t *testing.T) {
	const (
		projectID  = "11111111-1111-4111-8111-111111111111"
		clusterID  = "22222222-2222-4222-8222-222222222222"
		networkID  = "33333333-3333-4333-8333-333333333333"
		offeringID = "44444444-4444-4444-8444-444444444444"
		tplID      = "55555555-5555-4555-8555-555555555555"
		healedAt   = "2026-12-31T22:00:00Z"
	)

	var mu sync.Mutex
	var cluster map[string]any
	var scaleSawAutoHeal bool

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "/api/v1/projects/" + projectID + "/k3s-clusters"
		switch {
		case r.Method == http.MethodPost && r.URL.Path == base:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			mu.Lock()
			cluster = map[string]any{
				"id": clusterID, "project_id": projectID, "network_id": body["network_id"],
				"name": body["name"], "runtime": "libvirt", "architecture": "amd64", "cni": "cilium",
				"k3s_version": body["k3s_version"], "template_id": body["template_id"],
				"control_plane_offering_id": body["control_plane_offering_id"],
				"worker_offering_id":        body["worker_offering_id"],
				"control_plane_count":       1, "worker_count": 1,
				"autoscale_enabled":         false, "min_workers": 0, "max_workers": 5,
				"scale_up_cpu_percent":      80, "scale_down_cpu_percent": 25, "cooldown_seconds": 300,
				"auto_upgrade_enabled":      false, "upgrade_channel": "stable",
				"auto_heal_enabled":         body["auto_heal_enabled"],
				"last_healed_at":            healedAt,
				"api_endpoint":              "https://10.0.0.10:6443", "kubeconfig_ready": true,
				"state": "ready", "desired_generation": 1, "observed_generation": 1,
				"created_at": "2026-12-31T21:00:00Z", "updated_at": "2026-12-31T22:00:00Z",
			}
			out := cluster
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"cluster": out, "join_token": "tok"})
		case r.Method == http.MethodGet && r.URL.Path == base+"/"+clusterID:
			mu.Lock()
			out := cluster
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"cluster": out, "nodes": []any{}})
		case r.Method == http.MethodGet && r.URL.Path == base:
			mu.Lock()
			out := cluster
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"clusters": []any{out}})
		case r.Method == http.MethodPost && r.URL.Path == base+"/"+clusterID+"/scale":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			mu.Lock()
			if v, ok := body["auto_heal_enabled"]; ok {
				scaleSawAutoHeal = true
				cluster["auto_heal_enabled"] = v
			}
			out := cluster
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"cluster": out})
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

	res := resourceK3sCluster()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":                projectID,
		"name":                      "prod-k3s",
		"network_id":                networkID,
		"k3s_version":               "v1.32.1+k3s1",
		"template_id":               tplID,
		"control_plane_offering_id": offeringID,
		"worker_offering_id":        offeringID,
		"auto_heal_enabled":         false,
	})
	if diags := res.CreateContext(ctx, d, client); diags.HasError() {
		t.Fatalf("CreateContext error: %v", diags)
	}
	if d.Get("auto_heal_enabled").(bool) {
		t.Fatalf("expected auto_heal_enabled=false after create")
	}
	if got := d.Get("last_healed_at").(string); got != healedAt {
		t.Fatalf("last_healed_at = %q, want %q", got, healedAt)
	}

	upData := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":                projectID,
		"name":                      "prod-k3s",
		"network_id":                networkID,
		"k3s_version":               "v1.32.1+k3s1",
		"template_id":               tplID,
		"control_plane_offering_id": offeringID,
		"worker_offering_id":        offeringID,
		"auto_heal_enabled":         true,
	})
	upData.SetId(clusterID)
	if diags := res.UpdateContext(ctx, upData, client); diags.HasError() {
		t.Fatalf("UpdateContext error: %v", diags)
	}
	if !scaleSawAutoHeal || !upData.Get("auto_heal_enabled").(bool) {
		t.Fatalf("expected /scale to persist auto_heal_enabled=true, saw=%v got=%v", scaleSawAutoHeal, upData.Get("auto_heal_enabled"))
	}

	ds := dataSourceK3sClusters()
	dd := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{"project_id": projectID})
	if diags := ds.ReadContext(ctx, dd, client); diags.HasError() {
		t.Fatalf("data source ReadContext error: %v", diags)
	}
	items := dd.Get("items").([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 cluster in data source, got %d", len(items))
	}
	row := items[0].(map[string]any)
	if row["auto_heal_enabled"] != true || row["last_healed_at"] != healedAt {
		t.Fatalf("unexpected data source row: %+v", row)
	}
}
