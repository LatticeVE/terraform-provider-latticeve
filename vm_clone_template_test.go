package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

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
		netID     = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		keyID     = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	)

	origPoll := waitPollInterval
	waitPollInterval = 5 * time.Millisecond
	t.Cleanup(func() { waitPollInterval = origPoll })

	var mu sync.Mutex
	vms := map[string]map[string]any{}
	tpls := map[string]map[string]any{}
	requestBodies := map[string]map[string]any{}
	base := "/api/v1/projects/" + projectID

	decode := func(r *http.Request) map[string]any {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		return body
	}
	stash := func(key string, body map[string]any) {
		mu.Lock()
		requestBodies[key] = body
		mu.Unlock()
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == base+"/vms/"+srcVMID+"/clone":
			body := decode(r)
			stash("vm_clone", body)
			mu.Lock()
			vm := map[string]any{
				"id": cloneVMID, "project_id": projectID, "name": body["name"],
				"template_id": baseTplID, "offering_id": body["offering_id"],
				"network_id": body["network_id"], "ssh_key_ids": body["ssh_key_ids"],
				"runtime": "libvirt", "state": "stopped",
				"cpus": 2, "memory_bytes": 2147483648, "root_disk_bytes": 21474836480,
				"created_at": "2027-01-01T00:00:00Z",
			}
			vms[cloneVMID] = vm
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"vm": vm})
		case r.Method == http.MethodPost && r.URL.Path == base+"/vm-snapshots/"+snapID+"/clone":
			body := decode(r)
			stash("snapshot_clone", body)
			mu.Lock()
			vm := map[string]any{
				"id": snapVMID, "project_id": projectID, "name": body["name"],
				"template_id": baseTplID, "offering_id": body["offering_id"],
				"network_id": body["network_id"], "ssh_key_ids": body["ssh_key_ids"],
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
			body := decode(r)
			stash("vm_export", body)
			mu.Lock()
			// The controller derives format/architecture/firmware/tpm from the
			// source VM and ignores any explicit values for those fields.
			tpl := map[string]any{
				"id": tplID, "project_id": projectID, "name": body["name"],
				"image_ref": "vm://" + srcVMID, "os_type": "linux", "format": "firecracker_ext4", "architecture": "arm64",
				"firmware": "uefi", "tpm_enabled": true,
				"minimum_cpus": 1, "minimum_memory_bytes": 536870912, "source_vm_id": srcVMID,
				"state": "preparing", "created_at": "2027-01-01T00:00:00Z", "updated_at": "2027-01-01T00:00:00Z",
			}
			tpls[tplID] = tpl
			mu.Unlock()
			writeJSON(w, http.StatusAccepted, map[string]any{"template": tpl})
		case r.Method == http.MethodPost && r.URL.Path == base+"/vm-snapshots/"+snapID+"/create-template":
			body := decode(r)
			stash("snapshot_export", body)
			mu.Lock()
			tpl := map[string]any{
				"id": snapTplID, "project_id": projectID, "name": body["name"],
				"image_ref": "vm-snapshot://" + snapID, "os_type": "linux", "format": "raw", "architecture": body["architecture"],
				"firmware": "bios", "tpm_enabled": false,
				"minimum_cpus": 1, "minimum_memory_bytes": 536870912, "source_vm_id": srcVMID,
				"state": "preparing", "created_at": "2027-01-01T00:00:00Z", "updated_at": "2027-01-01T00:00:00Z",
			}
			tpls[snapTplID] = tpl
			mu.Unlock()
			writeJSON(w, http.StatusAccepted, map[string]any{"template": tpl})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/templates":
			body := decode(r)
			stash("template_import", body)
			mu.Lock()
			tpl := map[string]any{
				"id": snapTplID, "name": body["name"], "image_ref": body["image_ref"],
				"os_type": body["os_type"], "format": "raw", "architecture": "amd64",
				"firmware": "bios", "tpm_enabled": false,
				"minimum_cpus": body["minimum_cpus"], "minimum_memory_bytes": body["minimum_memory_bytes"],
				"state": "ready", "created_at": "2027-01-01T00:00:00Z", "updated_at": "2027-01-01T00:00:00Z",
			}
			tpls[snapTplID] = tpl
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"template": tpl})
		case r.Method == http.MethodGet && r.URL.Path == base+"/templates":
			mu.Lock()
			items := []any{}
			for _, tpl := range tpls {
				tpl["state"] = "ready"
				items = append(items, tpl)
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"templates": items})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/templates":
			mu.Lock()
			items := []any{tpls[snapTplID]}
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
		"offering_id":     offID,
		"network_id":      netID,
		"ssh_key_ids":     []any{keyID},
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
		"offering_id":        offID,
		"network_id":         netID,
		"ssh_key_ids":        []any{keyID},
	})
	if diags := vmRes.CreateContext(ctx, d2, client); diags.HasError() {
		t.Fatalf("Snapshot clone create: %v", diags)
	}
	if d2.Id() != snapVMID || d2.Get("template_id").(string) != "" {
		t.Fatalf("unexpected snap-cloned VM state id=%q template_id=%q", d2.Id(), d2.Get("template_id"))
	}

	mu.Lock()
	vmCloneBody := requestBodies["vm_clone"]
	snapshotCloneBody := requestBodies["snapshot_clone"]
	mu.Unlock()
	wantVMCloneKeys := []string{"include_volumes", "name", "network_id", "offering_id", "quiesce", "ssh_key_ids"}
	if got := sortedKeys(vmCloneBody); !reflect.DeepEqual(got, wantVMCloneKeys) {
		t.Fatalf("VM clone payload keys = %v, want %v", got, wantVMCloneKeys)
	}
	if vmCloneBody["name"] != "vm-clone" || vmCloneBody["offering_id"] != offID || vmCloneBody["network_id"] != netID ||
		vmCloneBody["include_volumes"] != true || vmCloneBody["quiesce"] != true {
		t.Fatalf("unexpected VM clone payload: %#v", vmCloneBody)
	}
	if keys := toSlice(vmCloneBody["ssh_key_ids"]); len(keys) != 1 || toString(keys[0]) != keyID {
		t.Fatalf("VM clone ssh_key_ids = %#v", vmCloneBody["ssh_key_ids"])
	}
	wantSnapshotCloneKeys := []string{"name", "network_id", "offering_id", "ssh_key_ids"}
	if got := sortedKeys(snapshotCloneBody); !reflect.DeepEqual(got, wantSnapshotCloneKeys) {
		t.Fatalf("snapshot clone payload keys = %v, want %v", got, wantSnapshotCloneKeys)
	}

	// Unsupported launch attributes must be rejected instead of silently dropped.
	badClone := schema.TestResourceDataRaw(t, vmRes.Schema, map[string]any{
		"project_id":      projectID,
		"name":            "bad-clone",
		"source_vm_id":    srcVMID,
		"root_disk_bytes": 21474836480,
	})
	if diags := vmRes.CreateContext(ctx, badClone, client); !diags.HasError() || !strings.Contains(diags[0].Summary, "root_disk_bytes is not supported") {
		t.Fatalf("expected unsupported clone attribute error, got %v", diags)
	}
	badSnapshot := schema.TestResourceDataRaw(t, vmRes.Schema, map[string]any{
		"project_id":         projectID,
		"name":               "bad-snap-clone",
		"source_snapshot_id": snapID,
		"include_volumes":    true,
	})
	if diags := vmRes.CreateContext(ctx, badSnapshot, client); !diags.HasError() || !strings.Contains(diags[0].Summary, "include_volumes is not supported") {
		t.Fatalf("expected snapshot include_volumes error, got %v", diags)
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
	if got := t1.Get("format").(string); got != "firecracker_ext4" {
		t.Fatalf("template derived format = %q, want firecracker_ext4", got)
	}
	if got := t1.Get("architecture").(string); got != "arm64" {
		t.Fatalf("template derived architecture = %q, want arm64", got)
	}
	if got := t1.Get("firmware").(string); got != "uefi" {
		t.Fatalf("template derived firmware = %q, want uefi", got)
	}
	if !t1.Get("tpm_enabled").(bool) {
		t.Fatalf("template derived tpm_enabled = false, want true")
	}

	t2 := schema.TestResourceDataRaw(t, tplRes.Schema, map[string]any{
		"project_id":         projectID,
		"name":               "tpl-from-snap",
		"source_snapshot_id": snapID,
		"architecture":       "arm64",
		"minimum_cpus":       2,
	})
	if diags := tplRes.CreateContext(ctx, t2, client); diags.HasError() {
		t.Fatalf("Template from snapshot create: %v", diags)
	}
	if t2.Id() != snapTplID || t2.Get("state").(string) != "ready" {
		t.Fatalf("unexpected template from snapshot state id=%q state=%q", t2.Id(), t2.Get("state"))
	}

	mu.Lock()
	vmExportBody := requestBodies["vm_export"]
	snapshotExportBody := requestBodies["snapshot_export"]
	mu.Unlock()
	if got := sortedKeys(vmExportBody); !reflect.DeepEqual(got, []string{"name"}) {
		t.Fatalf("VM template export payload keys = %v, want [name]", got)
	}
	if got := sortedKeys(snapshotExportBody); !reflect.DeepEqual(got, []string{"architecture", "minimum_cpus", "name"}) {
		t.Fatalf("snapshot template export payload keys = %v", got)
	}
	minCPUs, err := toInt64(snapshotExportBody["minimum_cpus"])
	if snapshotExportBody["architecture"] != "arm64" || err != nil || minCPUs != 2 {
		t.Fatalf("unexpected snapshot template export payload: %#v", snapshotExportBody)
	}

	for name, cfg := range map[string]map[string]any{
		"format": {
			"project_id": projectID, "name": "bad-format", "source_vm_id": srcVMID, "format": "raw",
		},
		"firmware": {
			"project_id": projectID, "name": "bad-firmware", "source_vm_id": srcVMID, "firmware": "bios",
		},
		"tpm_enabled": {
			"project_id": projectID, "name": "bad-tpm", "source_vm_id": srcVMID, "tpm_enabled": true,
		},
	} {
		bad := schema.TestResourceDataRaw(t, tplRes.Schema, cfg)
		if diags := tplRes.CreateContext(ctx, bad, client); !diags.HasError() || !strings.Contains(diags[0].Summary, name+" is derived") {
			t.Fatalf("expected derived %s export error, got %v", name, diags)
		}
	}

	// Image imports omit format/architecture unless configured and accept the
	// backend defaults without drift.
	t3 := schema.TestResourceDataRaw(t, tplRes.Schema, map[string]any{
		"name":                 "imported",
		"image_ref":            "ubuntu:24.04",
		"os_type":              "linux",
		"minimum_cpus":         1,
		"minimum_memory_bytes": 1073741824,
		"source_url":           "https://example.com/ubuntu.raw",
	})
	if diags := tplRes.CreateContext(ctx, t3, client); diags.HasError() {
		t.Fatalf("Template import create: %v", diags)
	}
	mu.Lock()
	importBody := requestBodies["template_import"]
	mu.Unlock()
	if _, ok := importBody["format"]; ok {
		t.Fatalf("template import unexpectedly sent format: %#v", importBody)
	}
	if _, ok := importBody["architecture"]; ok {
		t.Fatalf("template import unexpectedly sent architecture: %#v", importBody)
	}
	if t3.Get("format").(string) != "raw" || t3.Get("architecture").(string) != "amd64" {
		t.Fatalf("unexpected imported template defaults format=%q architecture=%q", t3.Get("format"), t3.Get("architecture"))
	}
}

