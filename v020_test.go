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

func TestV020K3sImageCatalogAndClusterAutoResolveUpgrade(t *testing.T) {
	const (
		projectID = "11111111-1111-4111-8111-111111111111"
		networkID = "22222222-2222-4222-8222-222222222222"
		cpOffID   = "33333333-3333-4333-8333-333333333333"
		wkOffID   = "44444444-4444-4444-8444-444444444444"
		tpl132ID  = "55555555-5555-4555-8555-555555555555"
		tpl133ID  = "66666666-6666-4666-8666-666666666666"
		clusterID = "77777777-7777-4777-8777-777777777777"
	)

	var mu sync.Mutex
	cluster := map[string]any{
		"id":                        clusterID,
		"project_id":                projectID,
		"name":                      "fc-auto",
		"network_id":                networkID,
		"runtime":                   "firecracker",
		"cni":                       "cilium",
		"k3s_version":               "v1.32.3+k3s1",
		"template_id":               tpl132ID,
		"control_plane_offering_id": cpOffID,
		"worker_offering_id":        wkOffID,
		"control_plane_count":       json.Number("1"),
		"worker_count":              json.Number("1"),
		"state":                     "ready",
	}
	var createPayload map[string]any
	var scalePayload map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/templates":
			writeJSON(w, http.StatusOK, map[string]any{
				"templates": []any{
					map[string]any{
						"id":                   tpl132ID,
						"name":                 "k3s-v1.32.3-fc-cilium",
						"image_ref":            "https://images.example/132.ext4",
						"os_type":              "almalinux10",
						"format":               "firecracker_ext4",
						"minimum_cpus":         json.Number("2"),
						"minimum_memory_bytes": json.Number("2147483648"),
						"official_k3s":         true,
						"k3s_version":          "v1.32.3+k3s1",
						"kernel_version":       "6.1.102",
						"cilium_version":       "1.16.5",
						"state":                "ready",
					},
					map[string]any{
						"id":                   tpl133ID,
						"name":                 "custom-libvirt",
						"image_ref":            "local://ubuntu",
						"os_type":              "ubuntu2404",
						"format":               "raw",
						"minimum_cpus":         json.Number("1"),
						"minimum_memory_bytes": json.Number("1073741824"),
						"official_k3s":         false,
						"state":                "ready",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/k3s-clusters":
			_ = json.NewDecoder(r.Body).Decode(&createPayload)
			mu.Lock()
			c := copyMap(cluster)
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{
				"cluster":    c,
				"join_token": "K10test::server:secret",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/k3s-clusters/"+clusterID:
			mu.Lock()
			c := copyMap(cluster)
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"cluster": c, "nodes": []any{}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/k3s-clusters/"+clusterID+"/scale":
			_ = json.NewDecoder(r.Body).Decode(&scalePayload)
			mu.Lock()
			if v, ok := scalePayload["k3s_version"]; ok {
				cluster["k3s_version"] = v
			}
			if v, ok := scalePayload["template_id"]; ok {
				cluster["template_id"] = v
			}
			c := copyMap(cluster)
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"cluster": c})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/"+projectID+"/k3s-clusters/"+clusterID:
			w.WriteHeader(http.StatusAccepted)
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

	// 1. data.latticeve_templates filtering by official_k3s_only, k3s_version, format.
	ds := dataSourceTemplates()
	dsData := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{
		"official_k3s_only": true,
		"k3s_version":       "v1.32.3+k3s1",
		"format":            "firecracker_ext4",
	})
	if diags := ds.ReadContext(ctx, dsData, client); diags.HasError() {
		t.Fatalf("dataSourceTemplates error: %v", diags)
	}
	items := dsData.Get("items").([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 filtered official template, got %d", len(items))
	}
	tpl := items[0].(map[string]any)
	if tpl["official_k3s"] != true || tpl["kernel_version"] != "6.1.102" || tpl["cilium_version"] != "1.16.5" {
		t.Fatalf("unexpected template metadata: %#v", tpl)
	}

	// 2. resourceK3sCluster without template_id auto-resolves, then updates template_id + k3s_version in-place.
	res := resourceK3sCluster()
	if res.Schema["template_id"].ForceNew {
		t.Fatal("expected template_id not to be ForceNew")
	}
	createData := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":                projectID,
		"name":                      "fc-auto",
		"network_id":                networkID,
		"runtime":                   "firecracker",
		"k3s_version":               "v1.32.3+k3s1",
		"control_plane_offering_id": cpOffID,
		"worker_offering_id":        wkOffID,
	})
	if diags := res.CreateContext(ctx, createData, client); diags.HasError() {
		t.Fatalf("create cluster error: %v", diags)
	}
	if _, sent := createPayload["template_id"]; sent {
		t.Fatalf("expected omitted template_id not to be sent on create, got %#v", createPayload)
	}
	if got := createData.Get("template_id").(string); got != tpl132ID {
		t.Fatalf("resolved template_id = %q, want %q", got, tpl132ID)
	}

	// Simulate in-place upgrade changing k3s_version and template_id.
	upData := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":                projectID,
		"name":                      "fc-auto",
		"network_id":                networkID,
		"runtime":                   "firecracker",
		"k3s_version":               "v1.33.0+k3s1",
		"template_id":               tpl133ID,
		"control_plane_offering_id": cpOffID,
		"worker_offering_id":        wkOffID,
	})
	upData.SetId(clusterID)
	if diags := res.UpdateContext(ctx, upData, client); diags.HasError() {
		t.Fatalf("update cluster error: %v", diags)
	}
	if scalePayload["k3s_version"] != "v1.33.0+k3s1" || scalePayload["template_id"] != tpl133ID {
		t.Fatalf("unexpected scale payload: %#v", scalePayload)
	}
}

