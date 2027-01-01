package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func testProviderClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func TestTemplateResourceWaitsForURLImport(t *testing.T) {
	templateID := "00000000-0000-4000-8000-000000000801"
	var mu sync.Mutex
	polls := 0
	var createPayload map[string]any
	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer lve_ak_test" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"status": 401})
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/templates":
			mu.Lock()
			_ = json.NewDecoder(r.Body).Decode(&createPayload)
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{"template": map[string]any{"id": templateID, "name": "img", "image_ref": "local://img", "os_type": "linux", "format": "raw", "minimum_cpus": 1, "minimum_memory_bytes": 1073741824, "state": "preparing"}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/templates":
			mu.Lock()
			polls++
			state := "preparing"
			if polls >= 2 {
				state = "ready"
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"templates": []any{map[string]any{"id": templateID, "name": "img", "image_ref": "local://img", "os_type": "linux", "format": "raw", "minimum_cpus": 1, "minimum_memory_bytes": 1073741824, "state": state, "raw_size_bytes": 4096, "raw_sha256": strings.Repeat("ab", 32)}}})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))
	resource := resourceTemplate()
	d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"name":                 "img",
		"image_ref":            "local://img",
		"os_type":              "linux",
		"minimum_cpus":         1,
		"minimum_memory_bytes": 1073741824,
		"source_url":           "https://objects.example.com/image.raw?sig=secret",
		"source_sha256":        strings.Repeat("ab", 32),
	})
	diags := resource.CreateContext(context.Background(), d, client)
	if diags.HasError() {
		t.Fatalf("template create diagnostics: %v", diags)
	}
	if got := d.Get("state"); got != "ready" {
		t.Fatalf("template state=%v, want ready", got)
	}
	if got := d.Get("source_url"); got != "https://objects.example.com/image.raw?sig=secret" {
		t.Fatalf("source_url state=%v", got)
	}
	if createPayload["source_url"] != "https://objects.example.com/image.raw?sig=secret" || createPayload["source_sha256"] != strings.Repeat("ab", 32) {
		t.Fatalf("create payload=%v", createPayload)
	}
	if polls < 2 {
		t.Fatalf("provider did not poll preparing state: polls=%d", polls)
	}

	failingClient := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writeJSON(w, http.StatusCreated, map[string]any{"template": map[string]any{"id": templateID, "name": "img", "image_ref": "local://img", "os_type": "linux", "format": "raw", "minimum_cpus": 1, "minimum_memory_bytes": 1073741824, "state": "preparing"}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"templates": []any{map[string]any{"id": templateID, "name": "img", "image_ref": "local://img", "os_type": "linux", "format": "raw", "minimum_cpus": 1, "minimum_memory_bytes": 1073741824, "state": "error", "import_error": "template image SHA-256 checksum does not match"}}})
	}))
	failing := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"name":                 "img",
		"image_ref":            "local://img",
		"os_type":              "linux",
		"minimum_cpus":         1,
		"minimum_memory_bytes": 1073741824,
		"source_url":           "https://objects.example.com/image.raw",
	})
	diags = resource.CreateContext(context.Background(), failing, failingClient)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "checksum") {
		t.Fatalf("template import error diagnostics=%v, want checksum detail", diags)
	}
	if failing.Id() != templateID || !strings.Contains(diags[0].Summary, templateID) {
		t.Fatalf("failed template create id=%q diagnostics=%v, want retained id %q", failing.Id(), diags, templateID)
	}
}

