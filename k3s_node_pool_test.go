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

func TestK3sNodePoolResourceAndDataSource(t *testing.T) {
	const (
		projectID  = "11111111-1111-4111-8111-111111111111"
		clusterID  = "22222222-2222-4222-8222-222222222222"
		offeringID = "33333333-3333-4333-8333-333333333333"
		poolID     = "44444444-4444-4444-8444-444444444444"
	)

	var mu sync.Mutex
	var pool map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "/api/v1/projects/" + projectID + "/k3s-clusters/" + clusterID + "/node-pools"
		switch {
		case r.Method == http.MethodPost && r.URL.Path == base:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			for k := range body {
				if k == "project_id" || k == "cluster_id" {
					writeProblem(w, http.StatusBadRequest, "unknown field "+k)
					return
				}
			}
			mu.Lock()
			pool = map[string]any{
				"id":                poolID,
				"cluster_id":        clusterID,
				"project_id":        projectID,
				"name":              body["name"],
				"offering_id":       body["offering_id"],
				"architecture":      body["architecture"],
				"desired_count":     body["desired_count"],
				"ready_count":       0,
				"autoscale_enabled": body["autoscale_enabled"],
				"min_nodes":         0,
				"max_nodes":         5,
				"labels":            body["labels"],
				"taints":            body["taints"],
				"state":             "reconciling",
				"created_at":        "2026-12-31T22:00:00Z",
				"updated_at":        "2026-12-31T22:00:00Z",
			}
			out := pool
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"node_pool": out})
		case r.Method == http.MethodGet && r.URL.Path == base+"/"+poolID:
			mu.Lock()
			out := pool
			mu.Unlock()
			if out == nil {
				writeProblem(w, http.StatusNotFound, "not found")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"node_pool": out})
		case r.Method == http.MethodGet && r.URL.Path == base:
			mu.Lock()
			items := []any{}
			if pool != nil {
				items = append(items, pool)
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"node_pools": items})
		case r.Method == http.MethodPatch && r.URL.Path == base+"/"+poolID:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeProblem(w, http.StatusBadRequest, "bad json")
				return
			}
			for k := range body {
				if k == "project_id" || k == "cluster_id" {
					writeProblem(w, http.StatusBadRequest, "unknown field "+k)
					return
				}
			}
			mu.Lock()
			for k, v := range body {
				pool[k] = v
			}
			out := pool
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"node_pool": out})
		case r.Method == http.MethodDelete && r.URL.Path == base+"/"+poolID:
			mu.Lock()
			pool = nil
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"node_pool":{"id":"` + poolID + `","state":"deleting"}}`))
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

	res := resourceK3sNodePool()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":    projectID,
		"cluster_id":    clusterID,
		"name":          "gpu-pool",
		"offering_id":   offeringID,
		"architecture":  "arm64",
		"desired_count": 2,
		"labels":        map[string]any{"workload": "gpu"},
		"taints": []any{
			map[string]any{"key": "nvidia.com/gpu", "value": "true", "effect": "NoSchedule"},
		},
	})
	if diags := res.CreateContext(ctx, d, client); diags.HasError() {
		t.Fatalf("CreateContext: %v", diags)
	}
	if d.Id() != poolID || d.Get("architecture").(string) != "arm64" {
		t.Fatalf("unexpected created pool id=%q arch=%q", d.Id(), d.Get("architecture"))
	}

	up := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":    projectID,
		"cluster_id":    clusterID,
		"name":          "gpu-pool",
		"offering_id":   offeringID,
		"architecture":  "arm64",
		"desired_count": 4,
		"labels":        map[string]any{"workload": "ml"},
		"taints": []any{
			map[string]any{"key": "nvidia.com/gpu", "value": "true", "effect": "NoSchedule"},
		},
	})
	up.SetId(poolID)
	if diags := res.UpdateContext(ctx, up, client); diags.HasError() {
		t.Fatalf("UpdateContext: %v", diags)
	}
	if up.Get("desired_count").(int) != 4 {
		t.Fatalf("desired_count after update = %d, want 4", up.Get("desired_count"))
	}

	ds := dataSourceK3sNodePools()
	dd := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{
		"project_id": projectID,
		"cluster_id": clusterID,
	})
	if diags := ds.ReadContext(ctx, dd, client); diags.HasError() {
		t.Fatalf("data source ReadContext: %v", diags)
	}
	if len(dd.Get("items").([]any)) != 1 {
		t.Fatalf("expected 1 pool in data source, got %d", len(dd.Get("items").([]any)))
	}

	if diags := res.DeleteContext(ctx, up, client); diags.HasError() {
		t.Fatalf("DeleteContext: %v", diags)
	}
}