func TestVMNormalCreateSkipsCloneOnlyFields(t *testing.T) {
	const (
		projectID = "11111111-1111-4111-8111-111111111111"
		vmID      = "22222222-2222-4222-8222-222222222222"
		tplID     = "33333333-3333-4333-8333-333333333333"
		offID     = "44444444-4444-4444-8444-444444444444"
	)
	base := "/api/v1/projects/" + projectID
	var mu sync.Mutex
	var createBody map[string]any
	vm := map[string]any{
		"id": vmID, "project_id": projectID, "name": "vm", "template_id": tplID, "offering_id": offID,
		"runtime": "libvirt", "state": "stopped", "cpus": 1, "memory_bytes": 1073741824,
		"root_disk_bytes": 10737418240, "created_at": "2027-01-01T00:00:00Z",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == base+"/vms":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			createBody = body
			mu.Unlock()
			if _, ok := body["include_volumes"]; ok {
				writeProblem(w, http.StatusBadRequest, "unexpected field \"include_volumes\"")
				return
			}
			if _, ok := body["quiesce"]; ok {
				writeProblem(w, http.StatusBadRequest, "unexpected field \"quiesce\"")
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]any{"vm": vm, "job_id": "job-create"})
		case r.Method == http.MethodGet && r.URL.Path == base+"/vms":
			writeJSON(w, http.StatusOK, map[string]any{"vms": []any{vm}})
		default:
			writeProblem(w, http.StatusNotFound, "not found")
		}
	}))
	defer srv.Close()
	client, err := NewClient(ClientConfig{Endpoint: srv.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	res := resourceVM()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":      projectID,
		"name":            "vm",
		"template_id":     tplID,
		"offering_id":     offID,
		"include_volumes": true,
		"quiesce":         true,
	})
	if diags := res.CreateContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("normal VM create: %v", diags)
	}
	mu.Lock()
	body := createBody
	mu.Unlock()
	if body == nil {
		t.Fatal("expected create request")
	}
	if _, ok := body["include_volumes"]; ok {
		t.Fatalf("normal create included include_volumes: %#v", body)
	}
	if _, ok := body["quiesce"]; ok {
		t.Fatalf("normal create included quiesce: %#v", body)
	}
}