func TestVolumeResourceCloneAndAsyncAttachWait(t *testing.T) {
	projectID := "00000000-0000-4000-8000-000000000810"
	zoneID := "00000000-0000-4000-8000-000000000811"
	poolID := "00000000-0000-4000-8000-000000000812"
	snapshotID := "00000000-0000-4000-8000-000000000813"
	volumeID := "00000000-0000-4000-8000-000000000814"
	vmID := "00000000-0000-4000-8000-000000000815"
	var mu sync.Mutex
	var createPayload map[string]any
	volumeState := "creating"
	volumeAttached := false
	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		basePath := "/api/v1/projects/" + projectID + "/volumes"
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePath:
			_ = json.NewDecoder(r.Body).Decode(&createPayload)
			writeJSON(w, http.StatusCreated, map[string]any{"volume": map[string]any{"id": volumeID, "project_id": projectID, "zone_id": zoneID, "storage_pool_id": poolID, "name": "clone", "size_bytes": 2147483648, "format": "raw", "state": "creating"}})
		case r.Method == http.MethodPost && r.URL.Path == basePath+"/"+volumeID+"/attach":
			volumeState = "attaching"
			volumeAttached = true
			writeJSON(w, http.StatusOK, map[string]any{"volume": map[string]any{"id": volumeID, "project_id": projectID, "zone_id": zoneID, "storage_pool_id": poolID, "name": "clone", "size_bytes": 2147483648, "format": "raw", "state": "attaching", "attached_vm_id": vmID, "device_name": "vdb"}})
		case r.Method == http.MethodGet && r.URL.Path == basePath:
			state := volumeState
			if state == "creating" {
				volumeState = "available"
			}
			obj := map[string]any{"id": volumeID, "project_id": projectID, "zone_id": zoneID, "storage_pool_id": poolID, "name": "clone", "size_bytes": 2147483648, "format": "raw", "state": state}
			if volumeAttached && state == "attaching" {
				volumeState = "attached"
			} else if volumeAttached {
				obj["state"] = "attached"
				obj["attached_vm_id"] = vmID
				obj["device_name"] = "vdb"
			}
			writeJSON(w, http.StatusOK, map[string]any{"volumes": []any{obj}})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))
	resource := resourceVolume()
	d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"project_id":         projectID,
		"name":               "clone",
		"source_snapshot_id": snapshotID,
		"size_bytes":         2147483648,
		"format":             "raw",
		"vm_id":              vmID,
		"device_name":        "vdb",
	})
	diags := resource.CreateContext(context.Background(), d, client)
	if diags.HasError() {
		t.Fatalf("volume clone create diagnostics: %v", diags)
	}
	if createPayload["source_snapshot_id"] != snapshotID {
		t.Fatalf("create payload missing source_snapshot_id: %v", createPayload)
	}
	if _, ok := createPayload["zone_id"]; ok {
		t.Fatalf("create payload unexpectedly sent zone_id: %v", createPayload)
	}
	if got := d.Get("state"); got != "attached" {
		t.Fatalf("volume state=%v, want attached", got)
	}
	if got := d.Get("attached_vm_id"); got != vmID || d.Get("vm_id") != vmID {
		t.Fatalf("attached vm=%v/%v, want %s", d.Get("attached_vm_id"), d.Get("vm_id"), vmID)
	}
}