func TestV020SnapshotPolicyLifecycle(t *testing.T) {
	const (
		projectID = "11111111-1111-4111-8111-111111111111"
		vmID      = "22222222-2222-4222-8222-222222222222"
		policyID  = "33333333-3333-4333-8333-333333333333"
	)

	var mu sync.Mutex
	policies := map[string]map[string]any{}
	var patchBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/snapshot-policies":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			item := map[string]any{
				"id":               policyID,
				"project_id":       projectID,
				"name":             body["name"],
				"target_type":      body["target_type"],
				"target_id":        body["target_id"],
				"interval_minutes": body["interval_minutes"],
				"retention_count":  body["retention_count"],
				"retention_days":   body["retention_days"],
				"quiesce":          body["quiesce"],
				"enabled":          true,
				"next_run_at":      "2026-12-29T06:00:00Z",
				"created_at":       "2026-12-29T02:00:00Z",
				"updated_at":       "2026-12-29T02:00:00Z",
			}
			policies[policyID] = item
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"policy": item})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/snapshot-policies":
			mu.Lock()
			list := make([]any, 0, len(policies))
			for _, p := range policies {
				list = append(list, copyMap(p))
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"policies": list})
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/projects/"+projectID+"/snapshot-policies/"+policyID:
			_ = json.NewDecoder(r.Body).Decode(&patchBody)
			mu.Lock()
			p := policies[policyID]
			for k, v := range patchBody {
				p[k] = v
			}
			p["updated_at"] = "2026-12-29T02:05:00Z"
			res := copyMap(p)
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"policy": res})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/"+projectID+"/snapshot-policies/"+policyID:
			mu.Lock()
			delete(policies, policyID)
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
	res := resourceSnapshotPolicy()

	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":       projectID,
		"name":             "nightly-vm",
		"target_type":      "vm",
		"target_id":        vmID,
		"interval_minutes": 1440,
		"retention_count":  7,
		"retention_days":   30,
		"quiesce":          true,
	})
	if diags := res.CreateContext(ctx, d, client); diags.HasError() {
		t.Fatalf("create policy error: %v", diags)
	}
	if d.Id() != policyID {
		t.Fatalf("policy ID = %q, want %q", d.Id(), policyID)
	}

	// Data source filter check.
	ds := dataSourceSnapshotPolicies()
	dsData := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{
		"project_id":  projectID,
		"target_type": "vm",
		"target_id":   vmID,
	})
	if diags := ds.ReadContext(ctx, dsData, client); diags.HasError() {
		t.Fatalf("dataSourceSnapshotPolicies error: %v", diags)
	}
	if len(dsData.Get("items").([]any)) != 1 {
		t.Fatalf("expected 1 policy in data source")
	}

	// Patch update.
	up := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":       projectID,
		"name":             "nightly-vm-v2",
		"target_type":      "vm",
		"target_id":        vmID,
		"interval_minutes": 1440,
		"retention_count":  14,
		"retention_days":   30,
		"quiesce":          true,
		"enabled":          true,
	})
	up.SetId(policyID)
	if diags := res.UpdateContext(ctx, up, client); diags.HasError() {
		t.Fatalf("update policy error: %v", diags)
	}
	if up.Get("retention_count").(int) != 14 || up.Get("name").(string) != "nightly-vm-v2" {
		t.Fatalf("unexpected updated policy state: retention=%v name=%v", up.Get("retention_count"), up.Get("name"))
	}

	// Delete.
	if diags := res.DeleteContext(ctx, up, client); diags.HasError() {
		t.Fatalf("delete policy error: %v", diags)
	}
}

