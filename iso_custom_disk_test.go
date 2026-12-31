package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestISOSecondaryStorageAndCustomDiskVM(t *testing.T) {
	const (
		projectID  = "11111111-1111-4111-8111-111111111111"
		offeringID = "22222222-2222-4222-8222-222222222222"
		isoFileID  = "33333333-3333-4333-8333-333333333333"
		isoURLID   = "44444444-4444-4444-8444-444444444444"
		vmID       = "55555555-5555-4555-8555-555555555555"
		jobID      = "66666666-6666-4666-8666-666666666666"
	)

	origPoll := waitPollInterval
	waitPollInterval = 10 * time.Millisecond
	t.Cleanup(func() { waitPollInterval = origPoll })

	// Create a local ISO file inside cwd so openTemplateImageFile accepts it.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmpDir, err := os.MkdirTemp(cwd, "tf-iso-test-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmpDir) })
	isoBytes := []byte("CD001-latticeve-test-installer-iso")
	isoRelPath := filepath.Join(filepath.Base(tmpDir), "installer.iso")
	if err := os.WriteFile(filepath.Join(cwd, isoRelPath), isoBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(isoBytes)
	wantDigest := hex.EncodeToString(sum[:])

	var mu sync.Mutex
	var uploadedBytes []byte
	var createISOPayloads []map[string]any
	var createVMPayload map[string]any
	urlPolls := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/isos":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			createISOPayloads = append(createISOPayloads, body)
			mu.Unlock()
			if body["upload_pending"] == true {
				writeJSON(w, http.StatusCreated, map[string]any{
					"iso": map[string]any{
						"id":           isoFileID,
						"project_id":   projectID,
						"name":         body["name"],
						"os_type":      "windows",
						"architecture": "amd64",
						"bootable":     true,
						"state":        "preparing",
						"stored":       false,
					},
				})
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{
				"iso": map[string]any{
					"id":           isoURLID,
					"project_id":   projectID,
					"name":         body["name"],
					"os_type":      "freebsd",
					"architecture": "amd64",
					"bootable":     true,
					"state":        "preparing",
					"importing":    true,
					"stored":       false,
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/isos/"+isoFileID+"/import":
			raw, _ := io.ReadAll(r.Body)
			mu.Lock()
			uploadedBytes = raw
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{
				"iso_id":     isoFileID,
				"size_bytes": len(raw),
				"raw_sha256": wantDigest,
				"stored":     true,
				"state":      "ready",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/isos":
			mu.Lock()
			urlPolls++
			urlState := "preparing"
			urlStored := false
			if urlPolls >= 2 {
				urlState = "ready"
				urlStored = true
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{
				"isos": []any{
					map[string]any{
						"id":           isoFileID,
						"project_id":   projectID,
						"name":         "win-iso",
						"os_type":      "windows",
						"architecture": "amd64",
						"bootable":     true,
						"size_bytes":   len(isoBytes),
						"raw_sha256":   wantDigest,
						"stored":       true,
						"state":        "ready",
					},
					map[string]any{
						"id":           isoURLID,
						"project_id":   projectID,
						"name":         "opnsense-iso",
						"os_type":      "freebsd",
						"architecture": "amd64",
						"bootable":     true,
						"size_bytes":   1048576,
						"raw_sha256":   wantDigest,
						"stored":       urlStored,
						"state":        urlState,
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/vms":
			_ = json.NewDecoder(r.Body).Decode(&createVMPayload)
			writeJSON(w, http.StatusAccepted, map[string]any{
				"job_id": jobID,
				"vm": map[string]any{
					"id":              vmID,
					"project_id":      projectID,
					"name":            createVMPayload["name"],
					"iso_id":          isoFileID,
					"offering_id":     offeringID,
					"runtime":         "libvirt",
					"state":           "creating",
					"cpus":            2,
					"memory_bytes":    4294967296,
					"root_disk_bytes": 64424509440,
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/vms":
			writeJSON(w, http.StatusOK, map[string]any{
				"vms": []any{
					map[string]any{
						"id":              vmID,
						"project_id":      projectID,
						"name":            "win-install",
						"iso_id":          isoFileID,
						"offering_id":     offeringID,
						"runtime":         "libvirt",
						"state":           "running",
						"cpus":            2,
						"memory_bytes":    4294967296,
						"root_disk_bytes": 64424509440,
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

	// 1. ISO via local image_file upload.
	isoRes := resourceISO()
	dFile := schema.TestResourceDataRaw(t, isoRes.Schema, map[string]any{
		"project_id": projectID,
		"name":       "win-iso",
		"image_file": isoRelPath,
		"os_type":    "windows",
		"bootable":   true,
	})
	if diags := isoRes.CreateContext(ctx, dFile, client); diags.HasError() {
		t.Fatalf("create ISO image_file failed: %v", diags)
	}
	if dFile.Id() != isoFileID {
		t.Fatalf("expected ISO ID %s, got %s", isoFileID, dFile.Id())
	}
	if string(uploadedBytes) != string(isoBytes) {
		t.Fatalf("uploaded ISO bytes mismatch: got %q", string(uploadedBytes))
	}
	if got := dFile.Get("raw_sha256").(string); got != wantDigest {
		t.Fatalf("expected raw_sha256=%s, got %s", wantDigest, got)
	}
	if !dFile.Get("stored").(bool) {
		t.Fatalf("expected stored=true")
	}

	// 2. ISO via HTTPS source_url (waits until state=ready).
	dURL := schema.TestResourceDataRaw(t, isoRes.Schema, map[string]any{
		"project_id": projectID,
		"name":       "opnsense-iso",
		"source_url": "https://mirror.example.org/opnsense.iso",
		"os_type":    "freebsd",
	})
	if diags := isoRes.CreateContext(ctx, dURL, client); diags.HasError() {
		t.Fatalf("create ISO source_url failed: %v", diags)
	}
	if dURL.Id() != isoURLID || dURL.Get("state").(string) != "ready" {
		t.Fatalf("expected URL ISO ready, got id=%s state=%s", dURL.Id(), dURL.Get("state"))
	}

	// 3. VM from iso_id with custom 60 GiB root_disk_bytes and an additional 20 GiB data_disk.
	vmRes := resourceVM()
	const custom60GiB = 60 * 1024 * 1024 * 1024
	const data20GiB = 20 * 1024 * 1024 * 1024
	dVM := schema.TestResourceDataRaw(t, vmRes.Schema, map[string]any{
		"project_id":      projectID,
		"name":            "win-install",
		"iso_id":          isoFileID,
		"offering_id":     offeringID,
		"root_disk_bytes": custom60GiB,
		"data_disk": []any{
			map[string]any{
				"name":       "win-data",
				"size_bytes": data20GiB,
				"format":     "qcow2",
			},
		},
	})
	if diags := vmRes.CreateContext(ctx, dVM, client); diags.HasError() {
		t.Fatalf("create VM with iso_id failed: %v", diags)
	}
	if createVMPayload["iso_id"] != isoFileID {
		t.Fatalf("expected iso_id=%s in VM payload, got %#v", isoFileID, createVMPayload["iso_id"])
	}
	if _, hasTpl := createVMPayload["template_id"]; hasTpl {
		t.Fatalf("expected template_id omitted when iso_id is set, got %#v", createVMPayload["template_id"])
	}
	if int64(createVMPayload["root_disk_bytes"].(float64)) != custom60GiB {
		t.Fatalf("expected root_disk_bytes=%d, got %#v", custom60GiB, createVMPayload["root_disk_bytes"])
	}
	rawDisks, ok := createVMPayload["data_disks"].([]any)
	if !ok || len(rawDisks) != 1 {
		t.Fatalf("expected 1 data_disks entry in VM payload, got %#v", createVMPayload["data_disks"])
	}
	disk0 := rawDisks[0].(map[string]any)
	if disk0["name"] != "win-data" || disk0["format"] != "qcow2" || int64(disk0["size_bytes"].(float64)) != data20GiB {
		t.Fatalf("unexpected data_disks[0]: %#v", disk0)
	}
	if got := dVM.Get("iso_id").(string); got != isoFileID {
		t.Fatalf("expected configured iso_id=%s, got %s", isoFileID, got)
	}
	if got := dVM.Get("mounted_iso_id").(string); got != isoFileID {
		t.Fatalf("expected mounted_iso_id=%s, got %s", isoFileID, got)
	}
	dTemplate := schema.TestResourceDataRaw(t, vmRes.Schema, map[string]any{
		"project_id":  projectID,
		"name":        "win-install",
		"template_id": "77777777-7777-4777-8777-777777777777",
		"offering_id": offeringID,
	})
	dTemplate.SetId(vmID)
	if diags := vmRes.ReadContext(ctx, dTemplate, client); diags.HasError() {
		t.Fatalf("read template VM with runtime-mounted ISO: %v", diags)
	}
	if got := dTemplate.Get("iso_id").(string); got != "" {
		t.Fatalf("mounted ISO must not populate create-only iso_id, got %q", got)
	}
	if got := dTemplate.Get("mounted_iso_id").(string); got != isoFileID {
		t.Fatalf("expected mounted_iso_id=%s, got %s", isoFileID, got)
	}

	// 4. Validator rejects unaligned root_disk_bytes.
	if _, errs := validateRootDiskBytes(1000, "root_disk_bytes"); len(errs) == 0 {
		t.Fatalf("expected error for unaligned root_disk_bytes")
	}
}