func TestVolumeAndVMSnapshotResourcesWaitAndDelete(t *testing.T) {
	projectID := "00000000-0000-4000-8000-000000000820"
	volumeID := "00000000-0000-4000-8000-000000000821"
	volSnapshotID := "00000000-0000-4000-8000-000000000822"
	vmID := "00000000-0000-4000-8000-000000000823"
	vmSnapshotID := "00000000-0000-4000-8000-000000000824"
	var mu sync.Mutex
	deleted := map[string]bool{}
	readyPolls := map[string]int{}
	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/volume-snapshots":
			writeJSON(w, http.StatusCreated, map[string]any{"snapshot": map[string]any{"id": volSnapshotID, "project_id": projectID, "volume_id": volumeID, "name": "snap", "size_bytes": 1073741824, "format": "raw", "host_id": "00000000-0000-4000-8000-000000000825", "storage_pool_id": "00000000-0000-4000-8000-000000000826", "state": "creating"}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/volume-snapshots":
			items := []any{}
			if !deleted["vol"] {
				readyPolls["vol"]++
				state := "creating"
				if readyPolls["vol"] >= 2 {
					state = "ready"
				}
				items = append(items, map[string]any{"id": volSnapshotID, "project_id": projectID, "volume_id": volumeID, "name": "snap", "size_bytes": 1073741824, "format": "raw", "state": state})
			}
			writeJSON(w, http.StatusOK, map[string]any{"snapshots": items})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/"+projectID+"/volume-snapshots/"+volSnapshotID:
			deleted["vol"] = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/vm-snapshots":
			writeJSON(w, http.StatusCreated, map[string]any{"snapshot": map[string]any{"id": vmSnapshotID, "project_id": projectID, "vm_id": vmID, "name": "vmsnap", "include_memory": false, "quiesce": true, "size_bytes": 2147483648, "state": "creating"}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/vm-snapshots":
			items := []any{}
			if !deleted["vm"] {
				readyPolls["vm"]++
				state := "creating"
				if readyPolls["vm"] >= 2 {
					state = "ready"
				}
				items = append(items, map[string]any{"id": vmSnapshotID, "project_id": projectID, "vm_id": vmID, "name": "vmsnap", "include_memory": false, "quiesce": true, "size_bytes": 2147483648, "state": state, "disks": []any{map[string]any{"kind": "root", "disk_id": "00000000-0000-4000-8000-000000000827", "format": "qcow2", "size_bytes": 2147483648, "storage_pool_id": "00000000-0000-4000-8000-000000000826"}}})
			}
			writeJSON(w, http.StatusOK, map[string]any{"snapshots": items})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/"+projectID+"/vm-snapshots/"+vmSnapshotID:
			deleted["vm"] = true
			w.WriteHeader(http.StatusNoContent)
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))

	volResource := resourceVolumeSnapshot()
	volData := schema.TestResourceDataRaw(t, volResource.Schema, map[string]any{
		"project_id": projectID,
		"volume_id":  volumeID,
		"name":       "snap",
	})
	if diags := volResource.CreateContext(context.Background(), volData, client); diags.HasError() {
		t.Fatalf("volume snapshot create diagnostics: %v", diags)
	}
	if volData.Get("state") != "ready" || volData.Id() != volSnapshotID || volData.Get("format") != "raw" {
		t.Fatalf("volume snapshot state=%v id=%s format=%v", volData.Get("state"), volData.Id(), volData.Get("format"))
	}
	if diags := volResource.DeleteContext(context.Background(), volData, client); diags.HasError() {
		t.Fatalf("volume snapshot delete diagnostics: %v", diags)
	}

	vmResource := resourceVMSnapshot()
	vmData := schema.TestResourceDataRaw(t, vmResource.Schema, map[string]any{
		"project_id": projectID,
		"vm_id":      vmID,
		"name":       "vmsnap",
		"quiesce":    true,
	})
	if diags := vmResource.CreateContext(context.Background(), vmData, client); diags.HasError() {
		t.Fatalf("VM snapshot create diagnostics: %v", diags)
	}
	if vmData.Get("state") != "ready" || vmData.Id() != vmSnapshotID {
		t.Fatalf("VM snapshot state=%v id=%s", vmData.Get("state"), vmData.Id())
	}
	disks, ok := vmData.Get("disks").([]any)
	if !ok || len(disks) != 1 {
		t.Fatalf("VM snapshot disks=%v", vmData.Get("disks"))
	}
	if diags := vmResource.DeleteContext(context.Background(), vmData, client); diags.HasError() {
		t.Fatalf("VM snapshot delete diagnostics: %v", diags)
	}
}

func TestWaitForListedDeletionReturnsErrorOnErrorState(t *testing.T) {
	projectID := "00000000-0000-4000-8000-000000000830"
	snapID := "00000000-0000-4000-8000-000000000831"
	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"snapshots": []any{
				map[string]any{"id": snapID, "state": "error", "error": "host failed to unlink snapshot"},
			}})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))
	err := waitForListedDeletion(context.Background(), client, "/api/v1/projects/"+projectID+"/volume-snapshots", "snapshots", snapID)
	if err == nil || !strings.Contains(err.Error(), "host failed to unlink snapshot") {
		t.Fatalf("waitForListedDeletion err=%v, want error containing failure detail", err)
	}
}

