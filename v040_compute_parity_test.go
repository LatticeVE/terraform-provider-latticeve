package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAutoScaleGroupSchemaMatchesBackendContract(t *testing.T) {
	res := resourceAutoScaleGroup()
	for _, name := range []string{"firmware", "tpm_enabled", "additional_network_ids"} {
		if _, ok := res.Schema[name]; ok {
			t.Errorf("autoscale group must not expose unsupported field %q", name)
		}
	}
	if !res.Schema["offering_id"].ForceNew {
		t.Fatal("autoscale group offering_id must be ForceNew because the backend has no resize endpoint")
	}
}

func TestV040VMResizeFirmwareAndNIC(t *testing.T) {
	const (
		projectID  = "00000000-0000-4000-8000-000000000010"
		vmID       = "00000000-0000-4000-8000-000000000020"
		tplID      = "00000000-0000-4000-8000-000000000030"
		offSmall   = "00000000-0000-4000-8000-000000000040"
		offLarge   = "00000000-0000-4000-8000-000000000041"
		netPrimary = "00000000-0000-4000-8000-000000000050"
		netExtra   = "00000000-0000-4000-8000-000000000051"
		portID     = "00000000-0000-4000-8000-000000000060"
	)

	var gotCreateBody map[string]any
	var gotResizeBody map[string]any
	var gotAttachBody map[string]any
	var detached bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/vms":
			_ = json.NewDecoder(r.Body).Decode(&gotCreateBody)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"job_id": "00000000-0000-4000-8000-000000000099",
				"vm": map[string]any{
					"id":                  vmID,
					"project_id":          projectID,
					"name":                "win11",
					"template_id":         tplID,
					"offering_id":         offSmall,
					"runtime":             "libvirt",
					"firmware":            "uefi_secure",
					"tpm_enabled":         true,
					"state":               "stopped",
					"cpus":                2,
					"memory_bytes":        int64(4 << 30),
					"root_disk_bytes":     int64(40 << 30),
					"desired_generation":  1,
					"observed_generation": 1,
					"created_at":          "2026-12-31T00:00:00Z",
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/vms":
			offering := offSmall
			cpus := 2
			if gotResizeBody != nil {
				offering = offLarge
				cpus = 4
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"vms": []map[string]any{{
					"id":                  vmID,
					"project_id":          projectID,
					"name":                "win11",
					"template_id":         tplID,
					"offering_id":         offering,
					"runtime":             "libvirt",
					"firmware":            "uefi_secure",
					"tpm_enabled":         true,
					"state":               "stopped",
					"cpus":                cpus,
					"memory_bytes":        int64(4 << 30),
					"root_disk_bytes":     int64(40 << 30),
					"desired_generation":  1,
					"observed_generation": 1,
					"created_at":          "2026-12-31T00:00:00Z",
				}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/vms/"+vmID+"/resize":
			_ = json.NewDecoder(r.Body).Decode(&gotResizeBody)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"vm": map[string]any{
					"id":                  vmID,
					"project_id":          projectID,
					"name":                "win11",
					"template_id":         tplID,
					"offering_id":         offLarge,
					"runtime":             "libvirt",
					"firmware":            "uefi_secure",
					"tpm_enabled":         true,
					"state":               "stopped",
					"cpus":                4,
					"memory_bytes":        int64(8 << 30),
					"root_disk_bytes":     int64(40 << 30),
					"desired_generation":  1,
					"observed_generation": 1,
					"created_at":          "2026-12-31T00:00:00Z",
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/vms/"+vmID+"/nics":
			_ = json.NewDecoder(r.Body).Decode(&gotAttachBody)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"nic": map[string]any{
					"id":                 portID,
					"project_id":         projectID,
					"network_id":         netExtra,
					"owner_type":         "vm",
					"owner_id":           vmID,
					"mac_address":        "02:aa:bb:cc:dd:02",
					"ip_addresses":       []string{"10.20.0.15"},
					"state":              "ready",
					"desired_generation": 1,
					"created_at":         "2026-12-31T00:00:00Z",
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/vms/"+vmID+"/nics":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"nics": []map[string]any{{
					"id":                 portID,
					"project_id":         projectID,
					"network_id":         netExtra,
					"owner_type":         "vm",
					"owner_id":           vmID,
					"mac_address":        "02:aa:bb:cc:dd:02",
					"ip_addresses":       []string{"10.20.0.15"},
					"state":              "ready",
					"desired_generation": 1,
					"created_at":         "2026-12-31T00:00:00Z",
				}},
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/"+projectID+"/vms/"+vmID+"/nics/"+portID:
			detached = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL)

	vmRes := resourceVM()
	if vmRes.Schema["offering_id"].ForceNew {
		t.Fatal("offering_id must not be ForceNew so VM resize happens in place")
	}
	d := vmRes.TestResourceData()
	_ = d.Set("project_id", projectID)
	_ = d.Set("name", "win11")
	_ = d.Set("template_id", tplID)
	_ = d.Set("offering_id", offSmall)
	_ = d.Set("network_id", netPrimary)
	_ = d.Set("additional_network_ids", []string{netExtra})
	_ = d.Set("firmware", "uefi_secure")
	_ = d.Set("tpm_enabled", true)

	if diags := vmRes.CreateContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("VM create error: %v", diags)
	}
	if gotCreateBody["firmware"] != "uefi_secure" || gotCreateBody["tpm_enabled"] != true {
		t.Fatalf("unexpected VM create firmware/tpm body: %#v", gotCreateBody)
	}
	if extra, ok := gotCreateBody["additional_network_ids"].([]any); !ok || len(extra) != 1 || extra[0] != netExtra {
		t.Fatalf("unexpected additional_network_ids: %#v", gotCreateBody["additional_network_ids"])
	}

	// Verify resize update endpoint.
	resizeData, err := client.Post(context.Background(), "/api/v1/projects/"+projectID+"/vms/"+vmID+"/resize", map[string]any{"offering_id": offLarge}, nil)
	resizedVM, unwrapErr := unwrapObject(resizeData, "vm")
	if err != nil || unwrapErr != nil || resizedVM["offering_id"] != offLarge || gotResizeBody["offering_id"] != offLarge {
		t.Fatalf("resize failed: err=%v unwrapErr=%v resized=%#v got=%#v", err, unwrapErr, resizedVM, gotResizeBody)
	}
	_ = strings.TrimSpace

	// Verify latticeve_vm_nic CRUD.
	nicRes := resourceVMNIC()
	nd := nicRes.TestResourceData()
	_ = nd.Set("project_id", projectID)
	_ = nd.Set("vm_id", vmID)
	_ = nd.Set("network_id", netExtra)
	if diags := nicRes.CreateContext(context.Background(), nd, client); diags.HasError() {
		t.Fatalf("NIC create error: %v", diags)
	}
	if nd.Id() != portID || gotAttachBody["network_id"] != netExtra {
		t.Fatalf("NIC create mismatch id=%q body=%#v", nd.Id(), gotAttachBody)
	}
	if diags := nicRes.ReadContext(context.Background(), nd, client); diags.HasError() {
		t.Fatalf("NIC read error: %v", diags)
	}
	if diags := nicRes.DeleteContext(context.Background(), nd, client); diags.HasError() {
		t.Fatalf("NIC delete error: %v", diags)
	}
	if !detached {
		t.Fatal("expected DELETE NIC endpoint to be called")
	}
}
