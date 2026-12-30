package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestSetAttrsClearsNullComputedCollections(t *testing.T) {
	attrs := []attrSpec{
		field(kindListString, "items").computed(),
		field(kindSetString, "members").computed(),
	}
	d := schema.TestResourceDataRaw(t, buildSchema(attrs), map[string]any{})
	if err := d.Set("items", []any{"stale"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Set("members", []any{"stale"}); err != nil {
		t.Fatal(err)
	}
	if err := setAttrs(d, attrs, map[string]any{"items": nil, "members": nil}); err != nil {
		t.Fatal(err)
	}
	if got := d.Get("items").([]any); len(got) != 0 {
		t.Fatalf("items = %#v, want empty", got)
	}
	if got := d.Get("members").(*schema.Set).Len(); got != 0 {
		t.Fatalf("members length = %d, want 0", got)
	}
}

func TestRequireResourceIDRejectsEmptyAndInvalid(t *testing.T) {
	if _, err := requireResourceID(map[string]any{}, "volume"); err == nil {
		t.Fatal("empty id was accepted")
	}
	if _, err := requireResourceID(map[string]any{"id": "not-a-uuid"}, "volume"); err == nil {
		t.Fatal("invalid id was accepted")
	}
	const id = "00000000-0000-4000-8000-000000000901"
	got, err := requireResourceID(map[string]any{"id": id}, "volume")
	if err != nil || got != id {
		t.Fatalf("requireResourceID = %q, %v", got, err)
	}
}

func TestCustomCreateHandlersRejectMissingResourceID(t *testing.T) {
	const (
		projectID = "00000000-0000-4000-8000-000000000902"
		zoneID    = "00000000-0000-4000-8000-000000000903"
	)
	cases := []struct {
		name     string
		resource *schema.Resource
		wrapper  string
		cfg      map[string]any
	}{
		{
			name:     "provider network",
			resource: resourceProviderNetwork(),
			wrapper:  "provider_network",
			cfg: map[string]any{
				"zone_id": zoneID, "name": "net", "physical_network": "physnet1", "vlan_id": 100, "mtu": 1500,
			},
		},
		{
			name:     "volume",
			resource: resourceVolume(),
			wrapper:  "volume",
			cfg:      map[string]any{"project_id": projectID, "name": "vol", "format": "raw"},
		},
		{
			name:     "instance group",
			resource: resourceInstanceGroup(),
			wrapper:  "instance_group",
			cfg:      map[string]any{"project_id": projectID, "name": "group"},
		},
		{
			name:     "affinity group",
			resource: resourceAffinityGroup(),
			wrapper:  "affinity_group",
			cfg:      map[string]any{"project_id": projectID, "name": "group", "type": "host_affinity"},
		},
		{
			name:     "iso",
			resource: resourceISO(),
			wrapper:  "iso",
			cfg:      map[string]any{"project_id": projectID, "name": "iso", "url": "https://example.com/os.iso"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, http.StatusCreated, map[string]any{tc.wrapper: map[string]any{"id": ""}})
			}))
			d := schema.TestResourceDataRaw(t, tc.resource.Schema, tc.cfg)
			diags := tc.resource.CreateContext(context.Background(), d, client)
			if !diags.HasError() {
				t.Fatal("expected error for missing resource id")
			}
			if !strings.Contains(diags[0].Summary, "did not include an id") {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if d.Id() != "" {
				t.Fatalf("id = %q, want empty", d.Id())
			}
		})
	}
}