func TestVolumeAttachDetachResizeRevertReturnsError(t *testing.T) {
	projectID := "00000000-0000-4000-8000-000000000840"
	volumeID := "00000000-0000-4000-8000-000000000841"
	vmID := "00000000-0000-4000-8000-000000000842"
	basePath := "/api/v1/projects/" + projectID + "/volumes"

	// 1. Attach reverts to available with empty attached_vm_id.
	attachRevertClient := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePath:
			writeJSON(w, http.StatusCreated, map[string]any{"volume": map[string]any{"id": volumeID, "project_id": projectID, "name": "v1", "size_bytes": 1073741824, "format": "raw", "state": "available"}})
		case r.Method == http.MethodPost && r.URL.Path == basePath+"/"+volumeID+"/attach":
			writeJSON(w, http.StatusOK, map[string]any{"volume": map[string]any{"id": volumeID, "project_id": projectID, "name": "v1", "size_bytes": 1073741824, "format": "raw", "state": "attaching"}})
		case r.Method == http.MethodGet && r.URL.Path == basePath:
			writeJSON(w, http.StatusOK, map[string]any{"volumes": []any{map[string]any{"id": volumeID, "project_id": projectID, "name": "v1", "size_bytes": 1073741824, "format": "raw", "state": "available", "attached_vm_id": ""}}})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))
	res := resourceVolume()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id": projectID,
		"name":       "v1",
		"size_bytes": 1073741824,
		"vm_id":      vmID,
	})
	diags := res.CreateContext(context.Background(), d, attachRevertClient)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "attach failed") {
		t.Fatalf("expected attach revert error, got %v", diags)
	}
	if d.Get("attached_vm_id") != "" || d.Get("state") != "available" {
		t.Fatalf("expected state refreshed on failed createCustom, got state=%v attached_vm_id=%v", d.Get("state"), d.Get("attached_vm_id"))
	}

	// 2. Detach reverts to attached during delete.
	detachRevertClient := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePath+"/"+volumeID+"/detach":
			writeJSON(w, http.StatusOK, map[string]any{"volume": map[string]any{"id": volumeID, "project_id": projectID, "name": "v1", "size_bytes": 1073741824, "format": "raw", "state": "detaching", "attached_vm_id": vmID}})
		case r.Method == http.MethodGet && r.URL.Path == basePath:
			writeJSON(w, http.StatusOK, map[string]any{"volumes": []any{map[string]any{"id": volumeID, "project_id": projectID, "name": "v1", "size_bytes": 1073741824, "format": "raw", "state": "attached", "attached_vm_id": vmID}}})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))
	delData := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":     projectID,
		"name":           "v1",
		"size_bytes":     1073741824,
		"attached_vm_id": vmID,
	})
	delData.SetId(volumeID)
	diags = res.DeleteContext(context.Background(), delData, detachRevertClient)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "detach before delete failed") {
		t.Fatalf("expected detach revert error, got %v", diags)
	}
}

func TestAutoScaleGroupCreateDisabledCallsScale(t *testing.T) {
	projectID := "00000000-0000-4000-8000-000000000850"
	groupID := "00000000-0000-4000-8000-000000000851"
	var mu sync.Mutex
	scaleCalled := false
	state := "enabled"
	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		basePath := "/api/v1/projects/" + projectID + "/autoscale-groups"
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePath:
			writeJSON(w, http.StatusCreated, map[string]any{"autoscale_group": map[string]any{"id": groupID, "project_id": projectID, "name": "asg", "template_id": "t1", "offering_id": "o1", "state": state}})
		case r.Method == http.MethodPost && r.URL.Path == basePath+"/"+groupID+"/scale":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["state"] == "disabled" {
				scaleCalled = true
				state = "disabled"
			}
			writeJSON(w, http.StatusOK, map[string]any{"autoscale_group": map[string]any{"id": groupID, "project_id": projectID, "name": "asg", "template_id": "t1", "offering_id": "o1", "state": state}})
		case r.Method == http.MethodGet && r.URL.Path == basePath:
			writeJSON(w, http.StatusOK, map[string]any{"autoscale_groups": []any{map[string]any{"id": groupID, "project_id": projectID, "name": "asg", "template_id": "t1", "offering_id": "o1", "state": state}}})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))
	res := resourceAutoScaleGroup()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":  projectID,
		"name":        "asg",
		"template_id": "t1",
		"offering_id": "o1",
		"state":       "disabled",
	})
	if diags := res.CreateContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("autoscale group create diagnostics: %v", diags)
	}
	if !scaleCalled || d.Get("state") != "disabled" {
		t.Fatalf("expected /scale to disable new group: scaleCalled=%t state=%v", scaleCalled, d.Get("state"))
	}
}