func TestV020AlertWebhookAndPortsAndLoadBalancerMetadata(t *testing.T) {
	const (
		projectID = "11111111-1111-4111-8111-111111111111"
		networkID = "22222222-2222-4222-8222-222222222222"
		vmID      = "33333333-3333-4333-8333-333333333333"
		portID    = "44444444-4444-4444-8444-444444444444"
		lbID      = "55555555-5555-4555-8555-555555555555"
		clusterID = "66666666-6666-4666-8666-666666666666"
		webhookID = "77777777-7777-4777-8777-777777777777"
	)

	var mu sync.Mutex
	webhooks := map[string]map[string]any{}
	var patchPayloads []map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/cluster/alert-webhooks":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			item := map[string]any{
				"id":           webhookID,
				"name":         body["name"],
				"url":          body["url"],
				"has_secret":   toString(body["secret"]) != "",
				"min_severity": body["min_severity"],
				"categories":   body["categories"],
				"enabled":      true,
				"created_at":   "2026-12-29T02:00:00Z",
				"updated_at":   "2026-12-29T02:00:00Z",
			}
			mu.Lock()
			webhooks[webhookID] = item
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"webhook": item})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/cluster/alert-webhooks":
			mu.Lock()
			list := make([]any, 0, len(webhooks))
			for _, wh := range webhooks {
				list = append(list, copyMap(wh))
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"webhooks": list})
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/cluster/alert-webhooks/"+webhookID:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			patchPayloads = append(patchPayloads, body)
			wh := webhooks[webhookID]
			for k, v := range body {
				if k == "secret" {
					wh["has_secret"] = toString(v) != ""
					continue
				}
				wh[k] = v
			}
			wh["updated_at"] = "2026-12-29T02:10:00Z"
			res := copyMap(wh)
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"webhook": res})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/cluster/alert-webhooks/"+webhookID:
			mu.Lock()
			delete(webhooks, webhookID)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/networks/"+networkID+"/ports":
			writeJSON(w, http.StatusOK, map[string]any{
				"ports": []any{
					map[string]any{
						"id":                 portID,
						"project_id":         projectID,
						"network_id":         networkID,
						"owner_type":         "vm",
						"owner_id":           vmID,
						"mac_address":        "02:00:00:00:00:10",
						"ip_addresses":       []any{"10.20.1.10", "fd00:20:1::10"},
						"state":              "ready",
						"desired_generation": json.Number("1"),
						"created_at":         "2026-12-29T02:00:00Z",
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/load-balancers":
			writeJSON(w, http.StatusOK, map[string]any{
				"load_balancers": []any{
					map[string]any{
						"id":                    lbID,
						"project_id":            projectID,
						"zone_id":               "88888888-8888-4888-8888-888888888888",
						"network_id":            networkID,
						"k3s_cluster_id":        clusterID,
						"k3s_service_namespace": "default",
						"k3s_service_name":      "ingress-nginx",
						"k3s_port_name":         "http",
						"name":                  "k3s-ingress-http",
						"vip":                   "10.20.1.200",
						"protocol":              "tcp",
						"vip_port":              json.Number("80"),
						"backends":              []any{map[string]any{"ip": "10.20.1.11", "port": json.Number("30080")}},
						"state":                 "ready",
						"ovn_error":             "",
						"desired_generation":    json.Number("2"),
						"observed_generation":   json.Number("2"),
						"created_at":            "2026-12-29T02:00:00Z",
						"updated_at":            "2026-12-29T02:00:00Z",
					},
				},
			})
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

	// 1. Alert webhook lifecycle + writeOnly secret + clear_secret.
	whRes := resourceAlertWebhook()
	if !whRes.Schema["secret"].WriteOnly {
		t.Fatal("expected alert webhook secret to be write-only")
	}
	whData := schema.TestResourceDataRaw(t, whRes.Schema, map[string]any{
		"name":         "pagerduty",
		"url":          "https://hooks.example.com/latticeve",
		"secret":       "hmac-top-secret",
		"min_severity": "critical",
		"categories":   []any{"host", "k3s"},
	})
	if diags := whRes.CreateContext(ctx, whData, client); diags.HasError() {
		t.Fatalf("create alert webhook error: %v", diags)
	}
	if !whData.Get("has_secret").(bool) {
		t.Fatal("expected has_secret = true")
	}
	readBack := whRes.Data(nil)
	readBack.SetId(webhookID)
	if diags := whRes.ReadContext(ctx, readBack, client); diags.HasError() {
		t.Fatalf("read alert webhook error: %v", diags)
	}
	if readBack.Get("secret").(string) != "" {
		t.Fatal("expected write-only secret not to be returned into state on read")
	}

	whDS := dataSourceAlertWebhooks()
	whDSData := schema.TestResourceDataRaw(t, whDS.Schema, map[string]any{})
	if diags := whDS.ReadContext(ctx, whDSData, client); diags.HasError() {
		t.Fatalf("dataSourceAlertWebhooks error: %v", diags)
	}
	if len(whDSData.Get("items").([]any)) != 1 {
		t.Fatalf("expected 1 alert webhook in data source")
	}

	whUp := schema.TestResourceDataRaw(t, whRes.Schema, map[string]any{
		"name":         "pagerduty",
		"url":          "https://hooks.example.com/latticeve",
		"clear_secret": true,
		"min_severity": "critical",
		"categories":   []any{},
	})
	whUp.SetId(webhookID)
	if diags := whRes.UpdateContext(ctx, whUp, client); diags.HasError() {
		t.Fatalf("update alert webhook error: %v", diags)
	}
	if whUp.Get("has_secret").(bool) {
		t.Fatal("expected has_secret = false after clear_secret = true")
	}
	if len(patchPayloads) == 0 || patchPayloads[0]["secret"] != "" {
		t.Fatalf("expected PATCH secret=\"\" for clear_secret, got %#v", patchPayloads)
	}
	if diags := whRes.DeleteContext(ctx, whUp, client); diags.HasError() {
		t.Fatalf("delete alert webhook error: %v", diags)
	}

	// 2. Dual-stack OVN ports data source.
	portsDS := dataSourcePorts()
	portsData := schema.TestResourceDataRaw(t, portsDS.Schema, map[string]any{
		"project_id": projectID,
		"network_id": networkID,
		"owner_type": "vm",
		"owner_id":   vmID,
	})
	if diags := portsDS.ReadContext(ctx, portsData, client); diags.HasError() {
		t.Fatalf("dataSourcePorts error: %v", diags)
	}
	portItems := portsData.Get("items").([]any)
	if len(portItems) != 1 {
		t.Fatalf("expected 1 port, got %d", len(portItems))
	}
	ips := portItems[0].(map[string]any)["ip_addresses"].([]any)
	if len(ips) != 2 || !strings.Contains(ips[1].(string), ":") {
		t.Fatalf("expected dual-stack IPv4+IPv6 addresses, got %#v", ips)
	}

	// 3. K3s-synced load balancer metadata filter.
	lbDS := dataSourceLoadBalancers()
	lbData := schema.TestResourceDataRaw(t, lbDS.Schema, map[string]any{
		"project_id":     projectID,
		"k3s_cluster_id": clusterID,
	})
	if diags := lbDS.ReadContext(ctx, lbData, client); diags.HasError() {
		t.Fatalf("dataSourceLoadBalancers error: %v", diags)
	}
	lbItems := lbData.Get("items").([]any)
	if len(lbItems) != 1 {
		t.Fatalf("expected 1 synced LB, got %d", len(lbItems))
	}
	lbItem := lbItems[0].(map[string]any)
	if lbItem["k3s_service_name"] != "ingress-nginx" || lbItem["k3s_service_namespace"] != "default" {
		t.Fatalf("unexpected K3s LB metadata: %#v", lbItem)
	}
}

func copyMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