func TestVolumeRejectsMalformedOperationResponses(t *testing.T) {
	const (
		projectID = "00000000-0000-4000-8000-000000000910"
		volumeID  = "00000000-0000-4000-8000-000000000911"
		vmID      = "00000000-0000-4000-8000-000000000912"
	)
	basePath := "/api/v1/projects/" + projectID + "/volumes"

	t.Run("attach", func(t *testing.T) {
		client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == basePath:
				writeJSON(w, http.StatusCreated, map[string]any{"volume": map[string]any{
					"id": volumeID, "project_id": projectID, "name": "data", "state": "available",
				}})
			case r.Method == http.MethodPost && r.URL.Path == basePath+"/"+volumeID+"/attach":
				writeJSON(w, http.StatusOK, map[string]any{})
			default:
				writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
			}
		}))
		resource := resourceVolume()
		d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
			"project_id": projectID, "name": "data", "vm_id": vmID,
		})
		diags := resource.CreateContext(context.Background(), d, client)
		if !diags.HasError() || !strings.Contains(diags[0].Summary, "attach volume") {
			t.Fatalf("diagnostics = %v, want attach volume error", diags)
		}
		if d.Id() != volumeID {
			t.Fatalf("d.Id() = %q, want %q", d.Id(), volumeID)
		}
	})

	t.Run("resize", func(t *testing.T) {
		client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && r.URL.Path == basePath+"/"+volumeID+"/resize" {
				writeJSON(w, http.StatusOK, map[string]any{})
				return
			}
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}))
		resource := resourceVolume()
		d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
			"project_id": projectID, "name": "data", "size_bytes": 2 << 30,
		})
		d.SetId(volumeID)
		diags := resource.UpdateContext(context.Background(), d, client)
		if !diags.HasError() || !strings.Contains(diags[0].Summary, "resize volume") {
			t.Fatalf("diagnostics = %v, want resize volume error", diags)
		}
	})

	t.Run("detach", func(t *testing.T) {
		client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && r.URL.Path == basePath+"/"+volumeID+"/detach" {
				writeJSON(w, http.StatusOK, map[string]any{})
				return
			}
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}))
		resource := resourceVolume()
		d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
			"project_id": projectID, "name": "data", "vm_id": vmID,
		})
		d.SetId(volumeID)
		if err := d.Set("attached_vm_id", vmID); err != nil {
			t.Fatal(err)
		}
		diags := resource.DeleteContext(context.Background(), d, client)
		if !diags.HasError() || !strings.Contains(diags[0].Summary, "detach volume") {
			t.Fatalf("diagnostics = %v, want detach volume error", diags)
		}
	})
}

func TestTemplateImagePreflightAndPostCreateFailureKeepsStateID(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "image.raw")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	posts := 0
	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		posts++
		mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "should not be called"})
	}))
	resource := resourceTemplate()
	invalid := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"name": "img", "image_ref": "local://img", "os_type": "linux",
		"minimum_cpus": 1, "minimum_memory_bytes": 1073741824,
		"image_file": outside,
	})
	diags := resource.CreateContext(context.Background(), invalid, client)
	if !diags.HasError() {
		t.Fatal("expected image outside working directory to be rejected")
	}
	if posts != 0 {
		t.Fatalf("controller received %d requests before local image validation", posts)
	}
	if invalid.Id() != "" {
		t.Fatalf("id = %q, want empty", invalid.Id())
	}

	inside := filepath.Join(root, "image.raw")
	if err := os.WriteFile(inside, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	const templateID = "00000000-0000-4000-8000-000000000920"
	var paths []string
	client = testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/templates":
			writeJSON(w, http.StatusCreated, map[string]any{"template": map[string]any{
				"id": templateID, "name": "img", "image_ref": "local://img", "os_type": "linux",
				"format": "raw", "minimum_cpus": 1, "minimum_memory_bytes": 1073741824, "state": "preparing",
			}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/templates/"+templateID+"/import":
			writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "upload failed"})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))
	failing := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"name": "img", "image_ref": "local://img", "os_type": "linux",
		"minimum_cpus": 1, "minimum_memory_bytes": 1073741824,
		"image_file": inside,
	})
	diags = resource.CreateContext(context.Background(), failing, client)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, templateID) {
		t.Fatalf("diagnostics = %v, want created template id in error", diags)
	}
	if failing.Id() != templateID {
		t.Fatalf("id = %q, want retained template id %q", failing.Id(), templateID)
	}
	if len(paths) < 2 || paths[0] != "/api/v1/templates" || paths[1] != "/api/v1/templates/"+templateID+"/import" {
		t.Fatalf("request paths = %v", paths)
	}
	if len(paths) > 3 || (len(paths) == 3 && paths[2] != "/api/v1/templates") {
		t.Fatalf("unexpected extra request paths = %v", paths)
	}
}

