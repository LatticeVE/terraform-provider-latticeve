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

func TestNetworkDirectTopologyAndDHCPConfig(t *testing.T) {
	const (
		projectID  = "11111111-1111-4111-8111-111111111111"
		zoneID     = "22222222-2222-4222-8222-222222222222"
		vpcID      = "33333333-3333-4333-8333-333333333333"
		providerID = "44444444-4444-4444-8444-444444444444"
		routedID   = "55555555-5555-4555-8555-555555555555"
		bridgeID   = "66666666-6666-4666-8666-666666666666"
	)

	var mu sync.Mutex
	var payloads []map[string]any
	created := map[string]map[string]any{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/networks":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			payloads = append(payloads, body)
			id := routedID
			topology := "routed"
			dhcp4 := true
			if body["provider_network_id"] != nil {
				id = bridgeID
				topology = "l2"
				dhcp4 = false
			}
			if rawTopo, ok := body["topology"].(string); ok && rawTopo != "" {
				topology = rawTopo
			}
			if rawDHCP4, ok := body["dhcp4_enabled"].(bool); ok {
				dhcp4 = rawDHCP4
			}
			netObj := map[string]any{
				"id":                  id,
				"project_id":          projectID,
				"zone_id":             zoneID,
				"vpc_id":              body["vpc_id"],
				"provider_network_id": body["provider_network_id"],
				"name":                body["name"],
				"topology":            topology,
				"ipv4_enabled":        body["ipv4_cidr"] != nil,
				"ipv6_enabled":        body["ipv6_prefix"] != nil,
				"dhcp4_enabled":       dhcp4,
				"dhcp6_enabled":       false,
				"ra_enabled":          false,
				"ipv4_cidr":           body["ipv4_cidr"],
				"ipv4_gateway":        body["ipv4_gateway"],
				"state":               "ready",
				"desired_generation":  1,
				"created_at":          "2026-12-31T00:00:00Z",
			}
			created[id] = netObj
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"network": netObj})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/networks":
			mu.Lock()
			list := make([]any, 0, len(created))
			for _, obj := range created {
				list = append(list, obj)
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"networks": list})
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
	res := resourceNetwork()

	// 1. Static-IP routed VPC subnet without offering_id, explicitly setting dhcp4_enabled = false.
	dRouted := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":    projectID,
		"zone_id":       zoneID,
		"vpc_id":        vpcID,
		"name":          "static-subnet",
		"topology":      "routed",
		"dhcp4_enabled": false,
		"ipv4_cidr":     "10.20.1.0/24",
		"ipv4_gateway":  "10.20.1.1",
	})
	if diags := res.CreateContext(ctx, dRouted, client); diags.HasError() {
		t.Fatalf("create routed network without offering_id failed: %v", diags)
	}
	if _, sentOffering := payloads[0]["offering_id"]; sentOffering {
		t.Fatalf("expected offering_id to be omitted, got payload %+v", payloads[0])
	}
	if payloads[0]["topology"] != "routed" || payloads[0]["dhcp4_enabled"] != false {
		t.Fatalf("expected topology=routed and dhcp4_enabled=false in payload, got %+v", payloads[0])
	}
	if dRouted.Get("topology").(string) != "routed" || dRouted.Get("dhcp4_enabled").(bool) || !dRouted.Get("ipv4_enabled").(bool) {
		t.Fatalf("unexpected routed state: topology=%v dhcp4=%v ipv4=%v", dRouted.Get("topology"), dRouted.Get("dhcp4_enabled"), dRouted.Get("ipv4_enabled"))
	}

	// 2. Provider L2 bridge without offering_id or dhcp4_enabled -> backend defaults topology=l2, dhcp4_enabled=false.
	dBridge := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":          projectID,
		"zone_id":             zoneID,
		"provider_network_id": providerID,
		"name":                "lan-bridge",
		"ipv4_cidr":           "192.168.1.0/24",
	})
	if diags := res.CreateContext(ctx, dBridge, client); diags.HasError() {
		t.Fatalf("create provider L2 network failed: %v", diags)
	}
	if _, sentDHCP4 := payloads[1]["dhcp4_enabled"]; sentDHCP4 {
		t.Fatalf("expected omitted dhcp4_enabled not to be sent so backend applies smart default, got %+v", payloads[1])
	}
	if dBridge.Get("topology").(string) != "l2" || dBridge.Get("dhcp4_enabled").(bool) {
		t.Fatalf("unexpected bridge state: topology=%v dhcp4=%v", dBridge.Get("topology"), dBridge.Get("dhcp4_enabled"))
	}
}