func TestVMCloneCustomizeDiffSkipsUpdate(t *testing.T) {
	const (
		projectID = "11111111-1111-4111-8111-111111111111"
		vmID      = "22222222-2222-4222-8222-222222222222"
		srcVMID   = "33333333-3333-4333-8333-333333333333"
		offOld    = "44444444-4444-4444-8444-444444444444"
		offNew    = "55555555-5555-4555-8555-555555555555"
	)
	res := resourceVM()

	// Create-time diff with clone source and launch-only field must fail.
	_, err := res.SimpleDiff(context.Background(), nil, terraform.NewResourceConfigRaw(map[string]any{
		"project_id":      projectID,
		"name":            "bad-clone",
		"source_vm_id":    srcVMID,
		"root_disk_bytes": 21474836480,
	}), nil)
	if err == nil || !strings.Contains(err.Error(), "root_disk_bytes is not supported") {
		t.Fatalf("expected create-time CustomizeDiff error, got %v", err)
	}

	// Update-time diff on an existing cloned VM with root_disk_bytes in state
	// must NOT fail when resizing offering_id.
	state := &terraform.InstanceState{
		ID: vmID,
		Attributes: map[string]string{
			"id":              vmID,
			"project_id":      projectID,
			"name":            "cloned-vm",
			"source_vm_id":    srcVMID,
			"offering_id":     offOld,
			"root_disk_bytes": "21474836480",
		},
	}
	diff, err := res.SimpleDiff(context.Background(), state, terraform.NewResourceConfigRaw(map[string]any{
		"project_id":   projectID,
		"name":         "cloned-vm",
		"source_vm_id": srcVMID,
		"offering_id":  offNew,
	}), nil)
	if err != nil {
		t.Fatalf("expected update-time CustomizeDiff to pass, got %v", err)
	}
	if diff == nil || diff.Attributes["offering_id"] == nil || diff.Attributes["offering_id"].New != offNew {
		t.Fatalf("expected offering_id diff to %s, got %#v", offNew, diff)
	}
}