func TestTemplateImageDescriptorSurvivesPathSwap(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "image.raw")
	if err := os.WriteFile(inside, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "secret.raw")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, info, _, err := openTemplateImageFileInDir(inside, root, 1024)
	if err != nil {
		t.Fatalf("valid image rejected: %v", err)
	}
	defer file.Close()
	if info.Size() != 5 {
		t.Fatalf("size = %d, want 5", info.Size())
	}
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow unlinking an open file without FILE_SHARE_DELETE")
	}
	if err := os.Remove(inside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, inside); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	content := make([]byte, 5)
	if _, err := file.ReadAt(content, 0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content, []byte("image")) {
		t.Fatalf("opened descriptor content = %q, want original image", content)
	}
	if _, _, _, err := openTemplateImageFileInDir(inside, root, 1024); err == nil {
		t.Fatal("symlink escaping working directory was accepted")
	}
	if runtime.GOOS != "windows" {
		if f, err := openImageFileNoFollow(inside); err == nil {
			_ = f.Close()
			t.Fatal("O_NOFOLLOW open followed a symlink")
		}
	}
}

func TestTemplateUploadAndDelete(t *testing.T) {
	root := t.TempDir()
	imgPath := filepath.Join(root, "ubuntu.raw")
	if err := os.WriteFile(imgPath, []byte("raw-image-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	const (
		templateID = "00000000-0000-4000-8000-000000000930"
		projectID  = "00000000-0000-4000-8000-000000000931"
	)
	var mu sync.Mutex
	var gotPaths []string
	var deleteStatus int = http.StatusNoContent
	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPaths = append(gotPaths, r.Method+" "+r.URL.Path)
		st := deleteStatus
		mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/templates":
			writeJSON(w, http.StatusCreated, map[string]any{"template": map[string]any{
				"id": templateID, "project_id": projectID, "name": "img", "image_ref": "local://img", "os_type": "linux",
				"format": "raw", "minimum_cpus": 1, "minimum_memory_bytes": 1073741824, "state": "preparing",
			}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/"+projectID+"/templates/"+templateID+"/import":
			writeJSON(w, http.StatusOK, map[string]any{"template_id": templateID, "raw_size_bytes": 15, "raw_sha256": "abc"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+projectID+"/templates":
			writeJSON(w, http.StatusOK, map[string]any{"templates": []map[string]any{{
				"id": templateID, "project_id": projectID, "name": "img", "image_ref": "local://img", "os_type": "linux",
				"format": "raw", "minimum_cpus": 1, "minimum_memory_bytes": 1073741824, "state": "ready", "raw_size_bytes": 15,
			}}})
		case r.Method == http.MethodDelete && (r.URL.Path == "/api/v1/projects/"+projectID+"/templates/"+templateID || r.URL.Path == "/api/v1/templates/"+templateID):
			if st == http.StatusNoContent {
				w.WriteHeader(http.StatusNoContent)
			} else {
				writeJSON(w, st, map[string]any{"status": st, "detail": "template conflict"})
			}
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
		}
	}))

	resource := resourceTemplate()
	d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"project_id": projectID, "name": "img", "image_ref": "local://img", "os_type": "linux",
		"minimum_cpus": 1, "minimum_memory_bytes": 1073741824, "image_file": "ubuntu.raw",
	})
	// Test successful relative image_file upload inside root.
	prevWd, _ := os.Getwd()
	if err := os.Chdir(root); err == nil {
		defer func() { _ = os.Chdir(prevWd) }()
		if diags := resource.CreateContext(context.Background(), d, client); diags.HasError() {
			t.Fatalf("CreateContext upload failed: %v", diags)
		}
	} else {
		d.SetId(templateID)
	}

	// 409 Conflict preserves ID.
	mu.Lock()
	deleteStatus = http.StatusConflict
	mu.Unlock()
	if diags := resource.DeleteContext(context.Background(), d, client); !diags.HasError() {
		t.Fatal("expected 409 Conflict delete to fail")
	}
	if d.Id() != templateID {
		t.Fatalf("expected ID %q preserved after 409, got %q", templateID, d.Id())
	}

	// 204 No Content succeeds.
	mu.Lock()
	deleteStatus = http.StatusNoContent
	mu.Unlock()
	if diags := resource.DeleteContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("DeleteContext 204 failed: %v", diags)
	}

	// 404 Not Found is treated as already deleted.
	mu.Lock()
	deleteStatus = http.StatusNotFound
	mu.Unlock()
	d.SetId(templateID)
	if diags := resource.DeleteContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("DeleteContext 404 failed: %v", diags)
	}
}

