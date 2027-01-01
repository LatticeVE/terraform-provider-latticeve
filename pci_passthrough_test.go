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

func TestPCIPassthroughResourcesAndDataSources(t *testing.T) {
	const (
		zoneID    = "11111111-1111-4111-8111-111111111111"
		hostID    = "22222222-2222-4222-8222-222222222222"
		projectID = "33333333-3333-4333-8333-333333333333"
		vmID      = "44444444-4444-4444-8444-444444444444"
		devID     = "55555555-5555-4555-8555-555555555555"
	)

	var mu sync.Mutex
	dev := map[string]any{
		"id":                  devID,
		"host_id":             hostID,
		"host_name":           "gpu-host-1",
		"zone_id":             zoneID,
		"pci_address":         "0000:01:00.0",
		"vendor_id":           "10de",
		"device_id":           "2684",
		"pci_class":           "030000",
		"device_type":         "gpu",
		"vendor_name":         "NVIDIA",
		"device_name":         "GeForce RTX 4090",
		"iommu_group":         float64(12),
		"driver":              "vfio-pci",
		"vfio_bound":          true,
		"passthrough_enabled": false,
		"present":             true,
		"in_use":              false,
		"attached_vm_id":      "",
		"attached_project_id": "",
		"last_seen_at":        "2026-12-31T00:00:00Z",
		"created_at":          "2026-12-31T00:00:00Z",
		"updated_at":          "2026-12-31T00:00:00Z",
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hostBase := "/api/v1/zones/" + zoneID + "/hosts/" + hostID + "/pci-devices"
		vmBase := "/api/v1/projects/" + projectID + "/vms/" + vmID + "/pci-devices"
		projBase := "/api/v1/projects/" + projectID + "/pci-devices"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == hostBase:
			mu.Lock()
			writeJSON(w, http.StatusOK, map[string]any{"pci_devices": []any{dev}})
			mu.Unlock()
		case r.Method == http.MethodPatch && r.URL.Path == hostBase+"/"+devID:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			dev["passthrough_enabled"] = body["passthrough_enabled"]
			writeJSON(w, http.StatusOK, map[string]any{"pci_device": dev})
			mu.Unlock()
		case r.Method == http.MethodGet && r.URL.Path == projBase:
			mu.Lock()
			list := []any{}
			if enabled, _ := dev["passthrough_enabled"].(bool); enabled {
				inUse, _ := dev["in_use"].(bool)
				if r.URL.Query().Get("available_only") != "true" || !inUse {
					list = append(list, dev)
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"pci_devices": list})
			mu.Unlock()
		case r.Method == http.MethodGet && r.URL.Path == vmBase:
			mu.Lock()
			list := []any{}
			if dev["attached_vm_id"] == vmID {
				list = append(list, dev)
			}
			writeJSON(w, http.StatusOK, map[string]any{"pci_devices": list})
			mu.Unlock()
		case r.Method == http.MethodPost && r.URL.Path == vmBase:
			mu.Lock()
			dev["in_use"] = true
			dev["attached_vm_id"] = vmID
			dev["attached_project_id"] = projectID
			writeJSON(w, http.StatusCreated, map[string]any{"pci_device": dev})
			mu.Unlock()
		case r.Method == http.MethodDelete && r.URL.Path == vmBase+"/"+devID:
			mu.Lock()
			dev["in_use"] = false
			dev["attached_vm_id"] = ""
			dev["attached_project_id"] = ""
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

	// 1. Host PCI device enable
	hostRes := resourceHostPCIDevice()
	hd := schema.TestResourceDataRaw(t, hostRes.Schema, map[string]any{
		"zone_id":             zoneID,
		"host_id":             hostID,
		"device_id":           devID,
		"passthrough_enabled": true,
	})
	if diags := hostRes.CreateContext(ctx, hd, client); diags.HasError() {
		t.Fatalf("host PCI CreateContext: %v", diags)
	}
	if !hd.Get("passthrough_enabled").(bool) {
		t.Fatal("expected passthrough_enabled=true")
	}

	// 2. Host & Project data sources
	hostDS := dataSourceHostPCIDevices()
	hdd := schema.TestResourceDataRaw(t, hostDS.Schema, map[string]any{
		"zone_id":             zoneID,
		"host_id":             hostID,
		"device_type":         "gpu",
		"passthrough_enabled": true,
	})
	if diags := hostDS.ReadContext(ctx, hdd, client); diags.HasError() || len(hdd.Get("items").([]any)) != 1 {
		t.Fatalf("host PCI data source: items=%v diags=%v", hdd.Get("items"), diags)
	}

	projDS := dataSourcePCIDevices()
	pdd := schema.TestResourceDataRaw(t, projDS.Schema, map[string]any{
		"project_id":     projectID,
		"device_type":    "gpu",
		"available_only": true,
	})
	if diags := projDS.ReadContext(ctx, pdd, client); diags.HasError() || len(pdd.Get("items").([]any)) != 1 {
		t.Fatalf("project PCI data source: items=%v diags=%v", pdd.Get("items"), diags)
	}

	// 3. VM PCI attach, read, import, detach
	vmRes := resourceVMPCIDevice()
	vd := schema.TestResourceDataRaw(t, vmRes.Schema, map[string]any{
		"project_id":    projectID,
		"vm_id":         vmID,
		"pci_device_id": devID,
	})
	if diags := vmRes.CreateContext(ctx, vd, client); diags.HasError() {
		t.Fatalf("vm PCI CreateContext: %v", diags)
	}
	if diags := vmRes.ReadContext(ctx, vd, client); diags.HasError() || vd.Get("pci_address").(string) != "0000:01:00.0" {
		t.Fatalf("vm PCI ReadContext: addr=%q diags=%v", vd.Get("pci_address"), diags)
	}
	imp := schema.TestResourceDataRaw(t, vmRes.Schema, nil)
	imp.SetId(projectID + "/" + vmID + "/" + devID)
	imported, err := vmRes.Importer.StateContext(ctx, imp, client)
	if err != nil || len(imported) != 1 || imported[0].Id() != devID {
		t.Fatalf("vm PCI ImportState: imported=%v err=%v", imported, err)
	}
	if diags := vmRes.DeleteContext(ctx, vd, client); diags.HasError() {
		t.Fatalf("vm PCI DeleteContext: %v", diags)
	}

	// 4. Host PCI disable on delete
	if diags := hostRes.DeleteContext(ctx, hd, client); diags.HasError() {
		t.Fatalf("host PCI DeleteContext: %v", diags)
	}
	if enabled, _ := dev["passthrough_enabled"].(bool); enabled {
		t.Fatal("expected passthrough_enabled=false after destroy")
	}

	// 5. Verify latticeve_vm exposes pci_device_ids
	if _, ok := resourceVM().Schema["pci_device_ids"]; !ok {
		t.Fatal("resourceVM missing pci_device_ids attribute")
	}
}
