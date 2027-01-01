package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestVMCloneAndSnapshotTemplateExport(t *testing.T) {
	const (
		projectID = "11111111-1111-4111-8111-111111111111"
		srcVMID   = "22222222-2222-4222-8222-222222222222"
		snapID    = "33333333-3333-4333-8333-333333333333"
		cloneVMID = "44444444-4444-4444-8444-444444444444"
		snapVMID  = "55555555-5555-4555-8555-555555555555"
		tplID     = "66666666-6666-4666-8666-666666666666"
		snapTplID = "77777777-7777-4777-8777-777777777777"
		baseTplID = "88888888-8888-4888-8888-888888888888"
		offID     = "99999999-9999-4999-8999-999999999999"
	)

	origPoll := waitPollInterval
	waitPollInterval = 5 * time.Millisecond
	t.Cleanup(func() { waitPollInterval = origPoll })

	var mu sync.Mutex
	vms := map[string]map[string]any{}
	tpls := map[string]map[string]any{}
	base := "/api/v1/projects/" + projectID

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == base+"/vms/"+srcVMID+"/clone":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			vm := map[string]any{
				"id": cloneVMID, "project_id": projectID, "name": body["name"],
				"template_id": baseTplID, "offering_id": offID,
				"runtime": "libvirt", "state": "stopped",
				"cpus": 2, "memory_bytes": 2147483648, "root_disk_bytes": 21474836480,
				"created_at": "2027-01-01T00:00:00Z",
			}
			vms[cloneVMID] = vm
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"vm": vm})
		case r.Method == http.MethodPost && r.URL.Path == base+"/vm-snapshots/"+snapID+"/clone":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			vm := map[string]any{
				"id": snapVMID, "project_id": projectID, "name": body["name"],
				"template_id": baseTplID, "offering_id": offID,
				"runtime": "libvirt", "state": "stopped",
				"cpus": 2, "memory_bytes": 2147483648, "root_disk_bytes": 21474836480,
				"created_at": "2027-01-01T00:00:00Z",
			}
			vms[snapVMID] = vm
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"vm": vm})
		case r.Method == http.MethodGet && r.URL.Path == base+"/vms":
			mu.Lock()
			items := []any{}
			for _, v := range vms {
				items = append(items, v)
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"vms": items})
		case r.Method == http.MethodPost && r.URL.Path == base+"/vms/"+srcVMID+"/create-template":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			tpl := map[string]any{
				"id": tplID, "project_id": projectID, "name": body["name"],
				"image_ref": "vm://" + srcVMID, "os_type": "linux", "format": "raw", "architecture": "amd64",
				"minimum_cpus": 1, "minimum_memory_bytes": 536870912, "source_vm_id": srcVMID,
				"state": "preparing", "created_at": "2027-01-01T00:00:00Z", "updated_at": "2027-01-01T00:00:00Z",
			}
			tpls[tplID] = tpl
			mu.Unlock()
			writeJSON(w, http.StatusAccepted, map[string]any{"template": tpl})
		case r.Method == http.MethodPost && r.URL.Path == base+"/vm-snapshots/"+snapID+"/create-template":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			tpl := map[string]any{
				"id": snapTplID, "project_id": projectID, "name": body["name"],
				"image_ref": "vm-snapshot://" + snapID, "os_type": "linux", "format": "raw", "architecture": "amd64",
				"minimum_cpus": 1, "minimum_memory_bytes": 536870912, "source_vm_id": srcVMID,
				"state": "preparing", "created_at": "2027-01-01T00:00:00Z", "updated_at": "2027-01-01T00:00:00Z",
			}
			tpls[snapTplID] = tpl
			mu.Unlock()
			writeJSON(w, http.StatusAccepted, map[string]any{"template": tpl})
		case r.Method == http.MethodGet && r.URL.Path == base+"/templates":
			mu.Lock()
			items := []any{}
			for _, tpl := range tpls {
				tpl["state"] = "ready"
				items = append(items, tpl)
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"templates": items})
		default:
			writeProblem(w, http.StatusNotFound, "not found: "+r.Method+" "+r.URL.Path)
		}
	}))
	defer srv.Close()

	client, err := NewClient(ClientConfig{Endpoint: srv.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	vmRes := resourceVM()
	d1 := schema.TestResourceDataRaw(t, vmRes.Schema, map[string]any{
		"project_id":      projectID,
		"name":            "vm-clone",
		"source_vm_id":    srcVMID,
		"include_volumes": true,
		"quiesce":         true,
	})
	if diags := vmRes.CreateContext(ctx, d1, client); diags.HasError() {
		t.Fatalf("CloneVM create: %v", diags)
	}
	if d1.Id() != cloneVMID || d1.Get("template_id").(string) != "" {
		t.Fatalf("unexpected cloned VM state id=%q template_id=%q", d1.Id(), d1.Get("template_id"))
	}
	if diags := vmRes.ReadContext(ctx, d1, client); diags.HasError() {
		t.Fatalf("CloneVM read: %v", diags)
	}
	if d1.Get("template_id").(string) != "" {
		t.Fatalf("template_id leaked after read: %q", d1.Get("template_id"))
	}

	d2 := schema.TestResourceDataRaw(t, vmRes.Schema, map[string]any{
		"project_id":         projectID,
		"name":               "vm-from-snap",
		"source_snapshot_id": snapID,
	})
	if diags := vmRes.CreateContext(ctx, d2, client); diags.HasError() {
		t.Fatalf("Snapshot clone create: %v", diags)
	}
	if d2.Id() != snapVMID || d2.Get("template_id").(string) != "" {
		t.Fatalf("unexpected snap-cloned VM state id=%q template_id=%q", d2.Id(), d2.Get("template_id"))
	}

	tplRes := resourceTemplate()
	t1 := schema.TestResourceDataRaw(t, tplRes.Schema, map[string]any{
		"project_id":   projectID,
		"name":         "tpl-from-vm",
		"source_vm_id": srcVMID,
	})
	if diags := tplRes.CreateContext(ctx, t1, client); diags.HasError() {
		t.Fatalf("Template from VM create: %v", diags)
	}
	if t1.Id() != tplID || t1.Get("state").(string) != "ready" {
		t.Fatalf("unexpected template from VM state id=%q state=%q", t1.Id(), t1.Get("state"))
	}

	t2 := schema.TestResourceDataRaw(t, tplRes.Schema, map[string]any{
		"project_id":         projectID,
		"name":               "tpl-from-snap",
		"source_snapshot_id": snapID,
	})
	if diags := tplRes.CreateContext(ctx, t2, client); diags.HasError() {
		t.Fatalf("Template from snapshot create: %v", diags)
	}
	if t2.Id() != snapTplID || t2.Get("state").(string) != "ready" {
		t.Fatalf("unexpected template from snapshot state id=%q state=%q", t2.Id(), t2.Get("state"))
	}
}