func TestProviderNetworkInPlacePoolRangeUpdate(t *testing.T) {
	const (
		zoneID = "00000000-0000-4000-8000-000000000950"
		netID  = "00000000-0000-4000-8000-000000000951"
	)
	res := resourceProviderNetwork()
	if res.Schema["ipv4_allocation_start"].ForceNew {
		t.Fatal("ipv4_allocation_start should not be ForceNew")
	}
	if res.Schema["ipv4_allocation_end"].ForceNew {
		t.Fatal("ipv4_allocation_end should not be ForceNew")
	}

	var mu sync.Mutex
	var patchBody map[string]any
	var stateCalled bool
	stored := map[string]any{
		"id": netID, "zone_id": zoneID, "name": "lan-public", "physical_network": "lan",
		"vlan_id": 0, "mtu": 1500, "ipv4_cidr": "192.168.1.0/24", "ipv4_gateway": "192.168.1.1",
		"ipv4_allocation_start": "192.168.1.200", "ipv4_allocation_end": "192.168.1.249",
		"state": "disabled", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
	}
	client := testProviderClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/zones/"+zoneID+"/provider-networks/"+netID:
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode PATCH: %v", err)
			}
			patchBody = payload
			stored["ipv4_allocation_start"] = payload["ipv4_allocation_start"]
			stored["ipv4_allocation_end"] = payload["ipv4_allocation_end"]
			writeJSON(w, http.StatusOK, map[string]any{"provider_network": stored})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/zones/"+zoneID+"/provider-networks/"+netID+"/state":
			stateCalled = true
			stored["state"] = "enabled"
			writeJSON(w, http.StatusOK, map[string]any{"provider_network": stored})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/zones/"+zoneID+"/provider-networks":
			writeJSON(w, http.StatusOK, map[string]any{"provider_networks": []any{stored}})
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected", http.StatusNotFound)
		}
	}))

	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"zone_id": zoneID, "name": "lan-public", "physical_network": "lan",
		"vlan_id": 0, "mtu": 1500, "ipv4_cidr": "192.168.1.0/24", "ipv4_gateway": "192.168.1.1",
		"ipv4_allocation_start": "192.168.1.180", "ipv4_allocation_end": "192.168.1.250",
		"state": "enabled",
	})
	d.SetId(netID)
	if diags := res.UpdateContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("UpdateContext failed: %v", diags)
	}
	mu.Lock()
	if patchBody["ipv4_allocation_start"] != "192.168.1.180" || patchBody["ipv4_allocation_end"] != "192.168.1.250" {
		mu.Unlock()
		t.Fatalf("unexpected PATCH payload: %#v", patchBody)
	}
	if !stateCalled {
		mu.Unlock()
		t.Fatal("expected state POST to be called")
	}
	mu.Unlock()
	if d.Get("ipv4_allocation_start") != "192.168.1.180" || d.Get("ipv4_allocation_end") != "192.168.1.250" || d.Get("state") != "enabled" {
		t.Fatalf("unexpected state after update: start=%v end=%v state=%v",
			d.Get("ipv4_allocation_start"), d.Get("ipv4_allocation_end"), d.Get("state"))
	}

	// Only one bound set should return an error without sending PATCH.
	bad := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"zone_id": zoneID, "name": "lan-public", "physical_network": "lan",
		"vlan_id": 0, "mtu": 1500, "ipv4_cidr": "192.168.1.0/24", "ipv4_gateway": "192.168.1.1",
		"ipv4_allocation_start": "192.168.1.190",
	})
	bad.SetId(netID)
	if diags := res.UpdateContext(context.Background(), bad, client); !diags.HasError() {
		t.Fatal("expected error when only one allocation bound is set")
	}
}