func TestVMCreateWaitsForProvisioningAndError(t *testing.T) {
	origInterval := waitPollInterval
	waitPollInterval = time.Millisecond
	t.Cleanup(func() { waitPollInterval = origInterval })

	projectID := "00000000-0000-4000-8000-000000000860"
	vmID := "00000000-0000-4000-8000-000000000861"
	hostID := "00000000-0000-4000-8000-000000000862"
	templateID := "00000000-0000-4000-8000-000000000863"
	offeringID := "00000000-0000-4000-8000-000000000864"
	basePath := "/api/v1/projects/" + projectID + "/vms"

	// 1. queued -> provisioning -> stopped populates host_id and state.
	var mu sync.Mutex
	poll := 0
	okClient := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePath:
			writeJSON(w, http.StatusAccepted, map[string]any{
				"vm":     map[string]any{"id": vmID, "project_id": projectID, "name": "vm-ok", "template_id": templateID, "offering_id": offeringID, "state": "queued"},
				"job_id": "job-ok",
			})
		case r.Method == http.MethodGet && r.URL.Path == basePath:
			poll++
			state := "provisioning"
			h := ""
			if poll >= 2 {
				state = "stopped"
				h = hostID
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"vms": []any{map[string]any{"id": vmID, "project_id": projectID, "name": "vm-ok", "template_id": templateID, "offering_id": offeringID, "state": state, "host_id": h}},
			})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))

	res := resourceVM()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":  projectID,
		"name":        "vm-ok",
		"template_id": templateID,
		"offering_id": offeringID,
	})
	if diags := res.CreateContext(context.Background(), d, okClient); diags.HasError() {
		t.Fatalf("vm create diagnostics: %v", diags)
	}
	if d.Get("state") != "stopped" || d.Get("host_id") != hostID || poll < 2 {
		t.Fatalf("expected settled VM state=stopped host_id=%s polls>=2, got state=%v host_id=%v polls=%d", hostID, d.Get("state"), d.Get("host_id"), poll)
	}

	// 2. queued -> error returns failure diagnostic.
	errClient := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePath:
			writeJSON(w, http.StatusAccepted, map[string]any{
				"vm":     map[string]any{"id": vmID, "project_id": projectID, "name": "vm-err", "template_id": templateID, "offering_id": offeringID, "state": "queued"},
				"job_id": "job-err",
			})
		case r.Method == http.MethodGet && r.URL.Path == basePath:
			writeJSON(w, http.StatusOK, map[string]any{
				"vms": []any{map[string]any{"id": vmID, "project_id": projectID, "name": "vm-err", "template_id": templateID, "offering_id": offeringID, "state": "error", "error": "disk clone failed"}},
			})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))
	dErr := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"project_id":  projectID,
		"name":        "vm-err",
		"template_id": templateID,
		"offering_id": offeringID,
	})
	diags := res.CreateContext(context.Background(), dErr, errClient)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "failed to provision") || !strings.Contains(diags[0].Summary, "disk clone failed") {
		t.Fatalf("expected VM create error diagnostic with detail, got %v", diags)
	}
}

func TestVolumeDeviceNameOptionalComputed(t *testing.T) {
	res := resourceVolume()
	devSchema := res.Schema["device_name"]
	if devSchema == nil || !devSchema.Optional || !devSchema.Computed {
		t.Fatalf("expected latticeve_volume.device_name to be Optional and Computed, got %#v", devSchema)
	}
}

func TestWaitersRespectCallerDeadline(t *testing.T) {
	origInterval := waitPollInterval
	waitPollInterval = 5 * time.Millisecond
	t.Cleanup(func() { waitPollInterval = origInterval })

	longDeadline := time.Now().Add(2 * time.Hour)
	longCtx, longCancel := context.WithDeadline(context.Background(), longDeadline)
	defer longCancel()
	gotCtx, gotCancel := withDefaultWaitTimeout(longCtx)
	defer gotCancel()
	if gotDeadline, ok := gotCtx.Deadline(); !ok || !gotDeadline.Equal(longDeadline) {
		t.Fatalf("expected caller deadline %v to be preserved, got %v (ok=%v)", longDeadline, gotDeadline, ok)
	}

	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list":
			writeJSON(w, http.StatusOK, map[string]any{"items": []any{map[string]any{"id": "1", "state": "creating"}}})
		case "/single":
			writeJSON(w, http.StatusOK, map[string]any{"item": map[string]any{"id": "1", "state": "deleting"}})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))

	shortCtx, shortCancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer shortCancel()
	if _, err := waitForListedState(shortCtx, client, "/list", "items", "1", func(map[string]any) (bool, error) { return false, nil }); err == nil || !strings.Contains(err.Error(), "deadline exceeded") {
		t.Fatalf("waitForListedState err=%v, want deadline exceeded", err)
	}

	shortCtx2, shortCancel2 := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer shortCancel2()
	if err := waitForListedDeletion(shortCtx2, client, "/list", "items", "1"); err == nil || !strings.Contains(err.Error(), "deadline exceeded") {
		t.Fatalf("waitForListedDeletion err=%v, want deadline exceeded", err)
	}

	shortCtx3, shortCancel3 := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer shortCancel3()
	if err := waitForSingleDeletion(shortCtx3, client, "/single", "item", "1"); err == nil || !strings.Contains(err.Error(), "deadline exceeded") {
		t.Fatalf("waitForSingleDeletion err=%v, want deadline exceeded", err)
	}
}

func TestLongRunningResourcesHaveTimeouts(t *testing.T) {
	prov := Provider()
	cases := []struct {
		name           string
		create, update time.Duration
		del            time.Duration
	}{
		{"latticeve_vm", 30 * time.Minute, 30 * time.Minute, 20 * time.Minute},
		{"latticeve_k3s_cluster", 45 * time.Minute, 45 * time.Minute, 30 * time.Minute},
		{"latticeve_k3s_node_pool", 30 * time.Minute, 30 * time.Minute, 20 * time.Minute},
		{"latticeve_iso", 45 * time.Minute, 0, 15 * time.Minute},
		{"latticeve_vpc", 0, 0, 15 * time.Minute},
		{"latticeve_network", 0, 0, 15 * time.Minute},
		{"latticeve_volume", 30 * time.Minute, 30 * time.Minute, 20 * time.Minute},
		{"latticeve_volume_snapshot", 30 * time.Minute, 0, 20 * time.Minute},
		{"latticeve_vm_snapshot", 30 * time.Minute, 0, 20 * time.Minute},
		{"latticeve_template", 45 * time.Minute, 0, 15 * time.Minute},
	}
	for _, tc := range cases {
		res := prov.ResourcesMap[tc.name]
		if res == nil || res.Timeouts == nil {
			t.Fatalf("%s missing Timeouts block", tc.name)
		}
		if tc.create > 0 && (res.Timeouts.Create == nil || *res.Timeouts.Create != tc.create) {
			t.Fatalf("%s Create timeout = %v, want %v", tc.name, res.Timeouts.Create, tc.create)
		}
		if tc.update > 0 && (res.Timeouts.Update == nil || *res.Timeouts.Update != tc.update) {
			t.Fatalf("%s Update timeout = %v, want %v", tc.name, res.Timeouts.Update, tc.update)
		}
		if tc.del > 0 && (res.Timeouts.Delete == nil || *res.Timeouts.Delete != tc.del) {
			t.Fatalf("%s Delete timeout = %v, want %v", tc.name, res.Timeouts.Delete, tc.del)
		}
	}
}
