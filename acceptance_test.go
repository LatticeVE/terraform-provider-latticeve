package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

const (
	testPCIZoneID   = "11111111-1111-4111-8111-111111111111"
	testPCIHostID   = "22222222-2222-4222-8222-222222222222"
	testPCIDeviceID = "55555555-5555-4555-8555-555555555555"
)

func canonicalizeMockBackupTarget(target map[string]any) {
	if v, ok := target["name"].(string); ok {
		target["name"] = strings.TrimSpace(v)
	}
	if v, ok := target["description"].(string); ok {
		target["description"] = strings.TrimSpace(v)
	}
	if v, ok := target["s3_endpoint"].(string); ok {
		target["s3_endpoint"] = strings.TrimRight(strings.TrimSpace(v), "/")
	}
	if v, ok := target["s3_prefix"].(string); ok {
		target["s3_prefix"] = strings.Trim(strings.TrimSpace(v), "/")
	}
	if v, ok := target["nfs_export_path"].(string); ok && strings.TrimSpace(v) != "" {
		target["nfs_export_path"] = "/" + strings.TrimPrefix(strings.TrimSpace(v), "/")
	}
	if v, ok := target["nfs_local_path"].(string); ok && strings.TrimSpace(v) != "" {
		target["nfs_local_path"] = "/" + strings.TrimPrefix(strings.TrimSpace(v), "/")
	}
}

func mockPCIDevice() map[string]any {
	return map[string]any{
		"id":                  testPCIDeviceID,
		"host_id":             testPCIHostID,
		"host_name":           "gpu-host-1",
		"zone_id":             testPCIZoneID,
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
}

type mockAPI struct {
	mu               sync.Mutex
	nextID           int
	accounts         map[string]map[string]any
	projects         map[string]map[string]any
	zones            map[string]map[string]any
	storagePools     map[string]map[string]any
	templates        map[string]map[string]any
	vmOfferings      map[string]map[string]any
	sshKeys          map[string]map[string]any
	vpcs             map[string]map[string]any
	networks         map[string]map[string]any
	vms              map[string]map[string]any
	vmNICs           map[string]map[string]map[string]any
	pciDevices       map[string]map[string]any
	volumes          map[string]map[string]any
	securityGroups   map[string]map[string]any
	securityRules    map[string]map[string]any
	providerNetworks map[string]map[string]any
	networkOfferings map[string]map[string]any
	routes           map[string]map[string]any
	peerings         map[string]map[string]any
	k3sClusters      map[string]map[string]any
	k3sNodePools     map[string]map[string]any
	backupTargets    map[string]map[string]any
	backupPolicies   map[string]map[string]any
	backups          map[string]map[string]any
	instanceGroups   map[string]map[string]any
	affinityGroups   map[string]map[string]any
	autoscaleGroups  map[string]map[string]any
	isos             map[string]map[string]any
	floatingIPs      map[string]map[string]any
	loadBalancers    map[string]map[string]any
	portForwardings  map[string]map[string]any
	vpnTunnels       map[string]map[string]any
	bgpPeers         map[string]map[string]any
	apiKeys          map[string]map[string]any
	oidcProviders    map[string]map[string]any
	smtpSettings     map[string]any
	projectMembers   map[string]map[string]any
	accountMembers   map[string]map[string]any
	vpcDNSRecords    map[string]map[string]any
	alertWebhooks    map[string]map[string]any
	volumeSnapshots  map[string]map[string]any
	vmSnapshots      map[string]map[string]any
	snapshotPolicies map[string]map[string]any
	unexpectedField  string
}

func newMockAPI() *mockAPI {
	return &mockAPI{
		accounts:     map[string]map[string]any{},
		projects:     map[string]map[string]any{},
		zones:        map[string]map[string]any{},
		storagePools: map[string]map[string]any{},
		templates:    map[string]map[string]any{},
		vmOfferings:  map[string]map[string]any{},
		sshKeys:      map[string]map[string]any{},
		vpcs:         map[string]map[string]any{},
		networks:     map[string]map[string]any{},
		vms:          map[string]map[string]any{},
		vmNICs:       map[string]map[string]map[string]any{},
		pciDevices: map[string]map[string]any{
			testPCIDeviceID: mockPCIDevice(),
		},
		volumes:          map[string]map[string]any{},
		securityGroups:   map[string]map[string]any{},
		securityRules:    map[string]map[string]any{},
		providerNetworks: map[string]map[string]any{},
		networkOfferings: map[string]map[string]any{},
		routes:           map[string]map[string]any{},
		peerings:         map[string]map[string]any{},
		k3sClusters:      map[string]map[string]any{},
		k3sNodePools:     map[string]map[string]any{},
		backupTargets:    map[string]map[string]any{},
		backupPolicies:   map[string]map[string]any{},
		backups:          map[string]map[string]any{},
		instanceGroups:   map[string]map[string]any{},
		affinityGroups:   map[string]map[string]any{},
		autoscaleGroups:  map[string]map[string]any{},
		isos:             map[string]map[string]any{},
		floatingIPs:      map[string]map[string]any{},
		loadBalancers:    map[string]map[string]any{},
		portForwardings:  map[string]map[string]any{},
		vpnTunnels:       map[string]map[string]any{},
		bgpPeers:         map[string]map[string]any{},
		apiKeys:          map[string]map[string]any{},
		oidcProviders:    map[string]map[string]any{},
		smtpSettings: map[string]any{
			"enabled":            false,
			"host":               "",
			"port":               587,
			"tls_mode":           "starttls",
			"username":           "",
			"has_password":       false,
			"from_address":       "",
			"from_name":          "LatticeVE",
			"notify_invites":     true,
			"notify_alerts":      true,
			"alert_recipients":   []any{},
			"min_alert_severity": "warning",
			"updated_at":         "2026-01-01T00:00:00Z",
		},
		projectMembers:   map[string]map[string]any{},
		accountMembers:   map[string]map[string]any{},
		vpcDNSRecords:    map[string]map[string]any{},
		alertWebhooks:    map[string]map[string]any{},
		volumeSnapshots:  map[string]map[string]any{},
		vmSnapshots:      map[string]map[string]any{},
		snapshotPolicies: map[string]map[string]any{},
	}
}

func (m *mockAPI) id() string {
	m.nextID++
	return fmt.Sprintf("00000000-0000-0000-0000-%012d", m.nextID)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeProblem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "detail": detail})
}

func decodeBody(w http.ResponseWriter, r *http.Request, allowed ...string) (map[string]any, bool) {
	var body map[string]any
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return nil, false
	}
	allowedSet := map[string]bool{}
	for _, name := range allowed {
		allowedSet[name] = true
	}
	for name := range body {
		if !allowedSet[name] {
			writeProblem(w, http.StatusBadRequest, fmt.Sprintf("unexpected field %q", name))
			return nil, false
		}
	}
	return body, true
}

func listValues(items map[string]map[string]any) []map[string]any {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		out = append(out, maps.Clone(items[key]))
	}
	return out
}

func scopedValues(items map[string]map[string]any, projectID string) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range listValues(items) {
		owner := toString(item["project_id"])
		if owner == "" || (projectID != "" && owner == projectID) {
			out = append(out, item)
		}
	}
	return out
}

func (m *mockAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer lve_ak_test" {
		writeProblem(w, http.StatusUnauthorized, "missing bearer token")
		return
	}
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && path == "/api/v1/secondary-storage":
		m.mu.Lock()
		templatesCount, isosCount := len(m.templates), len(m.isos)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"secondary_storage": map[string]any{
			"configured": true, "state": "ready", "path": "/var/lib/latticeve/templates",
			"filesystem_type": "ext4", "remote": false,
			"total_bytes": 1099511627776, "used_bytes": 0, "available_bytes": 1099511627776,
			"artifacts_bytes": 0, "templates_count": templatesCount, "templates_bytes": 0,
			"isos_count": isosCount, "isos_bytes": 0, "kernels_count": 0, "kernels_bytes": 0,
		}})
	case r.Method == http.MethodPost && path == "/api/v1/accounts":
		body, ok := decodeBody(w, r, "name")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{"id": id, "name": body["name"], "state": "enabled", "created_at": "2026-01-01T00:00:00Z"}
		m.accounts[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"account": obj})
	case r.Method == http.MethodGet && path == "/api/v1/accounts":
		m.mu.Lock()
		items := listValues(m.accounts)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"accounts": items})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/accounts/") && strings.HasSuffix(path, "/projects"):
		accountID := strings.Split(strings.TrimPrefix(path, "/api/v1/accounts/"), "/")[0]
		body, ok := decodeBody(w, r, "name", "quotas")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{"id": id, "account_id": accountID, "name": body["name"], "state": "enabled", "created_at": "2026-01-01T00:00:00Z"}
		m.projects[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"project": obj})
	case r.Method == http.MethodGet && path == "/api/v1/projects":
		m.mu.Lock()
		items := listValues(m.projects)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"projects": items})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/projects/") && !strings.Contains(strings.TrimPrefix(path, "/api/v1/projects/"), "/"):
		id := strings.TrimPrefix(path, "/api/v1/projects/")
		body, ok := decodeBody(w, r, "name")
		if !ok {
			return
		}
		name := strings.TrimSpace(toString(body["name"]))
		if name == "" {
			writeProblem(w, http.StatusBadRequest, "name must be 1-128 characters")
			return
		}
		m.mu.Lock()
		obj := m.projects[id]
		if obj == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "project not found")
			return
		}
		obj["name"] = name
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"project": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && !strings.Contains(strings.TrimPrefix(path, "/api/v1/projects/"), "/"):
		id := strings.TrimPrefix(path, "/api/v1/projects/")
		m.mu.Lock()
		if m.projects[id] == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "project not found")
			return
		}
		delete(m.projects, id)
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && path == "/api/v1/zones":
		body, ok := decodeBody(w, r, "name", "description")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{"id": id, "name": body["name"], "description": body["description"], "state": "enabled", "created_at": "2026-01-01T00:00:00Z"}
		m.zones[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"zone": obj})
	case r.Method == http.MethodGet && path == "/api/v1/zones":
		m.mu.Lock()
		items := listValues(m.zones)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"zones": items})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/zones/") && !strings.Contains(strings.TrimPrefix(path, "/api/v1/zones/"), "/"):
		id := strings.TrimPrefix(path, "/api/v1/zones/")
		body, ok := decodeBody(w, r, "name", "description")
		if !ok {
			return
		}
		name := strings.TrimSpace(toString(body["name"]))
		if name == "" {
			writeProblem(w, http.StatusBadRequest, "name must be 1-128 characters and description at most 1024 characters")
			return
		}
		desc := strings.TrimSpace(toString(body["description"]))
		m.mu.Lock()
		obj := m.zones[id]
		if obj == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "zone not found")
			return
		}
		obj["name"] = name
		obj["description"] = desc
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"zone": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/zones/") && !strings.Contains(strings.TrimPrefix(path, "/api/v1/zones/"), "/"):
		id := strings.TrimPrefix(path, "/api/v1/zones/")
		m.mu.Lock()
		if m.zones[id] == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "zone not found")
			return
		}
		delete(m.zones, id)
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/zones/") && strings.HasSuffix(path, "/storage-pools"):
		zoneID := strings.Split(strings.TrimPrefix(path, "/api/v1/zones/"), "/")[0]
		body, ok := decodeBody(w, r, "name", "backend", "shared", "backend_config", "capacity_bytes")
		if !ok {
			return
		}
		shared, _ := body["shared"].(bool)
		if _, present := body["shared"]; !present {
			shared = body["backend"] == "nfs" || body["backend"] == "ceph"
		}
		backendConfig := body["backend_config"]
		if items, ok := backendConfig.([]any); ok && len(items) > 0 {
			backendConfig = items[0]
		}
		hasSecret := false
		var storedConfig map[string]any
		if cfg, ok := backendConfig.(map[string]any); ok {
			storedConfig = make(map[string]any, len(cfg))
			for key, value := range cfg {
				if key == "ceph_secret" {
					hasSecret = toString(value) != ""
					continue
				}
				storedConfig[key] = value
			}
			if len(storedConfig) == 0 {
				storedConfig = nil
			}
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "zone_id": zoneID, "name": body["name"], "backend": body["backend"], "shared": shared,
			"has_secret": hasSecret, "capacity_bytes": body["capacity_bytes"],
			"available_bytes": 0, "reserved_bytes": 0, "state": "unreachable",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		if storedConfig != nil {
			obj["backend_config"] = storedConfig
		}
		m.storagePools[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"storage_pool": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/zones/") && strings.HasSuffix(path, "/storage-pools"):
		m.mu.Lock()
		items := listValues(m.storagePools)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"storage_pools": items})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/zones/") && strings.Contains(path, "/hosts/") && strings.HasSuffix(path, "/pci-devices"):
		parts := strings.Split(path, "/")
		zoneID, hostID := parts[4], parts[6]
		deviceType := r.URL.Query().Get("device_type")
		m.mu.Lock()
		items := []map[string]any{}
		for _, dev := range listValues(m.pciDevices) {
			if toString(dev["zone_id"]) != zoneID || toString(dev["host_id"]) != hostID {
				continue
			}
			if deviceType != "" && toString(dev["device_type"]) != deviceType {
				continue
			}
			items = append(items, dev)
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"pci_devices": items})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/zones/") && strings.Contains(path, "/hosts/") && strings.Contains(path, "/pci-devices/"):
		parts := strings.Split(path, "/")
		zoneID, hostID, deviceID := parts[4], parts[6], parts[8]
		body, ok := decodeBody(w, r, "passthrough_enabled")
		if !ok {
			return
		}
		enabled, ok := body["passthrough_enabled"].(bool)
		if !ok {
			writeProblem(w, http.StatusBadRequest, "passthrough_enabled boolean is required")
			return
		}
		m.mu.Lock()
		dev := m.pciDevices[deviceID]
		if dev == nil || toString(dev["zone_id"]) != zoneID || toString(dev["host_id"]) != hostID {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "PCI device not found")
			return
		}
		if !enabled {
			if inUse, _ := dev["in_use"].(bool); inUse {
				m.mu.Unlock()
				writeProblem(w, http.StatusConflict, "detach the PCI device from its VM before disabling passthrough")
				return
			}
		}
		dev["passthrough_enabled"] = enabled
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"pci_device": dev})
	case r.Method == http.MethodPost && path == "/api/v1/templates":
		body, ok := decodeBody(w, r, "name", "image_ref", "os_type", "format", "architecture", "firmware", "tpm_enabled", "minimum_cpus", "minimum_memory_bytes", "source_url", "source_sha256")
		if !ok {
			return
		}
		state := "preparing"
		if body["source_url"] != nil && toString(body["source_url"]) != "" {
			state = "ready"
		}
		arch := toString(body["architecture"])
		if arch == "" {
			arch = "amd64"
		}
		format := toString(body["format"])
		if format == "" {
			format = "raw"
		}
		firmware := toString(body["firmware"])
		if firmware == "" {
			firmware = "bios"
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "name": body["name"], "image_ref": body["image_ref"], "os_type": body["os_type"],
			"format": format, "architecture": arch, "firmware": firmware, "tpm_enabled": body["tpm_enabled"] == true,
			"minimum_cpus": body["minimum_cpus"], "minimum_memory_bytes": body["minimum_memory_bytes"],
			"state": state, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.templates[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"template": obj})
	case r.Method == http.MethodGet && path == "/api/v1/templates":
		m.mu.Lock()
		items := listValues(m.templates)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"templates": items})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/templates/"):
		id := strings.TrimPrefix(path, "/api/v1/templates/")
		m.mu.Lock()
		_, ok := m.templates[id]
		if ok {
			delete(m.templates, id)
		}
		m.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/templates"):
		projectID := strings.Split(path, "/")[4]
		m.mu.Lock()
		items := []any{}
		for _, item := range m.templates {
			if item["project_id"] == projectID {
				items = append(items, item)
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"templates": items})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/templates/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.templates, id)
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && (path == "/api/v1/instance-types" || path == "/api/v1/vm-offerings"):
		body, ok := decodeBody(w, r, "name", "cpus", "memory_bytes", "root_disk_bytes")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "name": body["name"], "cpus": body["cpus"], "memory_bytes": body["memory_bytes"],
			"root_disk_bytes": body["root_disk_bytes"], "state": "enabled",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.vmOfferings[id] = obj
		m.mu.Unlock()
		if path == "/api/v1/instance-types" {
			writeJSON(w, http.StatusCreated, map[string]any{"instance_type": obj})
		} else {
			writeJSON(w, http.StatusCreated, map[string]any{"offering": obj})
		}
	case r.Method == http.MethodGet && (path == "/api/v1/instance-types" || path == "/api/v1/vm-offerings"):
		m.mu.Lock()
		items := scopedValues(m.vmOfferings, "")
		m.mu.Unlock()
		if path == "/api/v1/instance-types" {
			writeJSON(w, http.StatusOK, map[string]any{"instance_types": items})
		} else {
			writeJSON(w, http.StatusOK, map[string]any{"offerings": items})
		}
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && (strings.HasSuffix(path, "/instance-types") || strings.HasSuffix(path, "/vm-offerings")):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		body, ok := decodeBody(w, r, "name", "cpus", "memory_bytes", "root_disk_bytes")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "cpus": body["cpus"], "memory_bytes": body["memory_bytes"],
			"root_disk_bytes": body["root_disk_bytes"], "state": "enabled",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.vmOfferings[id] = obj
		m.mu.Unlock()
		if strings.HasSuffix(path, "/instance-types") {
			writeJSON(w, http.StatusCreated, map[string]any{"instance_type": obj})
		} else {
			writeJSON(w, http.StatusCreated, map[string]any{"offering": obj})
		}
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && (strings.HasSuffix(path, "/instance-types") || strings.HasSuffix(path, "/vm-offerings")):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		m.mu.Lock()
		items := scopedValues(m.vmOfferings, projectID)
		m.mu.Unlock()
		if strings.HasSuffix(path, "/instance-types") {
			writeJSON(w, http.StatusOK, map[string]any{"instance_types": items})
		} else {
			writeJSON(w, http.StatusOK, map[string]any{"offerings": items})
		}
	case r.Method == http.MethodDelete && (strings.HasPrefix(path, "/api/v1/instance-types/") || strings.HasPrefix(path, "/api/v1/vm-offerings/") || (strings.HasPrefix(path, "/api/v1/projects/") && (strings.Contains(path, "/instance-types/") || strings.Contains(path, "/vm-offerings/")))):
		parts := strings.Split(path, "/")
		id := parts[len(parts)-1]
		m.mu.Lock()
		_, ok := m.vmOfferings[id]
		if ok {
			delete(m.vmOfferings, id)
		}
		m.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/ssh-keys"):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		body, ok := decodeBody(w, r, "name", "public_key")
		if !ok {
			return
		}
		publicKey, _ := body["public_key"].(string)
		if publicKey == "" {
			publicKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGenerated"
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{"id": id, "project_id": projectID, "name": body["name"], "public_key": publicKey, "fingerprint": "SHA256:test", "created_at": "2026-01-01T00:00:00Z"}
		m.sshKeys[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"ssh_key": obj, "private_key_pem": "-----BEGIN PRIVATE KEY-----\ntest\n-----END PRIVATE KEY-----\n"})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/ssh-keys"):
		m.mu.Lock()
		items := listValues(m.sshKeys)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ssh_keys": items})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/ssh-keys/"):
		parts := strings.Split(path, "/")
		id := parts[len(parts)-1]
		m.mu.Lock()
		delete(m.sshKeys, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vpcs"):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		body, ok := decodeBody(w, r, "zone_id", "name", "cidr", "external_provider_network_id")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "zone_id": body["zone_id"], "name": body["name"], "cidr": body["cidr"],
			"state": "ready", "desired_generation": 1, "observed_generation": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		if external, ok := body["external_provider_network_id"]; ok {
			obj["external_provider_network_id"] = external
		}
		m.vpcs[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"vpc": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vpcs"):
		m.mu.Lock()
		items := listValues(m.vpcs)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"vpcs": items})
	case r.Method == http.MethodGet && strings.Contains(path, "/vpcs/") && !strings.Contains(path, "/routes") && !strings.Contains(path, "/dns-records"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		obj := m.vpcs[id]
		routes := make([]any, 0)
		for _, route := range m.routes {
			if toString(route["vpc_id"]) == id {
				routes = append(routes, route)
			}
		}
		m.mu.Unlock()
		if obj == nil {
			writeProblem(w, http.StatusNotFound, "vpc not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"vpc": obj, "subnets": []any{}, "routes": routes, "peerings": []any{}, "load_balancers": []any{}})
	case r.Method == http.MethodPatch && strings.Contains(path, "/vpcs/") && !strings.Contains(path, "/routes") && !strings.Contains(path, "/dns-records"):
		id := path[strings.LastIndex(path, "/")+1:]
		body, ok := decodeBody(w, r, "name")
		if !ok {
			return
		}
		name := strings.TrimSpace(toString(body["name"]))
		if name == "" {
			writeProblem(w, http.StatusBadRequest, "valid name is required")
			return
		}
		m.mu.Lock()
		obj := m.vpcs[id]
		if obj == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "vpc not found")
			return
		}
		obj["name"] = name
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"vpc": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/vpcs/") && !strings.Contains(path, "/routes") && !strings.Contains(path, "/dns-records"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.vpcs, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"vpc": map[string]any{"id": id, "state": "deleting"}})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/networks"):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		body, ok := decodeBody(w, r, "zone_id", "offering_id", "vpc_id", "name", "topology", "dhcp4_enabled", "dhcp6_enabled", "ra_enabled", "ipv4_cidr", "ipv4_gateway", "ipv6_prefix", "ipv6_gateway", "provider_network_id", "external_provider_network_id")
		if !ok {
			return
		}
		topology := toString(body["topology"])
		if topology == "" {
			if toString(body["vpc_id"]) != "" {
				topology = "routed"
			} else {
				topology = "l2"
			}
		}
		providerBound := toString(body["provider_network_id"]) != ""
		dhcp4 := !providerBound
		dhcp6, ra := false, false
		if value, ok := body["dhcp4_enabled"].(bool); ok {
			dhcp4 = value
		}
		if value, ok := body["dhcp6_enabled"].(bool); ok {
			dhcp6 = value
		}
		if value, ok := body["ra_enabled"].(bool); ok {
			ra = value
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "zone_id": body["zone_id"], "offering_id": body["offering_id"],
			"name": body["name"], "topology": topology,
			"ipv4_enabled": body["ipv4_cidr"] != nil, "ipv6_enabled": body["ipv6_prefix"] != nil,
			"dhcp4_enabled": dhcp4, "dhcp6_enabled": dhcp6, "ra_enabled": ra,
			"state": "ready", "desired_generation": 1, "observed_generation": 1,
			"created_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"vpc_id", "ipv4_cidr", "ipv4_gateway", "ipv6_prefix", "ipv6_gateway", "provider_network_id", "external_provider_network_id"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.networks[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"network": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/networks"):
		m.mu.Lock()
		items := listValues(m.networks)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"networks": items})
	case r.Method == http.MethodDelete && strings.Contains(path, "/networks/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.networks, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"network": map[string]any{"id": id, "state": "deleting"}})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/pci-devices"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		q := r.URL.Query()
		zoneID, hostID, deviceType := q.Get("zone_id"), q.Get("host_id"), q.Get("device_type")
		availableOnly := q.Get("available_only") == "true" || q.Get("available_only") == "1"
		m.mu.Lock()
		items := []map[string]any{}
		for _, dev := range listValues(m.pciDevices) {
			enabled, _ := dev["passthrough_enabled"].(bool)
			if !enabled {
				continue
			}
			if zoneID != "" && toString(dev["zone_id"]) != zoneID {
				continue
			}
			if hostID != "" && toString(dev["host_id"]) != hostID {
				continue
			}
			if deviceType != "" && toString(dev["device_type"]) != deviceType {
				continue
			}
			if availableOnly {
				if inUse, _ := dev["in_use"].(bool); inUse {
					continue
				}
			}
			if attachedProject := toString(dev["attached_project_id"]); attachedProject != "" && attachedProject != projectID {
				continue
			}
			items = append(items, dev)
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"pci_devices": items})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.HasSuffix(path, "/pci-devices"):
		parts := strings.Split(path, "/")
		projectID, vmID := parts[4], parts[6]
		m.mu.Lock()
		items := []map[string]any{}
		for _, dev := range listValues(m.pciDevices) {
			if toString(dev["attached_vm_id"]) == vmID && toString(dev["attached_project_id"]) == projectID {
				items = append(items, dev)
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"pci_devices": items})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.HasSuffix(path, "/pci-devices"):
		parts := strings.Split(path, "/")
		projectID, vmID := parts[4], parts[6]
		body, ok := decodeBody(w, r, "pci_device_id")
		if !ok {
			return
		}
		deviceID := toString(body["pci_device_id"])
		m.mu.Lock()
		dev := m.pciDevices[deviceID]
		if dev == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "PCI device not found")
			return
		}
		if enabled, _ := dev["passthrough_enabled"].(bool); !enabled {
			m.mu.Unlock()
			writeProblem(w, http.StatusConflict, "PCI device passthrough is not enabled")
			return
		}
		if inUse, _ := dev["in_use"].(bool); inUse {
			m.mu.Unlock()
			writeProblem(w, http.StatusConflict, "PCI device is already attached")
			return
		}
		if hostID := toString(m.vms[vmID]["host_id"]); hostID != "" && toString(dev["host_id"]) != hostID {
			m.mu.Unlock()
			writeProblem(w, http.StatusConflict, "PCI device must be on the same host as the VM")
			return
		}
		dev["in_use"] = true
		dev["attached_vm_id"] = vmID
		dev["attached_project_id"] = projectID
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"pci_device": dev})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.Contains(path, "/pci-devices/"):
		parts := strings.Split(path, "/")
		projectID, vmID, deviceID := parts[4], parts[6], parts[8]
		m.mu.Lock()
		dev := m.pciDevices[deviceID]
		if dev == nil || toString(dev["attached_vm_id"]) != vmID || toString(dev["attached_project_id"]) != projectID {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "PCI device attachment not found")
			return
		}
		dev["in_use"] = false
		dev["attached_vm_id"] = ""
		dev["attached_project_id"] = ""
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vms") && len(strings.Split(path, "/")) == 6:
		if r.Header.Get("Idempotency-Key") == "" {
			writeProblem(w, http.StatusBadRequest, "missing Idempotency-Key")
			return
		}
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		body, ok := decodeBody(w, r, "name", "template_id", "iso_id", "offering_id", "root_disk_bytes", "data_disks", "network_id", "additional_network_ids", "storage_pool_id", "firmware", "tpm_enabled", "cloud_init_user_data", "ssh_key_ids")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "template_id": body["template_id"],
			"offering_id": body["offering_id"], "runtime": "libvirt", "firmware": "bios", "tpm_enabled": false,
			"state": "queued", "cpus": 1,
			"memory_bytes": 1073741824, "root_disk_bytes": 10737418240, "desired_generation": 1,
			"observed_generation": 0, "created_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"iso_id", "root_disk_bytes", "firmware", "tpm_enabled", "network_id", "storage_pool_id", "cloud_init_user_data", "ssh_key_ids"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.vms[id] = obj
		resp := maps.Clone(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]any{"vm": resp, "job_id": "job-create"})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vms"):
		m.mu.Lock()
		for _, vm := range m.vms {
			if toString(vm["state"]) == "queued" {
				vm["state"] = "stopped"
			}
		}
		items := listValues(m.vms)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"vms": items})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.HasSuffix(path, "/clone"):
		parts := strings.Split(path, "/")
		projectID, srcVMID := parts[4], parts[6]
		body, ok := decodeBody(w, r, "name", "offering_id", "network_id", "ssh_key_ids", "ssh_authorized_keys", "include_volumes", "quiesce")
		if !ok {
			return
		}
		m.mu.Lock()
		src := m.vms[srcVMID]
		id := m.id()
		offeringID := ""
		tplID := ""
		if src != nil {
			offeringID = toString(src["offering_id"])
			tplID = toString(src["template_id"])
		}
		if v := toString(body["offering_id"]); v != "" {
			offeringID = v
		}
		runtime := "libvirt"
		firmware := "bios"
		tpmEnabled := false
		cpus := 1
		memoryBytes := int64(1073741824)
		rootDiskBytes := int64(10737418240)
		if src != nil {
			if v := toString(src["runtime"]); v != "" {
				runtime = v
			}
			if v := toString(src["firmware"]); v != "" {
				firmware = v
			}
			tpmEnabled = src["tpm_enabled"] == true
			if v, err := toInt64(src["cpus"]); err == nil && v > 0 {
				cpus = int(v)
			}
			if v, err := toInt64(src["memory_bytes"]); err == nil && v > 0 {
				memoryBytes = v
			}
			if v, err := toInt64(src["root_disk_bytes"]); err == nil && v > 0 {
				rootDiskBytes = v
			}
		}
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "template_id": tplID,
			"offering_id": offeringID, "network_id": body["network_id"], "ssh_key_ids": body["ssh_key_ids"],
			"runtime": runtime, "firmware": firmware, "tpm_enabled": tpmEnabled,
			"state": "stopped", "cpus": cpus, "memory_bytes": memoryBytes, "root_disk_bytes": rootDiskBytes,
			"desired_generation": 1, "observed_generation": 1, "created_at": "2026-01-01T00:00:00Z",
		}
		m.vms[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"vm": obj})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.HasSuffix(path, "/create-template"):
		parts := strings.Split(path, "/")
		projectID, srcVMID := parts[4], parts[6]
		body, ok := decodeBody(w, r, "name", "os_type", "architecture", "minimum_cpus", "minimum_memory_bytes", "global")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		format := "raw"
		firmware := "bios"
		tpmEnabled := false
		arch := "amd64"
		if src := m.vms[srcVMID]; src != nil {
			if toString(src["runtime"]) == "firecracker" {
				format = "firecracker_ext4"
			}
			if v := toString(src["firmware"]); v != "" {
				firmware = v
			}
			tpmEnabled = src["tpm_enabled"] == true
			if v := toString(src["architecture"]); v != "" {
				arch = v
			}
		}
		if v := toString(body["architecture"]); v != "" {
			arch = v
		}
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "image_ref": "vm://" + srcVMID,
			"os_type": "linux", "format": format, "architecture": arch, "firmware": firmware, "tpm_enabled": tpmEnabled,
			"minimum_cpus": 1, "minimum_memory_bytes": 536870912, "source_vm_id": srcVMID,
			"state": "ready", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.templates[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]any{"template": obj})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vm-snapshots/") && strings.HasSuffix(path, "/create-template"):
		parts := strings.Split(path, "/")
		projectID, snapID := parts[4], parts[6]
		body, ok := decodeBody(w, r, "name", "os_type", "architecture", "minimum_cpus", "minimum_memory_bytes", "global")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		arch := toString(body["architecture"])
		if arch == "" {
			arch = "amd64"
		}
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "image_ref": "vm-snapshot://" + snapID,
			"os_type": "linux", "format": "raw", "architecture": arch, "firmware": "bios", "tpm_enabled": false,
			"minimum_cpus": 1, "minimum_memory_bytes": 536870912, "source_vm_id": "",
			"state": "ready", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.templates[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]any{"template": obj})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.HasSuffix(path, "/resize"):
		parts := strings.Split(path, "/")
		vmID := parts[6]
		body, ok := decodeBody(w, r, "offering_id")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.vms[vmID]
		if obj == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "vm not found")
			return
		}
		obj["offering_id"] = body["offering_id"]
		if offering := m.vmOfferings[toString(body["offering_id"])]; offering != nil {
			for _, key := range []string{"cpus", "memory_bytes", "root_disk_bytes"} {
				if value, ok := offering[key]; ok {
					obj[key] = value
				}
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"vm": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.HasSuffix(path, "/nics"):
		parts := strings.Split(path, "/")
		vmID := parts[6]
		m.mu.Lock()
		items := listValues(m.vmNICs[vmID])
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"nics": items})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.HasSuffix(path, "/nics"):
		parts := strings.Split(path, "/")
		projectID, vmID := parts[4], parts[6]
		body, ok := decodeBody(w, r, "network_id")
		if !ok {
			return
		}
		m.mu.Lock()
		vm := m.vms[vmID]
		if vm == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "vm not found")
			return
		}
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "network_id": body["network_id"], "owner_type": "vm",
			"owner_id": vmID, "mac_address": "02:00:00:00:00:02", "ip_addresses": []any{}, "floating_ip": "",
			"state": "pending", "desired_generation": 1, "created_at": "2026-01-01T00:00:00Z",
		}
		if m.vmNICs[vmID] == nil {
			m.vmNICs[vmID] = map[string]map[string]any{}
		}
		m.vmNICs[vmID][id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"nic": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vms/") && strings.Contains(path, "/nics/"):
		parts := strings.Split(path, "/")
		vmID, portID := parts[6], parts[8]
		m.mu.Lock()
		if nics := m.vmNICs[vmID]; nics != nil {
			delete(nics, portID)
			if len(nics) == 0 {
				delete(m.vmNICs, vmID)
			}
		}
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.Contains(path, "/vms/") && strings.HasSuffix(path, "/actions"):
		parts := strings.Split(path, "/")
		id := parts[len(parts)-2]
		body, ok := decodeBody(w, r, "action")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.vms[id]
		if body["action"] == "delete" {
			delete(m.vms, id)
		}
		m.mu.Unlock()
		if obj == nil {
			writeProblem(w, http.StatusNotFound, "vm not found")
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"vm": obj, "job_id": "job-action"})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/volumes"):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		body, ok := decodeBody(w, r, "name", "zone_id", "storage_pool_id", "size_bytes", "format")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "zone_id": body["zone_id"], "name": body["name"],
			"size_bytes": body["size_bytes"], "format": body["format"], "state": "available",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		if value, ok := body["storage_pool_id"]; ok {
			obj["storage_pool_id"] = value
		}
		m.volumes[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"volume": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/volumes"):
		m.mu.Lock()
		items := listValues(m.volumes)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"volumes": items})
	case r.Method == http.MethodPost && strings.Contains(path, "/volumes/") && strings.HasSuffix(path, "/attach"):
		id := strings.Split(path, "/")[len(strings.Split(path, "/"))-2]
		body, ok := decodeBody(w, r, "vm_id", "device_name")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.volumes[id]
		obj["attached_vm_id"] = body["vm_id"]
		if device, ok := body["device_name"]; ok {
			obj["device_name"] = device
		}
		obj["state"] = "attached"
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"volume": obj})
	case r.Method == http.MethodPost && strings.Contains(path, "/volumes/") && strings.HasSuffix(path, "/detach"):
		id := strings.Split(path, "/")[len(strings.Split(path, "/"))-2]
		m.mu.Lock()
		obj := m.volumes[id]
		delete(obj, "attached_vm_id")
		delete(obj, "device_name")
		obj["state"] = "available"
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"volume": obj})
	case r.Method == http.MethodPost && strings.Contains(path, "/volumes/") && strings.HasSuffix(path, "/resize"):
		id := strings.Split(path, "/")[len(strings.Split(path, "/"))-2]
		body, ok := decodeBody(w, r, "size_bytes")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.volumes[id]
		obj["size_bytes"] = body["size_bytes"]
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"volume": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/volumes/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.volumes, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/security-groups"):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		body, ok := decodeBody(w, r, "name", "description")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "description": body["description"],
			"state": "enabled", "desired_generation": 1, "observed_generation": 1, "rules": []any{}, "port_ids": []any{},
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.securityGroups[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"security_group": obj})
	case r.Method == http.MethodGet && strings.Contains(path, "/security-groups/") && !strings.HasSuffix(path, "/rules"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		obj := m.securityGroups[id]
		m.mu.Unlock()
		if obj == nil {
			writeProblem(w, http.StatusNotFound, "security group not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"security_group": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/security-groups"):
		m.mu.Lock()
		items := listValues(m.securityGroups)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"security_groups": items})
	case r.Method == http.MethodDelete && strings.Contains(path, "/security-groups/") && !strings.Contains(path, "/rules"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.securityGroups, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"security_group": map[string]any{"id": id, "state": "deleting"}})
	case r.Method == http.MethodPost && strings.Contains(path, "/security-groups/") && strings.HasSuffix(path, "/rules"):
		parts := strings.Split(path, "/")
		groupID := parts[len(parts)-2]
		projectID := parts[4]
		body, ok := decodeBody(w, r, "direction", "priority", "action", "protocol", "remote_cidr", "port_start", "port_end")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "security_group_id": groupID,
			"direction": body["direction"], "priority": body["priority"], "action": body["action"],
			"protocol": body["protocol"], "remote_cidr": body["remote_cidr"], "created_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"port_start", "port_end"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.securityRules[id] = obj
		if group := m.securityGroups[groupID]; group != nil {
			rules, _ := group["rules"].([]any)
			group["rules"] = append(rules, obj)
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"rule": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/security-groups/") && strings.Contains(path, "/rules/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.securityRules, id)
		for _, group := range m.securityGroups {
			rules, _ := group["rules"].([]any)
			filtered := make([]any, 0, len(rules))
			for _, raw := range rules {
				if rule, ok := raw.(map[string]any); ok && toString(rule["id"]) == id {
					continue
				}
				filtered = append(filtered, raw)
			}
			group["rules"] = filtered
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/zones/") && strings.HasSuffix(path, "/provider-networks"):
		parts := strings.Split(path, "/")
		zoneID := parts[4]
		body, ok := decodeBody(w, r, "name", "physical_network", "vlan_id", "mtu", "ipv4_cidr", "ipv4_gateway", "ipv4_allocation_start", "ipv4_allocation_end", "ipv6_prefix", "ipv6_gateway")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "zone_id": zoneID, "name": body["name"], "physical_network": body["physical_network"],
			"vlan_id": body["vlan_id"], "mtu": body["mtu"], "state": "disabled",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"ipv4_cidr", "ipv4_gateway", "ipv4_allocation_start", "ipv4_allocation_end", "ipv6_prefix", "ipv6_gateway"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.providerNetworks[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"provider_network": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/zones/") && strings.HasSuffix(path, "/provider-networks"):
		m.mu.Lock()
		items := listValues(m.providerNetworks)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"provider_networks": items})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/zones/") && strings.Contains(path, "/provider-networks/"):
		parts := strings.Split(path, "/")
		id := parts[6]
		body, ok := decodeBody(w, r, "ipv4_allocation_start", "ipv4_allocation_end")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.providerNetworks[id]
		obj["ipv4_allocation_start"] = body["ipv4_allocation_start"]
		obj["ipv4_allocation_end"] = body["ipv4_allocation_end"]
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"provider_network": obj})
	case r.Method == http.MethodPost && strings.Contains(path, "/provider-networks/") && strings.HasSuffix(path, "/state"):
		parts := strings.Split(path, "/")
		id := parts[6]
		body, ok := decodeBody(w, r, "state")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.providerNetworks[id]
		obj["state"] = body["state"]
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"provider_network": obj})
	case r.Method == http.MethodPost && (path == "/api/v1/network-profiles" || path == "/api/v1/network-offerings"):
		body, ok := decodeBody(w, r, "name", "topology", "ipv4_enabled", "ipv6_enabled", "dhcp4_enabled", "dhcp6_enabled", "ra_enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "name": body["name"], "topology": body["topology"], "ipv4_enabled": body["ipv4_enabled"],
			"ipv6_enabled": body["ipv6_enabled"], "dhcp4_enabled": body["dhcp4_enabled"], "dhcp6_enabled": body["dhcp6_enabled"],
			"ra_enabled": body["ra_enabled"], "state": "enabled", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.networkOfferings[id] = obj
		m.mu.Unlock()
		if path == "/api/v1/network-profiles" {
			writeJSON(w, http.StatusCreated, map[string]any{"network_profile": obj})
		} else {
			writeJSON(w, http.StatusCreated, map[string]any{"offering": obj})
		}
	case r.Method == http.MethodGet && (path == "/api/v1/network-profiles" || path == "/api/v1/network-offerings"):
		m.mu.Lock()
		items := scopedValues(m.networkOfferings, "")
		m.mu.Unlock()
		if path == "/api/v1/network-profiles" {
			writeJSON(w, http.StatusOK, map[string]any{"network_profiles": items})
		} else {
			writeJSON(w, http.StatusOK, map[string]any{"offerings": items})
		}
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && (strings.HasSuffix(path, "/network-profiles") || strings.HasSuffix(path, "/network-offerings")):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		body, ok := decodeBody(w, r, "name", "topology", "ipv4_enabled", "ipv6_enabled", "dhcp4_enabled", "dhcp6_enabled", "ra_enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "topology": body["topology"], "ipv4_enabled": body["ipv4_enabled"],
			"ipv6_enabled": body["ipv6_enabled"], "dhcp4_enabled": body["dhcp4_enabled"], "dhcp6_enabled": body["dhcp6_enabled"],
			"ra_enabled": body["ra_enabled"], "state": "enabled", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.networkOfferings[id] = obj
		m.mu.Unlock()
		if strings.HasSuffix(path, "/network-profiles") {
			writeJSON(w, http.StatusCreated, map[string]any{"network_profile": obj})
		} else {
			writeJSON(w, http.StatusCreated, map[string]any{"offering": obj})
		}
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && (strings.HasSuffix(path, "/network-profiles") || strings.HasSuffix(path, "/network-offerings")):
		projectID := strings.Split(strings.TrimPrefix(path, "/api/v1/projects/"), "/")[0]
		m.mu.Lock()
		items := scopedValues(m.networkOfferings, projectID)
		m.mu.Unlock()
		if strings.HasSuffix(path, "/network-profiles") {
			writeJSON(w, http.StatusOK, map[string]any{"network_profiles": items})
		} else {
			writeJSON(w, http.StatusOK, map[string]any{"offerings": items})
		}
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && (strings.Contains(path, "/network-profiles/") || strings.Contains(path, "/network-offerings/")):
		parts := strings.Split(path, "/")
		id := parts[len(parts)-1]
		m.mu.Lock()
		_, ok := m.networkOfferings[id]
		if ok {
			delete(m.networkOfferings, id)
		}
		m.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"status": 404})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vpcs/") && strings.HasSuffix(path, "/routes"):
		parts := strings.Split(path, "/")
		projectID, vpcID := parts[4], parts[6]
		body, ok := decodeBody(w, r, "destination_cidr", "next_hop")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "vpc_id": vpcID, "project_id": projectID, "destination_cidr": body["destination_cidr"],
			"next_hop": body["next_hop"], "created_at": "2026-01-01T00:00:00Z",
		}
		m.routes[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"route": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vpcs/") && strings.Contains(path, "/routes/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.routes, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"route": map[string]any{"id": id}})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vpc-peerings"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "zone_id", "name", "vpc_a_id", "vpc_b_id")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "zone_id": body["zone_id"], "name": body["name"],
			"vpc_a_id": body["vpc_a_id"], "vpc_b_id": body["vpc_b_id"], "transit_cidr": "100.64.0.0/30",
			"state": "ready", "desired_generation": 1, "observed_generation": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.peerings[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"vpc_peering": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vpc-peerings"):
		m.mu.Lock()
		items := listValues(m.peerings)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"vpc_peerings": items})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vpc-peerings/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.peerings, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]any{"vpc_peering": map[string]any{"id": id, "state": "deleting"}})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/node-pools"):
		parts := strings.Split(path, "/")
		projectID, clusterID := parts[4], parts[6]
		body, ok := decodeBody(w, r, "name", "offering_id", "architecture", "template_id", "storage_pool_id", "desired_count", "autoscale_enabled", "min_nodes", "max_nodes", "labels", "taints")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "cluster_id": clusterID,
			"name": body["name"], "offering_id": body["offering_id"],
			"architecture": "amd64", "desired_count": 1, "ready_count": 0,
			"autoscale_enabled": false, "min_nodes": 0, "max_nodes": 5,
			"state": "ready", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"architecture", "template_id", "storage_pool_id", "desired_count", "autoscale_enabled", "min_nodes", "max_nodes", "labels", "taints"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.k3sNodePools[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"node_pool": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/node-pools"):
		parts := strings.Split(path, "/")
		clusterID := parts[6]
		m.mu.Lock()
		items := []any{}
		for _, pool := range m.k3sNodePools {
			if pool["cluster_id"] == clusterID {
				items = append(items, pool)
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"node_pools": items})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/node-pools/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		obj := m.k3sNodePools[id]
		m.mu.Unlock()
		if obj == nil {
			writeProblem(w, http.StatusNotFound, "node pool not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"node_pool": obj})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/node-pools/"):
		id := path[strings.LastIndex(path, "/")+1:]
		body, ok := decodeBody(w, r, "desired_count", "autoscale_enabled", "min_nodes", "max_nodes", "labels", "taints")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.k3sNodePools[id]
		for key, value := range body {
			obj[key] = value
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"node_pool": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/node-pools/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.k3sNodePools, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]any{"node_pool": map[string]any{"id": id, "state": "deleting"}})
	case r.Method == http.MethodPost && path == "/api/v1/backup-targets":
		body, ok := decodeBody(w, r, "name", "description", "kind", "enabled", "is_default", "s3_endpoint", "s3_region", "s3_bucket", "s3_prefix", "s3_access_key_id", "s3_secret_access_key", "s3_force_path_style", "s3_insecure_skip_verify", "s3_ca_cert_pem", "nfs_server", "nfs_export_path", "nfs_mount_options", "nfs_local_path")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "name": body["name"], "kind": body["kind"],
			"enabled": true, "is_default": false, "s3_region": "us-east-1",
			"has_secret_key":      body["s3_secret_access_key"] != nil && body["s3_secret_access_key"] != "",
			"s3_force_path_style": true, "s3_insecure_skip_verify": false,
			"has_ca_cert": body["s3_ca_cert_pem"] != nil && body["s3_ca_cert_pem"] != "",
			"created_at":  "2027-01-01T00:00:00Z", "updated_at": "2027-01-01T00:00:00Z",
		}
		for _, k := range []string{"description", "enabled", "is_default", "s3_endpoint", "s3_region", "s3_bucket", "s3_prefix", "s3_access_key_id", "s3_force_path_style", "s3_insecure_skip_verify", "nfs_server", "nfs_export_path", "nfs_mount_options", "nfs_local_path"} {
			if v, ok := body[k]; ok {
				obj[k] = v
			}
		}
		canonicalizeMockBackupTarget(obj)
		m.backupTargets[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"backup_target": obj})
	case r.Method == http.MethodGet && path == "/api/v1/backup-targets":
		m.mu.Lock()
		items := []any{}
		for _, item := range m.backupTargets {
			items = append(items, item)
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"backup_targets": items})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/backup-targets/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		obj := m.backupTargets[id]
		m.mu.Unlock()
		if obj == nil {
			writeProblem(w, http.StatusNotFound, "backup target not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"backup_target": obj})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/backup-targets/"):
		id := path[strings.LastIndex(path, "/")+1:]
		body, ok := decodeBody(w, r, "name", "description", "enabled", "is_default", "s3_endpoint", "s3_region", "s3_bucket", "s3_prefix", "s3_access_key_id", "s3_secret_access_key", "s3_force_path_style", "s3_insecure_skip_verify", "s3_ca_cert_pem", "nfs_server", "nfs_export_path", "nfs_mount_options", "nfs_local_path")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.backupTargets[id]
		for k, v := range body {
			if k == "s3_secret_access_key" || k == "s3_ca_cert_pem" {
				continue
			}
			obj[k] = v
		}
		canonicalizeMockBackupTarget(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"backup_target": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/backup-targets/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.backupTargets, id)
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/backup-policies"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "name", "source_type", "source_id", "backup_target_id", "interval_minutes", "retention_count", "retention_days", "quiesce", "enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		enabled := true
		if v, ok := body["enabled"].(bool); ok {
			enabled = v
		}
		retCount := 7
		if v, ok := body["retention_count"].(float64); ok && v > 0 {
			retCount = int(v)
		}
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"],
			"source_type": body["source_type"], "source_id": body["source_id"],
			"backup_target_id": body["backup_target_id"], "interval_minutes": body["interval_minutes"],
			"retention_count": retCount, "retention_days": body["retention_days"],
			"quiesce": body["quiesce"] == true, "enabled": enabled,
			"next_run_at": "2027-01-02T00:00:00Z", "created_at": "2027-01-01T00:00:00Z", "updated_at": "2027-01-01T00:00:00Z",
		}
		m.backupPolicies[id] = obj
		bid := m.id()
		m.backups[bid] = map[string]any{
			"id": bid, "project_id": projectID, "policy_id": id,
			"backup_target_id": body["backup_target_id"],
			"source_type":      body["source_type"], "source_id": body["source_id"],
			"source_name": "vm", "name": "auto-backup",
			"object_key": "backups/" + bid + ".raw", "size_bytes": 1073741824,
			"state": "ready", "created_at": "2027-01-01T00:00:00Z", "updated_at": "2027-01-01T00:00:00Z",
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"backup_policy": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/backup-policies"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		m.mu.Lock()
		items := []any{}
		for _, item := range m.backupPolicies {
			if item["project_id"] == projectID {
				items = append(items, item)
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"backup_policies": items})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/backup-policies/"):
		parts := strings.Split(path, "/")
		projectID, id := parts[4], parts[6]
		m.mu.Lock()
		obj := m.backupPolicies[id]
		m.mu.Unlock()
		if obj == nil || obj["project_id"] != projectID {
			writeProblem(w, http.StatusNotFound, "backup policy not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"backup_policy": obj})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/backup-policies/"):
		parts := strings.Split(path, "/")
		projectID, id := parts[4], parts[6]
		body, ok := decodeBody(w, r, "name", "backup_target_id", "interval_minutes", "retention_count", "retention_days", "quiesce", "enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.backupPolicies[id]
		if obj == nil || obj["project_id"] != projectID {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "backup policy not found")
			return
		}
		for k, v := range body {
			obj[k] = v
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"backup_policy": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/backup-policies/"):
		parts := strings.Split(path, "/")
		projectID, id := parts[4], parts[6]
		m.mu.Lock()
		if obj := m.backupPolicies[id]; obj != nil && obj["project_id"] == projectID {
			delete(m.backupPolicies, id)
		}
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/backups"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		m.mu.Lock()
		items := []any{}
		for _, item := range m.backups {
			if item["project_id"] == projectID {
				items = append(items, item)
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"backups": items})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/k3s-clusters"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "name", "network_id", "storage_pool_id", "runtime", "architecture", "cni", "k3s_version", "template_id", "control_plane_offering_id", "worker_offering_id", "control_plane_count", "worker_count", "autoscale_enabled", "min_workers", "max_workers", "scale_up_cpu_percent", "scale_down_cpu_percent", "cooldown_seconds", "auto_upgrade_enabled", "upgrade_channel", "auto_heal_enabled", "ssh_authorized_keys", "ssh_key_ids")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "network_id": body["network_id"],
			"k3s_version": body["k3s_version"], "template_id": body["template_id"],
			"control_plane_offering_id": body["control_plane_offering_id"], "worker_offering_id": body["worker_offering_id"],
			"runtime": "libvirt", "architecture": "amd64", "cni": "cilium", "control_plane_count": 1, "worker_count": 0,
			"autoscale_enabled": false, "min_workers": 0, "max_workers": 5, "scale_up_cpu_percent": 80,
			"scale_down_cpu_percent": 25, "cooldown_seconds": 300,
			"auto_upgrade_enabled": false, "upgrade_channel": "stable", "auto_heal_enabled": false, "api_endpoint": "https://k3s.example.invalid:6443",
			"kubeconfig_ready": true, "state": "ready", "desired_generation": 1, "observed_generation": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"storage_pool_id", "runtime", "cni", "control_plane_count", "worker_count", "autoscale_enabled", "min_workers", "max_workers", "scale_up_cpu_percent", "scale_down_cpu_percent", "cooldown_seconds", "auto_upgrade_enabled", "upgrade_channel", "auto_heal_enabled"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.k3sClusters[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"cluster": obj, "join_token": "K10test::server:test"})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/k3s-clusters"):
		m.mu.Lock()
		items := listValues(m.k3sClusters)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"clusters": items})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/k3s-clusters/") && !strings.HasSuffix(path, "/kubeconfig"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		obj := m.k3sClusters[id]
		m.mu.Unlock()
		if obj == nil {
			writeProblem(w, http.StatusNotFound, "cluster not found")
			return
		}
		nodes := []any{map[string]any{
			"id": "node-1", "cluster_id": id, "project_id": toString(obj["project_id"]), "role": "server",
			"ordinal": 1, "vm_id": "vm-node-1", "node_ip": "10.10.1.10", "k3s_version": toString(obj["k3s_version"]),
			"state": "ready", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}}
		writeJSON(w, http.StatusOK, map[string]any{"cluster": obj, "nodes": nodes})
	case r.Method == http.MethodPost && strings.Contains(path, "/k3s-clusters/") && strings.HasSuffix(path, "/scale"):
		parts := strings.Split(path, "/")
		id := parts[6]
		body, ok := decodeBody(w, r, "control_plane_count", "worker_count", "k3s_version", "autoscale_enabled", "min_workers", "max_workers", "scale_up_cpu_percent", "scale_down_cpu_percent", "cooldown_seconds", "auto_upgrade_enabled", "upgrade_channel", "auto_heal_enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.k3sClusters[id]
		for key, value := range body {
			obj[key] = value
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"cluster": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/k3s-clusters/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		obj := m.k3sClusters[id]
		delete(m.k3sClusters, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]any{"cluster": obj})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/instance-groups"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "name", "description")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{"id": id, "project_id": projectID, "name": body["name"], "description": body["description"], "vm_ids": []any{}, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"}
		m.instanceGroups[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"instance_group": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/instance-groups"):
		m.mu.Lock()
		items := listValues(m.instanceGroups)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"instance_groups": items})
	case r.Method == http.MethodPost && strings.Contains(path, "/instance-groups/") && strings.HasSuffix(path, "/vms"):
		parts := strings.Split(path, "/")
		id := parts[6]
		body, ok := decodeBody(w, r, "vm_id")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.instanceGroups[id]
		vms, _ := obj["vm_ids"].([]any)
		obj["vm_ids"] = append(vms, body["vm_id"])
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"instance_group": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/instance-groups/") && strings.Contains(path, "/vms/"):
		parts := strings.Split(path, "/")
		id, vmID := parts[6], parts[8]
		m.mu.Lock()
		obj := m.instanceGroups[id]
		filtered := []any{}
		if vms, ok := obj["vm_ids"].([]any); ok {
			for _, vm := range vms {
				if toString(vm) != vmID {
					filtered = append(filtered, vm)
				}
			}
		}
		obj["vm_ids"] = filtered
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"instance_group": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/instance-groups/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.instanceGroups, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"instance_group": map[string]any{"id": id}})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/affinity-groups"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "name", "type", "description")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{"id": id, "project_id": projectID, "name": body["name"], "type": body["type"], "description": body["description"], "vm_ids": []any{}, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"}
		m.affinityGroups[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"affinity_group": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/affinity-groups"):
		m.mu.Lock()
		items := listValues(m.affinityGroups)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"affinity_groups": items})
	case r.Method == http.MethodPost && strings.Contains(path, "/affinity-groups/") && strings.HasSuffix(path, "/vms"):
		parts := strings.Split(path, "/")
		id := parts[6]
		body, ok := decodeBody(w, r, "vm_id")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.affinityGroups[id]
		vms, _ := obj["vm_ids"].([]any)
		obj["vm_ids"] = append(vms, body["vm_id"])
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"affinity_group": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/affinity-groups/") && strings.Contains(path, "/vms/"):
		parts := strings.Split(path, "/")
		id, vmID := parts[6], parts[8]
		m.mu.Lock()
		obj := m.affinityGroups[id]
		filtered := []any{}
		if vms, ok := obj["vm_ids"].([]any); ok {
			for _, vm := range vms {
				if toString(vm) != vmID {
					filtered = append(filtered, vm)
				}
			}
		}
		obj["vm_ids"] = filtered
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"affinity_group": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/affinity-groups/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.affinityGroups, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"affinity_group": map[string]any{"id": id}})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/autoscale-groups"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "name", "template_id", "offering_id", "network_id", "storage_pool_id", "min_members", "max_members", "desired_members", "cooldown_seconds", "scale_up_cpu_percent", "scale_down_cpu_percent")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "template_id": body["template_id"], "offering_id": body["offering_id"],
			"min_members": 1, "max_members": 3, "desired_members": 1, "current_members": 0, "vm_ids": []any{},
			"cooldown_seconds": 300, "scale_up_cpu_percent": 80, "scale_down_cpu_percent": 25,
			"state": "enabled", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"network_id", "storage_pool_id", "min_members", "max_members", "desired_members", "cooldown_seconds", "scale_up_cpu_percent", "scale_down_cpu_percent"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.autoscaleGroups[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"autoscale_group": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/autoscale-groups"):
		m.mu.Lock()
		items := listValues(m.autoscaleGroups)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"autoscale_groups": items})
	case r.Method == http.MethodPost && strings.Contains(path, "/autoscale-groups/") && strings.HasSuffix(path, "/scale"):
		parts := strings.Split(path, "/")
		id := parts[6]
		body, ok := decodeBody(w, r, "min_members", "max_members", "desired_members", "state")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.autoscaleGroups[id]
		for key, value := range body {
			obj[key] = value
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"autoscale_group": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/autoscale-groups/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.autoscaleGroups, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"autoscale_group": map[string]any{"id": id}})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/isos"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "name", "url", "source_url", "source_sha256", "upload_pending", "os_type", "architecture", "firmware", "tpm_enabled", "bootable", "size_bytes")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"], "url": body["url"], "source_url": body["source_url"],
			"os_type": "linux", "architecture": "amd64", "firmware": "bios", "tpm_enabled": false, "bootable": true, "size_bytes": 0,
			"state": "ready", "stored": false,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		if strings.TrimSpace(toString(body["source_url"])) != "" {
			obj["stored"] = true
			obj["raw_sha256"] = strings.Repeat("a", 64)
		}
		if body["upload_pending"] == true {
			obj["state"] = "preparing"
			obj["stored"] = false
			obj["raw_sha256"] = ""
		}
		for _, key := range []string{"os_type", "architecture", "firmware", "tpm_enabled", "bootable", "size_bytes"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.isos[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"iso": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/isos"):
		m.mu.Lock()
		items := listValues(m.isos)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"isos": items})
	case r.Method == http.MethodPost && strings.Contains(path, "/isos/") && strings.HasSuffix(path, "/attach"):
		parts := strings.Split(path, "/")
		id := parts[6]
		body, ok := decodeBody(w, r, "vm_id")
		if !ok {
			return
		}
		vmID := toString(body["vm_id"])
		m.mu.Lock()
		obj := m.isos[id]
		if obj == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "iso not found")
			return
		}
		if obj["stored"] != true {
			m.mu.Unlock()
			writeProblem(w, http.StatusConflict, "iso has no stored artifact to attach")
			return
		}
		if prev := toString(obj["attached_vm_id"]); prev != "" && prev != vmID {
			m.mu.Unlock()
			writeProblem(w, http.StatusConflict, "iso is attached to another vm")
			return
		}
		vm := m.vms[vmID]
		if vm == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "vm not found")
			return
		}
		if old := toString(vm["iso_id"]); old != "" && old != id {
			if oldISO := m.isos[old]; oldISO != nil {
				delete(oldISO, "attached_vm_id")
			}
		}
		obj["attached_vm_id"] = vmID
		vm["iso_id"] = id
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"iso": obj})
	case r.Method == http.MethodPost && strings.Contains(path, "/isos/") && strings.HasSuffix(path, "/detach"):
		parts := strings.Split(path, "/")
		id := parts[6]
		m.mu.Lock()
		obj := m.isos[id]
		if obj == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "iso not found")
			return
		}
		if vmID := toString(obj["attached_vm_id"]); vmID != "" {
			if vm := m.vms[vmID]; vm != nil && toString(vm["iso_id"]) == id {
				delete(vm, "iso_id")
			}
		}
		delete(obj, "attached_vm_id")
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"iso": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/isos/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		if obj := m.isos[id]; obj != nil {
			if toString(obj["attached_vm_id"]) != "" {
				m.mu.Unlock()
				writeProblem(w, http.StatusConflict, "iso is attached")
				return
			}
		}
		delete(m.isos, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/floating-ips"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "zone_id", "provider_network_id", "address", "port_id")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "zone_id": body["zone_id"], "provider_network_id": body["provider_network_id"],
			"address": "203.0.113.10", "state": "ready", "desired_generation": 1, "observed_generation": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"address", "port_id"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.floatingIPs[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"floating_ip": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/floating-ips"):
		m.mu.Lock()
		items := listValues(m.floatingIPs)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"floating_ips": items})
	case r.Method == http.MethodPost && strings.Contains(path, "/floating-ips/") && strings.HasSuffix(path, "/associate"):
		parts := strings.Split(path, "/")
		id := parts[6]
		body, ok := decodeBody(w, r, "port_id")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.floatingIPs[id]
		obj["port_id"] = body["port_id"]
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"floating_ip": obj})
	case r.Method == http.MethodPost && strings.Contains(path, "/floating-ips/") && strings.HasSuffix(path, "/disassociate"):
		parts := strings.Split(path, "/")
		id := parts[6]
		m.mu.Lock()
		obj := m.floatingIPs[id]
		delete(obj, "port_id")
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"floating_ip": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/floating-ips/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.floatingIPs, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"floating_ip": map[string]any{"id": id, "state": "deleting"}})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/load-balancers"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "vpc_id", "name", "vip", "protocol", "vip_port", "backends")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "zone_id": "zone-1", "vpc_id": body["vpc_id"], "name": body["name"],
			"vip": body["vip"], "protocol": body["protocol"], "vip_port": body["vip_port"], "backends": body["backends"],
			"state": "ready", "desired_generation": 1, "observed_generation": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		m.loadBalancers[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"load_balancer": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/load-balancers"):
		m.mu.Lock()
		items := listValues(m.loadBalancers)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"load_balancers": items})
	case r.Method == http.MethodPut && strings.Contains(path, "/load-balancers/"):
		id := path[strings.LastIndex(path, "/")+1:]
		body, ok := decodeBody(w, r, "backends")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.loadBalancers[id]
		obj["backends"] = body["backends"]
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"load_balancer": obj})
	case r.Method == http.MethodDelete && strings.Contains(path, "/load-balancers/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.loadBalancers, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]any{"load_balancer": map[string]any{"id": id, "state": "deleting"}})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/port-forwarding"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "floating_ip_id", "name", "protocol", "public_port", "target_ip", "private_port")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "floating_ip_id": body["floating_ip_id"], "name": body["name"],
			"protocol": body["protocol"], "public_port": body["public_port"], "target_ip": body["target_ip"],
			"private_port": body["private_port"], "state": "ready", "created_at": "2026-01-01T00:00:00Z",
		}
		m.portForwardings[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"rule": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/port-forwarding"):
		m.mu.Lock()
		items := listValues(m.portForwardings)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"rules": items})
	case r.Method == http.MethodDelete && strings.Contains(path, "/port-forwarding/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.portForwardings, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vpn-tunnels"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "vpc_id", "name", "protocol", "peer_gateway_ip", "peer_cidr", "ike_policy", "esp_policy", "pre_shared_key")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		_, hasPSK := body["pre_shared_key"]
		obj := map[string]any{
			"id": id, "project_id": projectID, "vpc_id": body["vpc_id"], "name": body["name"], "protocol": "ipsec",
			"peer_gateway_ip": body["peer_gateway_ip"], "peer_cidr": body["peer_cidr"], "ike_policy": "aes256-sha256-modp2048",
			"esp_policy": "aes256-sha256", "has_psk": hasPSK, "state": "ready",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"protocol", "ike_policy", "esp_policy"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.vpnTunnels[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"tunnel": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vpn-tunnels"):
		m.mu.Lock()
		items := listValues(m.vpnTunnels)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"tunnels": items})
	case r.Method == http.MethodDelete && strings.Contains(path, "/vpn-tunnels/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.vpnTunnels, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/bgp-peers"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "vpc_id", "name", "local_asn", "peer_asn", "peer_ip", "hold_time_seconds", "advertise_subnets")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "vpc_id": body["vpc_id"], "name": body["name"],
			"local_asn": body["local_asn"], "peer_asn": body["peer_asn"], "peer_ip": body["peer_ip"],
			"hold_time_seconds": 90, "advertise_subnets": true, "state": "established",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"hold_time_seconds", "advertise_subnets"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.bgpPeers[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"peer": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/bgp-peers"):
		m.mu.Lock()
		items := listValues(m.bgpPeers)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"peers": items})
	case r.Method == http.MethodDelete && strings.Contains(path, "/bgp-peers/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.bgpPeers, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && path == "/api/v1/api-keys":
		body, ok := decodeBody(w, r, "name", "expires_in_days")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "name": body["name"], "key_prefix": "lve_ak_test", "issuer": "https://issuer.example.invalid",
			"subject": "test-user", "principal_type": "user", "state": "active", "created_at": "2026-01-01T00:00:00Z",
		}
		if value, ok := body["expires_in_days"]; ok {
			obj["expires_at"] = "2027-01-01T00:00:00Z"
			_ = value
		}
		m.apiKeys[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"api_key": obj, "secret": "lve_ak_secret_once"})
	case r.Method == http.MethodGet && path == "/api/v1/api-keys":
		m.mu.Lock()
		items := listValues(m.apiKeys)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"api_keys": items})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/api-keys/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.apiKeys, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodGet && path == "/api/v1/cluster/smtp":
		m.mu.Lock()
		obj := map[string]any{}
		for key, value := range m.smtpSettings {
			if key != "password" {
				obj[key] = value
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"smtp": obj})
	case r.Method == http.MethodPut && path == "/api/v1/cluster/smtp":
		body, ok := decodeBody(w, r, "enabled", "host", "port", "tls_mode", "username", "password", "from_address", "from_name", "notify_invites", "notify_alerts", "alert_recipients", "min_alert_severity")
		if !ok {
			return
		}
		m.mu.Lock()
		for key, value := range body {
			if key == "password" {
				m.smtpSettings["has_password"] = toString(value) != ""
				continue
			}
			m.smtpSettings[key] = value
		}
		m.smtpSettings["updated_at"] = "2026-01-02T00:00:00Z"
		obj := map[string]any{}
		for key, value := range m.smtpSettings {
			if key != "password" {
				obj[key] = value
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"smtp": obj})
	case r.Method == http.MethodPost && path == "/api/v1/cluster/oidc-providers":
		body, ok := decodeBody(w, r, "name", "display_name", "preset", "issuer", "client_id", "client_secret", "redirect_url", "auth_url", "token_url", "jwks_url", "scopes", "enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "name": body["name"], "display_name": body["name"], "preset": "oidc", "issuer": body["issuer"],
			"client_id": body["client_id"], "has_client_secret": true, "redirect_url": body["redirect_url"],
			"scopes": []any{"openid", "email", "profile"}, "enabled": true,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, key := range []string{"display_name", "preset", "auth_url", "token_url", "jwks_url", "scopes", "enabled"} {
			if value, ok := body[key]; ok {
				obj[key] = value
			}
		}
		m.oidcProviders[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"oidc_provider": obj})
	case r.Method == http.MethodGet && path == "/api/v1/cluster/oidc-providers":
		m.mu.Lock()
		items := listValues(m.oidcProviders)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"oidc_providers": items})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/cluster/oidc-providers/"):
		id := path[strings.LastIndex(path, "/")+1:]
		body, ok := decodeBody(w, r, "name", "display_name", "preset", "issuer", "client_id", "client_secret", "redirect_url", "auth_url", "token_url", "jwks_url", "scopes", "enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.oidcProviders[id]
		for key, value := range body {
			if key != "client_secret" {
				obj[key] = value
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"oidc_provider": obj})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/cluster/oidc-providers/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.oidcProviders, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/members"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "issuer", "subject", "principal_type", "role")
		if !ok {
			return
		}
		m.mu.Lock()
		id := ""
		for existingID, existing := range m.projectMembers {
			if toString(existing["issuer"]) == toString(body["issuer"]) && toString(existing["subject"]) == toString(body["subject"]) {
				id = existingID
				break
			}
		}
		if id == "" {
			id = m.id()
		}
		obj := map[string]any{"id": id, "project_id": projectID, "issuer": body["issuer"], "subject": body["subject"], "principal_type": body["principal_type"], "role": body["role"]}
		m.projectMembers[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"member": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/members"):
		m.mu.Lock()
		items := listValues(m.projectMembers)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"members": items})
	case r.Method == http.MethodDelete && strings.Contains(path, "/projects/") && strings.Contains(path, "/members/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.projectMembers, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/accounts/") && strings.HasSuffix(path, "/members"):
		parts := strings.Split(path, "/")
		accountID := parts[4]
		body, ok := decodeBody(w, r, "issuer", "subject", "principal_type", "role")
		if !ok {
			return
		}
		m.mu.Lock()
		id := ""
		for existingID, existing := range m.accountMembers {
			if toString(existing["issuer"]) == toString(body["issuer"]) && toString(existing["subject"]) == toString(body["subject"]) {
				id = existingID
				break
			}
		}
		if id == "" {
			id = m.id()
		}
		obj := map[string]any{"id": id, "account_id": accountID, "issuer": body["issuer"], "subject": body["subject"], "principal_type": body["principal_type"], "role": body["role"]}
		m.accountMembers[id] = obj
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"member": obj})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/accounts/") && strings.HasSuffix(path, "/members"):
		m.mu.Lock()
		items := listValues(m.accountMembers)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"members": items})
	case r.Method == http.MethodDelete && strings.Contains(path, "/accounts/") && strings.Contains(path, "/members/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.accountMembers, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vpcs/") && strings.HasSuffix(path, "/dns-records"):
		parts := strings.Split(path, "/")
		projectID, vpcID := parts[4], parts[6]
		body, ok := decodeBody(w, r, "hostname", "ip_addresses")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "vpc_id": vpcID,
			"hostname": body["hostname"], "ip_addresses": body["ip_addresses"],
			"created_at": "2026-12-31T00:00:00Z", "updated_at": "2026-12-31T00:00:00Z",
		}
		m.vpcDNSRecords[id] = obj
		resp := maps.Clone(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"record": resp})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vpcs/") && strings.HasSuffix(path, "/dns-records"):
		parts := strings.Split(path, "/")
		vpcID := parts[6]
		m.mu.Lock()
		items := make([]map[string]any, 0, len(m.vpcDNSRecords))
		for _, rec := range m.vpcDNSRecords {
			if toString(rec["vpc_id"]) == vpcID {
				items = append(items, maps.Clone(rec))
			}
		}
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"records": items, "auto_records": []map[string]any{}})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vpcs/") && strings.Contains(path, "/dns-records/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.vpcDNSRecords, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && path == "/api/v1/cluster/alert-webhooks":
		body, ok := decodeBody(w, r, "name", "url", "secret", "min_severity", "categories", "enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		enabled := true
		if v, exists := body["enabled"].(bool); exists {
			enabled = v
		}
		categories := []any{}
		if v, exists := body["categories"].([]any); exists {
			categories = v
		}
		obj := map[string]any{
			"id": id, "name": body["name"], "url": body["url"],
			"min_severity": body["min_severity"], "categories": categories,
			"enabled": enabled, "has_secret": toString(body["secret"]) != "",
			"last_status_code": float64(0), "last_error": "", "last_delivered_at": "",
			"created_at": "2026-12-31T00:00:00Z", "updated_at": "2026-12-31T00:00:00Z",
		}
		m.alertWebhooks[id] = obj
		resp := maps.Clone(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"webhook": resp})
	case r.Method == http.MethodGet && path == "/api/v1/cluster/alert-webhooks":
		m.mu.Lock()
		items := listValues(m.alertWebhooks)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"webhooks": items})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/cluster/alert-webhooks/"):
		id := path[strings.LastIndex(path, "/")+1:]
		body, ok := decodeBody(w, r, "name", "url", "secret", "min_severity", "categories", "enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.alertWebhooks[id]
		if obj == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "webhook not found")
			return
		}
		for k, v := range body {
			if k == "secret" {
				obj["has_secret"] = toString(v) != ""
				continue
			}
			obj[k] = v
		}
		obj["updated_at"] = "2026-12-31T00:00:01Z"
		resp := maps.Clone(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"webhook": resp})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/cluster/alert-webhooks/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.alertWebhooks, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/volume-snapshots"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "volume_id", "name", "description")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "volume_id": body["volume_id"],
			"name": body["name"], "description": toString(body["description"]),
			"size_bytes": float64(1073741824), "format": "raw",
			"host_id": testPCIHostID, "storage_pool_id": "pool-1",
			"error": "", "policy_id": "", "state": "ready",
			"created_at": "2026-12-31T00:00:00Z",
		}
		m.volumeSnapshots[id] = obj
		resp := maps.Clone(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"snapshot": resp})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/volume-snapshots"):
		m.mu.Lock()
		items := listValues(m.volumeSnapshots)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"snapshots": items})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/volume-snapshots/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.volumeSnapshots, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vm-snapshots"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "vm_id", "name", "description", "include_memory", "quiesce")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		obj := map[string]any{
			"id": id, "project_id": projectID, "vm_id": body["vm_id"],
			"name": body["name"], "description": toString(body["description"]),
			"size_bytes": float64(10737418240), "host_id": testPCIHostID,
			"disks": []map[string]any{
				{"kind": "root", "disk_id": "disk-1", "volume_id": "", "device_name": "vda", "format": "qcow2", "size_bytes": float64(10737418240), "storage_pool_id": "pool-1"},
			},
			"error": "", "policy_id": "", "state": "ready",
			"created_at": "2026-12-31T00:00:00Z",
		}
		m.vmSnapshots[id] = obj
		resp := maps.Clone(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"snapshot": resp})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/vm-snapshots"):
		m.mu.Lock()
		items := listValues(m.vmSnapshots)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"snapshots": items})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/vm-snapshots/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.vmSnapshots, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/snapshot-policies"):
		parts := strings.Split(path, "/")
		projectID := parts[4]
		body, ok := decodeBody(w, r, "name", "target_type", "target_id", "interval_minutes", "retention_count", "retention_days", "quiesce", "enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		id := m.id()
		enabled := true
		if v, exists := body["enabled"].(bool); exists {
			enabled = v
		}
		obj := map[string]any{
			"id": id, "project_id": projectID, "name": body["name"],
			"target_type": body["target_type"], "target_id": body["target_id"],
			"interval_minutes": body["interval_minutes"], "retention_count": body["retention_count"],
			"retention_days": body["retention_days"], "quiesce": body["quiesce"],
			"enabled": enabled, "last_run_at": "", "next_run_at": "2026-12-31T01:00:00Z",
			"last_error": "", "created_at": "2026-12-31T00:00:00Z", "updated_at": "2026-12-31T00:00:00Z",
		}
		m.snapshotPolicies[id] = obj
		resp := maps.Clone(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"policy": resp})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/projects/") && strings.HasSuffix(path, "/snapshot-policies"):
		m.mu.Lock()
		items := listValues(m.snapshotPolicies)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"policies": items})
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/snapshot-policies/"):
		id := path[strings.LastIndex(path, "/")+1:]
		body, ok := decodeBody(w, r, "name", "interval_minutes", "retention_count", "retention_days", "quiesce", "enabled")
		if !ok {
			return
		}
		m.mu.Lock()
		obj := m.snapshotPolicies[id]
		if obj == nil {
			m.mu.Unlock()
			writeProblem(w, http.StatusNotFound, "policy not found")
			return
		}
		for k, v := range body {
			obj[k] = v
		}
		obj["updated_at"] = "2026-12-31T00:00:01Z"
		resp := maps.Clone(obj)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"policy": resp})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/projects/") && strings.Contains(path, "/snapshot-policies/"):
		id := path[strings.LastIndex(path, "/")+1:]
		m.mu.Lock()
		delete(m.snapshotPolicies, id)
		m.mu.Unlock()
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeProblem(w, http.StatusNotFound, fmt.Sprintf("unhandled %s %s", r.Method, path))
	}
}

func TestCLIApplyPlanAndDestroy(t *testing.T) {
	tofu, err := exec.LookPath("/opt/homebrew/bin/tofu")
	if err != nil {
		tofu, err = exec.LookPath("tofu")
	}
	if err != nil {
		t.Skip("tofu is not installed")
	}

	api := newMockAPI()
	server := httptest.NewServer(api)
	defer server.Close()

	config := fmt.Sprintf(`
terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {
  endpoint = %q
  api_key  = "lve_ak_test"
}

resource "latticeve_account" "test" {
  name = "test-account"
}

resource "latticeve_project" "test" {
  account_id = latticeve_account.test.id
  name       = "test-project"
  quotas = {
    instances = 10
  }
}

resource "latticeve_zone" "test" {
  name        = "test-zone"
  description = "test zone"
}

resource "latticeve_storage_pool" "test" {
  zone_id        = latticeve_zone.test.id
  name           = "local-ssd"
  backend        = "directory"
  capacity_bytes = 1073741824

  backend_config {
    path = "/var/lib/latticeve/pools/local-ssd"
  }
}

resource "latticeve_storage_pool" "ceph" {
  zone_id        = latticeve_zone.test.id
  name           = "ceph-rbd"
  backend        = "ceph"
  capacity_bytes = 10737418240

  backend_config {
    monitors   = "10.0.0.10:6789"
    ceph_pool  = "latticeve"
    ceph_user  = "client.latticeve"
    ceph_secret = "AQB-ceph-secret"
  }
}

resource "latticeve_template" "test" {
  name                = "ubuntu"
  image_ref           = "ubuntu-24.04"
  source_url          = "https://example.com/ubuntu.raw"
  os_type             = "linux"
  minimum_cpus        = 1
  minimum_memory_bytes = 1073741824
}

resource "latticeve_instance_type" "primary" {
  name            = "medium"
  cpus            = 2
  memory_bytes    = 2147483648
  root_disk_bytes = 21474836480
}

resource "latticeve_instance_type" "project_private" {
  project_id      = latticeve_project.test.id
  name            = "proj-small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_vm_offering" "test" {
  name            = "small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_ssh_key" "test" {
  project_id = latticeve_project.test.id
  name       = "ops"
}

resource "latticeve_vpc" "test" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "main"
  cidr       = "10.10.0.0/24"
}

resource "latticeve_network" "test" {
  project_id  = latticeve_project.test.id
  zone_id     = latticeve_zone.test.id
  offering_id = "offering-net"
  vpc_id      = latticeve_vpc.test.id
  name        = "app"
  ipv4_cidr   = "10.10.1.0/24"
}

resource "latticeve_vm" "test" {
  project_id     = latticeve_project.test.id
  name           = "web"
  template_id    = latticeve_template.test.id
  offering_id    = latticeve_vm_offering.test.id
  network_id     = latticeve_network.test.id
  storage_pool_id = latticeve_storage_pool.test.id
  ssh_key_ids    = [latticeve_ssh_key.test.id]
}

resource "latticeve_volume" "test" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "data"
  size_bytes = 1073741824
  storage_pool_id = latticeve_storage_pool.test.id
  vm_id      = latticeve_vm.test.id
}

resource "latticeve_security_group" "test" {
  project_id  = latticeve_project.test.id
  name        = "web"
  description = "web traffic"
}

resource "latticeve_security_group_rule" "test" {
  project_id        = latticeve_project.test.id
  security_group_id = latticeve_security_group.test.id
  direction         = "ingress"
  priority          = 100
  action            = "allow"
  protocol          = "tcp"
  remote_cidr       = "0.0.0.0/0"
  port_start        = 80
  port_end          = 80
}

output "storage_pool_shared" {
  value = latticeve_storage_pool.test.shared
}

output "storage_pool_config_path" {
  value = latticeve_storage_pool.test.backend_config[0].path
}

output "ceph_pool_has_secret" {
  value = latticeve_storage_pool.ceph.has_secret
}

output "ceph_pool_monitors" {
  value = latticeve_storage_pool.ceph.backend_config[0].monitors
}

output "ssh_public_key" {
  value = latticeve_ssh_key.test.public_key
}

output "vpc_state" {
  value = latticeve_vpc.test.state
}

output "vm_runtime" {
  value = latticeve_vm.test.runtime
}

output "vm_job_id" {
  value = latticeve_vm.test.job_id
}

output "volume_state" {
  value = latticeve_volume.test.state
}

output "rule_protocol" {
  value = latticeve_security_group_rule.test.protocol
}

data "latticeve_accounts" "all" {
  depends_on = [latticeve_account.test]
}

data "latticeve_projects" "all" {
  account_id = latticeve_account.test.id
  depends_on = [latticeve_project.test]
}

data "latticeve_zones" "all" {
  depends_on = [latticeve_zone.test]
}

data "latticeve_storage_pools" "all" {
  zone_id    = latticeve_zone.test.id
  depends_on = [latticeve_storage_pool.test]
}

data "latticeve_storage_pools" "local" {
  zone_id    = latticeve_zone.test.id
  name       = "local-ssd"
  depends_on = [latticeve_storage_pool.test]
}

data "latticeve_templates" "all" {
  depends_on = [latticeve_template.test]
}

data "latticeve_instance_types" "all" {
  depends_on = [latticeve_instance_type.primary, latticeve_instance_type.project_private, latticeve_vm_offering.test]
}

data "latticeve_vm_offerings" "all" {
  depends_on = [latticeve_instance_type.primary, latticeve_instance_type.project_private, latticeve_vm_offering.test]
}

data "latticeve_ssh_keys" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_ssh_key.test]
}

data "latticeve_vpcs" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_vpc.test]
}

data "latticeve_networks" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_network.test]
}

data "latticeve_vms" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_vm.test]
}

data "latticeve_volumes" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_volume.test]
}

data "latticeve_security_groups" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_security_group_rule.test]
}

output "data_accounts_count" {
  value = length(data.latticeve_accounts.all.items)
}

output "data_projects_count" {
  value = length(data.latticeve_projects.all.items)
}

output "data_zones_count" {
  value = length(data.latticeve_zones.all.items)
}

output "data_storage_pools_count" {
  value = length(data.latticeve_storage_pools.all.items)
}

output "data_storage_pool_path" {
  value = data.latticeve_storage_pools.local.items[0].backend_config[0].path
}

output "data_templates_count" {
  value = length(data.latticeve_templates.all.items)
}

output "data_instance_types_count" {
  value = length(data.latticeve_instance_types.all.items)
}

output "data_vm_offerings_count" {
  value = length(data.latticeve_vm_offerings.all.items)
}

output "data_ssh_keys_count" {
  value = length(data.latticeve_ssh_keys.all.items)
}

output "data_vpcs_count" {
  value = length(data.latticeve_vpcs.all.items)
}

output "data_networks_count" {
  value = length(data.latticeve_networks.all.items)
}

output "data_vms_count" {
  value = length(data.latticeve_vms.all.items)
}

output "data_volumes_count" {
  value = length(data.latticeve_volumes.all.items)
}

output "data_security_groups_count" {
  value = length(data.latticeve_security_groups.all.items)
}
`, server.URL)

	tmp := t.TempDir()
	providerDir := filepath.Join(tmp, "providers")
	if err := os.MkdirAll(providerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(providerDir, "terraform-provider-latticeve"), ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building provider: %v\n%s", err, out)
	}

	workDir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "main.tf"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cliConfig := fmt.Sprintf("provider_installation {\n  dev_overrides {\n    \"latticeve/latticeve\" = %q\n  }\n  direct {}\n}\n", providerDir)
	cliConfigPath := filepath.Join(tmp, "terraform.rc")
	if err := os.WriteFile(cliConfigPath, []byte(cliConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "TF_CLI_CONFIG_FILE="+cliConfigPath, "CHECKPOINT_DISABLE=1", "TF_IN_AUTOMATION=1")
	run := func(args ...string) (string, error) {
		cmd := exec.Command(tofu, args...)
		cmd.Dir = workDir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	applyOut, err := run("apply", "-auto-approve", "-input=false", "-no-color")
	if err != nil {
		t.Fatalf("tofu apply failed: %v\n%s", err, applyOut)
	}
	outputOut, err := run("output", "-json")
	if err != nil {
		t.Fatalf("tofu output failed: %v\n%s", err, outputOut)
	}
	var outputs map[string]struct {
		Value any `json:"value"`
	}
	if err := json.Unmarshal([]byte(outputOut), &outputs); err != nil {
		t.Fatalf("parsing outputs: %v\n%s", err, outputOut)
	}
	expectOutput := func(name string, want any) {
		t.Helper()
		got, ok := outputs[name]
		if !ok {
			t.Errorf("missing output %s", name)
			return
		}
		if fmt.Sprint(got.Value) != fmt.Sprint(want) {
			t.Errorf("output %s = %v, want %v", name, got.Value, want)
		}
	}
	expectOutput("storage_pool_shared", false)
	expectOutput("storage_pool_config_path", "/var/lib/latticeve/pools/local-ssd")
	expectOutput("ceph_pool_has_secret", true)
	expectOutput("ceph_pool_monitors", "10.0.0.10:6789")
	expectOutput("ssh_public_key", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGenerated")
	expectOutput("vpc_state", "ready")
	expectOutput("vm_runtime", "libvirt")
	expectOutput("vm_job_id", "job-create")
	expectOutput("volume_state", "attached")
	expectOutput("rule_protocol", "tcp")
	expectOutput("data_accounts_count", 1)
	expectOutput("data_projects_count", 1)
	expectOutput("data_zones_count", 1)
	expectOutput("data_storage_pools_count", 2)
	expectOutput("data_storage_pool_path", "/var/lib/latticeve/pools/local-ssd")
	expectOutput("data_templates_count", 1)
	expectOutput("data_instance_types_count", 2)
	expectOutput("data_vm_offerings_count", 2)
	expectOutput("data_ssh_keys_count", 1)
	expectOutput("data_vpcs_count", 1)
	expectOutput("data_networks_count", 1)
	expectOutput("data_vms_count", 1)
	expectOutput("data_volumes_count", 1)
	expectOutput("data_security_groups_count", 1)

	planOut, err := run("plan", "-detailed-exitcode", "-input=false", "-no-color")
	if err != nil {
		t.Fatalf("tofu plan after apply should be clean: %v\n%s", err, planOut)
	}

	destroyOut, err := run("destroy", "-auto-approve", "-input=false", "-no-color")
	if err != nil {
		t.Fatalf("tofu destroy failed: %v\n%s", err, destroyOut)
	}
	stateOut, err := run("state", "list")
	if err != nil {
		t.Fatalf("tofu state list failed: %v\n%s", err, stateOut)
	}
	if strings.TrimSpace(stateOut) != "" {
		t.Errorf("state should be empty after destroy, got:\n%s", stateOut)
	}
	api.mu.Lock()
	remainingProjects := len(api.projects)
	remainingZones := len(api.zones)
	remainingVPCs := len(api.vpcs)
	api.mu.Unlock()
	if remainingProjects != 0 || remainingZones != 0 || remainingVPCs != 0 {
		t.Errorf("expected projects/zones/vpcs deleted on destroy, got projects=%d zones=%d vpcs=%d", remainingProjects, remainingZones, remainingVPCs)
	}

	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.sshKeys) != 0 || len(api.vpcs) != 0 || len(api.networks) != 0 || len(api.vms) != 0 || len(api.volumes) != 0 || len(api.securityGroups) != 0 || len(api.securityRules) != 0 {
		t.Errorf("deletable resources should be removed from mock API: ssh=%d vpcs=%d networks=%d vms=%d volumes=%d sg=%d rules=%d",
			len(api.sshKeys), len(api.vpcs), len(api.networks), len(api.vms), len(api.volumes), len(api.securityGroups), len(api.securityRules))
	}
}

func TestCLIAdditionalResources(t *testing.T) {
	tofu, err := exec.LookPath("/opt/homebrew/bin/tofu")
	if err != nil {
		tofu, err = exec.LookPath("tofu")
	}
	if err != nil {
		t.Skip("tofu is not installed")
	}

	api := newMockAPI()
	server := httptest.NewServer(api)
	defer server.Close()

	config := fmt.Sprintf(`
terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {
  endpoint = %q
  api_key  = "lve_ak_test"
}

resource "latticeve_account" "test" {
  name = "acct"
}

resource "latticeve_project" "test" {
  account_id = latticeve_account.test.id
  name       = "proj"
}

resource "latticeve_zone" "test" {
  name        = "zone"
  description = "zone"
}

resource "latticeve_template" "test" {
  name                 = "ubuntu"
  image_ref            = "ubuntu-24.04"
  source_url           = "https://example.com/ubuntu.raw"
  os_type              = "linux"
  minimum_cpus         = 1
  minimum_memory_bytes = 1073741824
}

resource "latticeve_instance_type" "primary" {
  name            = "medium"
  cpus            = 2
  memory_bytes    = 2147483648
  root_disk_bytes = 21474836480
}

resource "latticeve_instance_type" "project_private" {
  project_id      = latticeve_project.test.id
  name            = "proj-small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_vm_offering" "test" {
  name            = "small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_network_profile" "primary" {
  name           = "routed-v4"
  topology       = "routed"
  ipv4_enabled   = true
  ipv6_enabled   = false
  dhcp4_enabled  = true
  dhcp6_enabled  = false
  ra_enabled     = false
}

resource "latticeve_network_profile" "project_private" {
  project_id     = latticeve_project.test.id
  name           = "proj-routed"
  topology       = "routed"
  ipv4_enabled   = true
  ipv6_enabled   = false
  dhcp4_enabled  = true
  dhcp6_enabled  = false
  ra_enabled     = false
}

resource "latticeve_network_offering" "test" {
  name           = "l2"
  topology       = "l2"
  ipv4_enabled   = true
  ipv6_enabled   = false
  dhcp4_enabled  = true
  dhcp6_enabled  = false
  ra_enabled     = false
}

resource "latticeve_provider_network" "test" {
  zone_id          = latticeve_zone.test.id
  name             = "phys"
  physical_network = "physnet1"
  vlan_id          = 100
  mtu              = 1500
  state            = "enabled"
}

resource "latticeve_vpc" "a" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "a"
  cidr       = "10.20.0.0/24"
}

resource "latticeve_vpc" "b" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "b"
  cidr       = "10.21.0.0/24"
}

resource "latticeve_network" "test" {
  project_id  = latticeve_project.test.id
  zone_id     = latticeve_zone.test.id
  offering_id = latticeve_network_offering.test.id
  vpc_id      = latticeve_vpc.a.id
  name        = "net"
  ipv4_cidr   = "10.20.1.0/24"
}

resource "latticeve_vm" "test" {
  project_id  = latticeve_project.test.id
  name        = "vm"
  template_id = latticeve_template.test.id
  offering_id = latticeve_vm_offering.test.id
  network_id  = latticeve_network.test.id
  firmware    = "uefi_secure"
  tpm_enabled = true
}

resource "latticeve_vm" "cloned" {
  project_id      = latticeve_project.test.id
  name            = "vm-cloned"
  source_vm_id    = latticeve_vm.test.id
  include_volumes = false
}

resource "latticeve_template" "exported_from_vm" {
  project_id   = latticeve_project.test.id
  name         = "exported-vm-tpl"
  source_vm_id = latticeve_vm.test.id
}

resource "latticeve_vm_nic" "test" {
  project_id = latticeve_project.test.id
  vm_id      = latticeve_vm.test.id
  network_id = latticeve_network.test.id
}

resource "latticeve_host_pci_device" "test" {
  zone_id             = "11111111-1111-4111-8111-111111111111"
  host_id             = "22222222-2222-4222-8222-222222222222"
  device_id           = "55555555-5555-4555-8555-555555555555"
  passthrough_enabled = true
}

resource "latticeve_vm_pci_device" "test" {
  project_id    = latticeve_project.test.id
  vm_id         = latticeve_vm.test.id
  pci_device_id = latticeve_host_pci_device.test.device_id
}

data "latticeve_host_pci_devices" "all" {
  zone_id             = "11111111-1111-4111-8111-111111111111"
  host_id             = "22222222-2222-4222-8222-222222222222"
  passthrough_enabled = true
  depends_on          = [latticeve_host_pci_device.test]
}

data "latticeve_pci_devices" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_vm_pci_device.test]
}

data "latticeve_secondary_storage" "current" {}

resource "latticeve_backup_target" "test" {
  name                 = "  minio-backups  "
  description          = "  primary  "
  kind                 = "s3"
  is_default           = true
  s3_endpoint          = "https://minio.lab.internal:9000/"
  s3_bucket            = "latticeve-backups"
  s3_prefix            = "/lab/"
  s3_access_key_id     = "minioadmin"
  s3_secret_access_key = "test-secret"
}

data "latticeve_backup_targets" "all" {
  target_id = latticeve_backup_target.test.id
}

resource "latticeve_backup_policy" "test" {
  project_id       = latticeve_project.test.id
  name             = "nightly-vm-backup"
  source_type      = "vm"
  source_id        = latticeve_vm.test.id
  backup_target_id = latticeve_backup_target.test.id
  interval_minutes = 1440
  retention_count  = 7
  retention_days   = 30
  enabled          = true
}

data "latticeve_backup_policies" "all" {
  project_id = latticeve_project.test.id
  policy_id  = latticeve_backup_policy.test.id
}

data "latticeve_backups" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_backup_policy.test]
}

resource "latticeve_vpc_route" "test" {
  project_id       = latticeve_project.test.id
  vpc_id           = latticeve_vpc.a.id
  destination_cidr = "192.168.50.0/24"
  next_hop         = "10.20.0.1"
}

resource "latticeve_vpc_peering" "test" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "peer"
  vpc_a_id   = latticeve_vpc.a.id
  vpc_b_id   = latticeve_vpc.b.id
}

resource "latticeve_k3s_cluster" "test" {
  project_id                = latticeve_project.test.id
  name                      = "k3s"
  network_id                = latticeve_network.test.id
  k3s_version               = "v1.32.3+k3s1"
  template_id               = latticeve_template.test.id
  control_plane_offering_id = latticeve_vm_offering.test.id
  worker_offering_id        = latticeve_vm_offering.test.id
  control_plane_count       = 1
  worker_count              = 0
  auto_upgrade_enabled      = true
  upgrade_channel           = "patch"
}

resource "latticeve_k3s_node_pool" "test" {
  project_id    = latticeve_project.test.id
  cluster_id    = latticeve_k3s_cluster.test.id
  name          = "gpu"
  offering_id   = latticeve_vm_offering.test.id
  desired_count = 1
  labels = {
    workload = "gpu"
  }
  taints {
    key    = "dedicated"
    value  = "gpu"
    effect = "NoSchedule"
  }
}

resource "latticeve_instance_group" "test" {
  project_id = latticeve_project.test.id
  name       = "ig"
  vm_ids     = [latticeve_vm.test.id]
}

resource "latticeve_affinity_group" "test" {
  project_id = latticeve_project.test.id
  name       = "ag"
  type       = "host_affinity"
  vm_ids     = [latticeve_vm.test.id]
}

resource "latticeve_autoscale_group" "test" {
  project_id      = latticeve_project.test.id
  name            = "asg"
  template_id     = latticeve_template.test.id
  offering_id     = latticeve_vm_offering.test.id
  network_id      = latticeve_network.test.id
  min_members     = 1
  max_members     = 3
  desired_members = 1
  state           = "enabled"
}

resource "latticeve_iso" "test" {
  project_id = latticeve_project.test.id
  name       = "iso"
  source_url = "https://example.invalid/os.iso"
  vm_id      = latticeve_vm.test.id
}

resource "latticeve_floating_ip" "test" {
  project_id          = latticeve_project.test.id
  zone_id             = latticeve_zone.test.id
  provider_network_id = latticeve_provider_network.test.id
  port_id             = "port-123"
}

resource "latticeve_load_balancer" "test" {
  project_id = latticeve_project.test.id
  vpc_id     = latticeve_vpc.a.id
  name       = "lb"
  vip        = "10.20.0.100"
  protocol   = "tcp"
  vip_port   = 80

  backends {
    ip   = "10.20.1.10"
    port = 8080
  }
}

resource "latticeve_port_forwarding" "test" {
  project_id     = latticeve_project.test.id
  floating_ip_id = latticeve_floating_ip.test.id
  name           = "ssh"
  protocol       = "tcp"
  public_port    = 2222
  target_ip      = "10.20.1.10"
  private_port   = 22
}

resource "latticeve_vpn_tunnel" "test" {
  project_id      = latticeve_project.test.id
  vpc_id          = latticeve_vpc.a.id
  name            = "vpn"
  protocol        = "ipsec"
  peer_gateway_ip = "198.51.100.1"
  peer_cidr       = "192.168.60.0/24"
  pre_shared_key  = "secret"
}

resource "latticeve_bgp_peer" "test" {
  project_id = latticeve_project.test.id
  vpc_id     = latticeve_vpc.a.id
  name       = "bgp"
  local_asn  = 65001
  peer_asn   = 65002
  peer_ip    = "198.51.100.2"
}

resource "latticeve_volume" "test" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "vol"
  size_bytes = 1073741824
}

resource "latticeve_vpc_dns_record" "test" {
  project_id   = latticeve_project.test.id
  vpc_id       = latticeve_vpc.a.id
  hostname     = "api.internal"
  ip_addresses = ["10.20.1.50", "10.20.1.51"]
}

data "latticeve_vpc_dns_records" "test" {
  project_id = latticeve_project.test.id
  vpc_id     = latticeve_vpc.a.id
  depends_on = [latticeve_vpc_dns_record.test]
}

resource "latticeve_alert_webhook" "test" {
  name         = "pager"
  url          = "https://alerts.example.invalid/hook"
  secret       = "wh-secret"
  min_severity = "warning"
  categories   = ["infrastructure", "security"]
  enabled      = true
}

resource "latticeve_volume_snapshot" "test" {
  project_id  = latticeve_project.test.id
  volume_id   = latticeve_volume.test.id
  name        = "vol-snap-1"
  description = "daily volume snap"
}

resource "latticeve_vm_snapshot" "test" {
  project_id  = latticeve_project.test.id
  vm_id       = latticeve_vm.test.id
  name        = "vm-snap-1"
  description = "daily vm snap"
  quiesce     = true
}

resource "latticeve_snapshot_policy" "test" {
  project_id       = latticeve_project.test.id
  name             = "nightly-vol"
  target_type      = "volume"
  target_id        = latticeve_volume.test.id
  interval_minutes = 60
  retention_count  = 7
  retention_days   = 30
  enabled          = true
}

resource "latticeve_api_key" "test" {
  name            = "ci"
  expires_in_days = 30
}

resource "latticeve_oidc_provider" "test" {
  name          = "sso"
  display_name  = "SSO"
  preset        = "oidc"
  issuer        = "https://issuer.example.invalid"
  client_id     = "client"
  client_secret = "secret"
  redirect_url  = "https://latticeve.example.invalid/callback"
  scopes        = ["openid", "email"]
  enabled       = true
}

resource "latticeve_smtp_settings" "test" {
  enabled            = true
  host               = "smtp.example.invalid"
  port               = 587
  tls_mode           = "starttls"
  username           = "mailer"
  password           = "secret"
  from_address       = "noreply@example.invalid"
  from_name          = "LatticeVE"
  notify_invites     = true
  notify_alerts      = true
  alert_recipients   = ["ops@example.invalid"]
  min_alert_severity = "warning"
}

resource "latticeve_project_member" "test" {
  project_id     = latticeve_project.test.id
  issuer         = "https://issuer.example.invalid"
  subject        = "user-1"
  principal_type = "user"
  role           = "project_reader"
}

resource "latticeve_account_member" "test" {
  account_id     = latticeve_account.test.id
  issuer         = "https://issuer.example.invalid"
  subject        = "user-2"
  principal_type = "user"
  role           = "account_reader"
}

data "latticeve_provider_networks" "all" {
  zone_id    = latticeve_zone.test.id
  depends_on = [latticeve_provider_network.test]
}

data "latticeve_network_profiles" "all" {
  depends_on = [latticeve_network_profile.primary, latticeve_network_profile.project_private, latticeve_network_offering.test]
}

data "latticeve_network_offerings" "all" {
  depends_on = [latticeve_network_profile.primary, latticeve_network_profile.project_private, latticeve_network_offering.test]
}

data "latticeve_vpc_peerings" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_vpc_peering.test]
}

data "latticeve_k3s_clusters" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_k3s_cluster.test]
}

data "latticeve_k3s_node_pools" "filtered" {
  project_id = latticeve_project.test.id
  cluster_id = latticeve_k3s_cluster.test.id
  pool_id    = latticeve_k3s_node_pool.test.id
}

data "latticeve_instance_groups" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_instance_group.test]
}

data "latticeve_affinity_groups" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_affinity_group.test]
}

data "latticeve_autoscale_groups" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_autoscale_group.test]
}

data "latticeve_isos" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_iso.test]
}

data "latticeve_floating_ips" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_floating_ip.test]
}

data "latticeve_load_balancers" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_load_balancer.test]
}

data "latticeve_port_forwarding" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_port_forwarding.test]
}

data "latticeve_vpn_tunnels" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_vpn_tunnel.test]
}

data "latticeve_bgp_peers" "all" {
  project_id = latticeve_project.test.id
  depends_on = [latticeve_bgp_peer.test]
}

data "latticeve_api_keys" "all" {
  depends_on = [latticeve_api_key.test]
}

data "latticeve_oidc_providers" "all" {
  depends_on = [latticeve_oidc_provider.test]
}

output "provider_network_state" {
  value = latticeve_provider_network.test.state
}

output "k3s_auto_upgrade" {
  value = latticeve_k3s_cluster.test.auto_upgrade_enabled
}

output "k3s_upgrade_channel" {
  value = latticeve_k3s_cluster.test.upgrade_channel
}

output "k3s_nodes_count" {
  value = length(latticeve_k3s_cluster.test.nodes)
}

output "k3s_node_pool_filtered_count" {
  value = length(data.latticeve_k3s_node_pools.filtered.items)
}

output "instance_group_vm_count" {
  value = length(latticeve_instance_group.test.vm_ids)
}

output "affinity_group_vm_count" {
  value = length(latticeve_affinity_group.test.vm_ids)
}

output "autoscale_state" {
  value = latticeve_autoscale_group.test.state
}

output "vm_id" {
  value = latticeve_vm.test.id
}

output "vm_firmware" {
  value = latticeve_vm.test.firmware
}

output "vm_tpm_enabled" {
  value = latticeve_vm.test.tpm_enabled
}

output "vm_nic_mac" {
  value = latticeve_vm_nic.test.mac_address
}

output "secondary_storage_state" {
  value = data.latticeve_secondary_storage.current.state
}

output "backup_targets_count" {
  value = length(data.latticeve_backup_targets.all.items)
}

output "backup_policies_count" {
  value = length(data.latticeve_backup_policies.all.items)
}

output "cloned_vm_state" {
  value = latticeve_vm.cloned.state
}

output "exported_template_state" {
  value = latticeve_template.exported_from_vm.state
}

output "exported_template_format" {
  value = latticeve_template.exported_from_vm.format
}

output "exported_template_firmware" {
  value = latticeve_template.exported_from_vm.firmware
}

output "exported_template_tpm_enabled" {
  value = latticeve_template.exported_from_vm.tpm_enabled
}

output "backups_count" {
  value = length(data.latticeve_backups.all.items)
}

output "host_pci_passthrough" {
  value = latticeve_host_pci_device.test.passthrough_enabled
}

output "vm_pci_address" {
  value = latticeve_vm_pci_device.test.pci_address
}

output "data_host_pci_devices_count" {
  value = length(data.latticeve_host_pci_devices.all.items)
}

output "data_pci_devices_count" {
  value = length(data.latticeve_pci_devices.all.items)
}

output "iso_attached_vm_id" {
  value = latticeve_iso.test.attached_vm_id
}

output "floating_ip_port_id" {
  value = latticeve_floating_ip.test.port_id
}

output "load_balancer_backends_count" {
  value = length(latticeve_load_balancer.test.backends)
}

output "vpn_has_psk" {
  value = latticeve_vpn_tunnel.test.has_psk
}

output "api_key_secret" {
  value     = latticeve_api_key.test.secret
  sensitive = true
}

output "oidc_has_client_secret" {
  value = latticeve_oidc_provider.test.has_client_secret
}

output "smtp_has_password" {
  value = latticeve_smtp_settings.test.has_password
}

output "smtp_port" {
  value = latticeve_smtp_settings.test.port
}

output "data_provider_networks_count" {
  value = length(data.latticeve_provider_networks.all.items)
}

output "data_network_profiles_count" {
  value = length(data.latticeve_network_profiles.all.items)
}

output "data_network_offerings_count" {
  value = length(data.latticeve_network_offerings.all.items)
}

output "data_vpc_peerings_count" {
  value = length(data.latticeve_vpc_peerings.all.items)
}

output "data_k3s_clusters_count" {
  value = length(data.latticeve_k3s_clusters.all.items)
}

output "data_instance_groups_count" {
  value = length(data.latticeve_instance_groups.all.items)
}

output "data_affinity_groups_count" {
  value = length(data.latticeve_affinity_groups.all.items)
}

output "data_autoscale_groups_count" {
  value = length(data.latticeve_autoscale_groups.all.items)
}

output "data_isos_count" {
  value = length(data.latticeve_isos.all.items)
}

output "data_floating_ips_count" {
  value = length(data.latticeve_floating_ips.all.items)
}

output "data_load_balancers_count" {
  value = length(data.latticeve_load_balancers.all.items)
}

output "data_port_forwarding_count" {
  value = length(data.latticeve_port_forwarding.all.items)
}

output "data_vpn_tunnels_count" {
  value = length(data.latticeve_vpn_tunnels.all.items)
}

output "data_bgp_peers_count" {
  value = length(data.latticeve_bgp_peers.all.items)
}

output "data_api_keys_count" {
  value = length(data.latticeve_api_keys.all.items)
}

output "data_oidc_providers_count" {
  value = length(data.latticeve_oidc_providers.all.items)
}
`, server.URL)

	tmp := t.TempDir()
	providerDir := filepath.Join(tmp, "providers")
	if err := os.MkdirAll(providerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(providerDir, "terraform-provider-latticeve"), ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building provider: %v\n%s", err, out)
	}
	workDir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "main.tf"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cliConfig := fmt.Sprintf("provider_installation {\n  dev_overrides {\n    \"latticeve/latticeve\" = %q\n  }\n  direct {}\n}\n", providerDir)
	cliConfigPath := filepath.Join(tmp, "terraform.rc")
	if err := os.WriteFile(cliConfigPath, []byte(cliConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "TF_CLI_CONFIG_FILE="+cliConfigPath, "CHECKPOINT_DISABLE=1", "TF_IN_AUTOMATION=1")
	run := func(args ...string) (string, error) {
		cmd := exec.Command(tofu, args...)
		cmd.Dir = workDir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	applyOut, err := run("apply", "-auto-approve", "-input=false", "-no-color")
	if err != nil {
		t.Fatalf("tofu apply failed: %v\n%s", err, applyOut)
	}
	outputOut, err := run("output", "-json")
	if err != nil {
		t.Fatalf("tofu output failed: %v\n%s", err, outputOut)
	}
	var outputs map[string]struct {
		Value any `json:"value"`
	}
	if err := json.Unmarshal([]byte(outputOut), &outputs); err != nil {
		t.Fatalf("parsing outputs: %v\n%s", err, outputOut)
	}
	expectOutput := func(name string, want any) {
		t.Helper()
		got, ok := outputs[name]
		if !ok {
			t.Errorf("missing output %s", name)
			return
		}
		if fmt.Sprint(got.Value) != fmt.Sprint(want) {
			t.Errorf("output %s = %v, want %v", name, got.Value, want)
		}
	}
	expectOutput("provider_network_state", "enabled")
	expectOutput("k3s_auto_upgrade", true)
	expectOutput("k3s_upgrade_channel", "patch")
	expectOutput("k3s_nodes_count", 1)
	expectOutput("instance_group_vm_count", 1)
	expectOutput("affinity_group_vm_count", 1)
	expectOutput("autoscale_state", "enabled")
	expectOutput("vm_firmware", "uefi_secure")
	expectOutput("vm_tpm_enabled", true)
	expectOutput("vm_nic_mac", "02:00:00:00:00:02")
	expectOutput("secondary_storage_state", "ready")
	expectOutput("backup_targets_count", 1)
	expectOutput("backup_policies_count", 1)
	expectOutput("cloned_vm_state", "stopped")
	expectOutput("exported_template_state", "ready")
	expectOutput("exported_template_format", "raw")
	expectOutput("exported_template_firmware", "uefi_secure")
	expectOutput("exported_template_tpm_enabled", true)
	expectOutput("backups_count", 1)
	expectOutput("host_pci_passthrough", true)
	expectOutput("vm_pci_address", "0000:01:00.0")
	expectOutput("data_host_pci_devices_count", 1)
	expectOutput("data_pci_devices_count", 1)
	if outputs["iso_attached_vm_id"].Value != outputs["vm_id"].Value {
		t.Errorf("iso attachment = %v, want vm id %v", outputs["iso_attached_vm_id"].Value, outputs["vm_id"].Value)
	}
	expectOutput("floating_ip_port_id", "port-123")
	expectOutput("load_balancer_backends_count", 1)
	expectOutput("vpn_has_psk", true)
	expectOutput("api_key_secret", "lve_ak_secret_once")
	expectOutput("oidc_has_client_secret", true)
	expectOutput("smtp_has_password", true)
	expectOutput("smtp_port", 587)
	expectOutput("data_provider_networks_count", 1)
	expectOutput("data_network_profiles_count", 2)
	expectOutput("data_network_offerings_count", 2)
	expectOutput("data_vpc_peerings_count", 1)
	expectOutput("data_k3s_clusters_count", 1)
	expectOutput("k3s_node_pool_filtered_count", 1)
	expectOutput("data_instance_groups_count", 1)
	expectOutput("data_affinity_groups_count", 1)
	expectOutput("data_autoscale_groups_count", 1)
	expectOutput("data_isos_count", 1)
	expectOutput("data_floating_ips_count", 1)
	expectOutput("data_load_balancers_count", 1)
	expectOutput("data_port_forwarding_count", 1)
	expectOutput("data_vpn_tunnels_count", 1)
	expectOutput("data_bgp_peers_count", 1)
	expectOutput("data_api_keys_count", 1)
	expectOutput("data_oidc_providers_count", 1)

	planOut, err := run("plan", "-detailed-exitcode", "-input=false", "-no-color")
	if err != nil {
		t.Fatalf("tofu plan after apply should be clean: %v\n%s", err, planOut)
	}
	destroyOut, err := run("destroy", "-auto-approve", "-input=false", "-no-color")
	if err != nil {
		t.Fatalf("tofu destroy failed: %v\n%s", err, destroyOut)
	}
	stateOut, err := run("state", "list")
	if err != nil {
		t.Fatalf("tofu state list failed: %v\n%s", err, stateOut)
	}
	if strings.TrimSpace(stateOut) != "" {
		t.Errorf("state should be empty after destroy, got:\n%s", stateOut)
	}
	api.mu.Lock()
	remainingProjects := len(api.projects)
	remainingZones := len(api.zones)
	remainingVPCs := len(api.vpcs)
	api.mu.Unlock()
	if remainingProjects != 0 || remainingZones != 0 || remainingVPCs != 0 {
		t.Errorf("expected projects/zones/vpcs deleted on destroy, got projects=%d zones=%d vpcs=%d", remainingProjects, remainingZones, remainingVPCs)
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.routes) != 0 || len(api.peerings) != 0 || len(api.k3sClusters) != 0 || len(api.instanceGroups) != 0 || len(api.affinityGroups) != 0 || len(api.autoscaleGroups) != 0 || len(api.isos) != 0 || len(api.floatingIPs) != 0 || len(api.loadBalancers) != 0 || len(api.portForwardings) != 0 || len(api.vpnTunnels) != 0 || len(api.bgpPeers) != 0 || len(api.apiKeys) != 0 || len(api.oidcProviders) != 0 || len(api.projectMembers) != 0 || len(api.accountMembers) != 0 || len(api.vmNICs) != 0 {
		t.Errorf("deletable additional resources should be removed from mock API")
	}
	for _, dev := range api.pciDevices {
		if enabled, _ := dev["passthrough_enabled"].(bool); enabled {
			t.Errorf("host PCI device passthrough should be disabled after destroy")
		}
		if inUse, _ := dev["in_use"].(bool); inUse {
			t.Errorf("VM PCI device should be detached after destroy")
		}
	}
}

func TestCLIUpdates(t *testing.T) {
	tofu, err := exec.LookPath("/opt/homebrew/bin/tofu")
	if err != nil {
		tofu, err = exec.LookPath("tofu")
	}
	if err != nil {
		t.Skip("tofu is not installed")
	}

	api := newMockAPI()
	server := httptest.NewServer(api)
	defer server.Close()

	base := fmt.Sprintf(`
terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {
  endpoint = %q
  api_key  = "lve_ak_test"
}

resource "latticeve_account" "test" {
  name = "acct"
}

resource "latticeve_project" "test" {
  account_id = latticeve_account.test.id
  name       = "proj"
}

resource "latticeve_zone" "test" {
  name        = "zone"
  description = "zone"
}

resource "latticeve_template" "test" {
  name                 = "ubuntu"
  image_ref            = "ubuntu-24.04"
  source_url           = "https://example.com/ubuntu.raw"
  os_type              = "linux"
  minimum_cpus         = 1
  minimum_memory_bytes = 1073741824
}

resource "latticeve_instance_type" "primary" {
  name            = "medium"
  cpus            = 2
  memory_bytes    = 2147483648
  root_disk_bytes = 21474836480
}

resource "latticeve_instance_type" "project_private" {
  project_id      = latticeve_project.test.id
  name            = "proj-small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_vm_offering" "test" {
  name            = "small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_vpc" "test" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "vpc"
  cidr       = "10.30.0.0/24"
}

resource "latticeve_network" "test" {
  project_id  = latticeve_project.test.id
  zone_id     = latticeve_zone.test.id
  offering_id = "offering-net"
  vpc_id      = latticeve_vpc.test.id
  name        = "net"
  ipv4_cidr   = "10.30.1.0/24"
}

resource "latticeve_vm" "one" {
  project_id  = latticeve_project.test.id
  name        = "one"
  template_id = latticeve_template.test.id
  offering_id = latticeve_vm_offering.test.id
  network_id  = latticeve_network.test.id
}

resource "latticeve_vm" "two" {
  project_id  = latticeve_project.test.id
  name        = "two"
  template_id = latticeve_template.test.id
  offering_id = latticeve_vm_offering.test.id
  network_id  = latticeve_network.test.id
}

resource "latticeve_provider_network" "test" {
  zone_id          = latticeve_zone.test.id
  name             = "phys"
  physical_network = "physnet1"
  vlan_id          = 100
  mtu              = 1500
  state            = %q
}

resource "latticeve_floating_ip" "test" {
  project_id          = latticeve_project.test.id
  zone_id             = latticeve_zone.test.id
  provider_network_id = latticeve_provider_network.test.id
  %s
}

resource "latticeve_load_balancer" "test" {
  project_id = latticeve_project.test.id
  vpc_id     = latticeve_vpc.test.id
  name       = "lb"
  vip        = "10.30.0.100"
  protocol   = "tcp"
  vip_port   = 80

  backends {
    ip   = "10.30.1.10"
    port = %d
  }
}

resource "latticeve_volume" "test" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "vol"
  size_bytes = %d
  vm_id      = latticeve_vm.%s.id
}

resource "latticeve_instance_group" "test" {
  project_id = latticeve_project.test.id
  name       = "ig"
  vm_ids     = [latticeve_vm.%s.id]
}

resource "latticeve_affinity_group" "test" {
  project_id = latticeve_project.test.id
  name       = "ag"
  type       = "host_affinity"
  vm_ids     = [latticeve_vm.%s.id]
}

resource "latticeve_autoscale_group" "test" {
  project_id      = latticeve_project.test.id
  name            = "asg"
  template_id     = latticeve_template.test.id
  offering_id     = latticeve_vm_offering.test.id
  network_id      = latticeve_network.test.id
  min_members     = %d
  max_members     = %d
  desired_members = %d
  state           = %q
}

resource "latticeve_iso" "test" {
  project_id = latticeve_project.test.id
  name       = "iso"
  source_url = "https://example.invalid/os.iso"
  vm_id      = latticeve_vm.%s.id
}

resource "latticeve_k3s_cluster" "test" {
  project_id                = latticeve_project.test.id
  name                      = "k3s"
  network_id                = latticeve_network.test.id
  k3s_version               = "v1.32.3+k3s1"
  template_id               = latticeve_template.test.id
  control_plane_offering_id = latticeve_vm_offering.test.id
  worker_offering_id        = latticeve_vm_offering.test.id
  worker_count              = %d
  auto_upgrade_enabled      = %t
  upgrade_channel           = %q
}

resource "latticeve_oidc_provider" "test" {
  name          = "sso"
  display_name  = %q
  preset        = "oidc"
  issuer        = "https://issuer.example.invalid"
  client_id     = "client"
  client_secret = "secret"
  redirect_url  = "https://latticeve.example.invalid/callback"
  enabled       = %t
}

resource "latticeve_smtp_settings" "test" {
  enabled          = true
  host             = "smtp.example.invalid"
  username         = "mailer"
  password         = "secret"
  from_address     = "noreply@example.invalid"
  notify_invites   = true
  notify_alerts    = true
  alert_recipients = ["ops@example.invalid"]
}

resource "latticeve_project_member" "test" {
  project_id     = latticeve_project.test.id
  issuer         = "https://issuer.example.invalid"
  subject        = "user-1"
  principal_type = "user"
  role           = %q
}

resource "latticeve_account_member" "test" {
  account_id     = latticeve_account.test.id
  issuer         = "https://issuer.example.invalid"
  subject        = "user-2"
  principal_type = "user"
  role           = %q
}

resource "latticeve_alert_webhook" "test" {
  name         = "ops-hook"
  url          = "https://alerts.example.invalid/hook"
  secret       = "wh-initial"
  min_severity = "warning"
  categories   = ["infrastructure"]
  enabled      = true
}

resource "latticeve_snapshot_policy" "test" {
  project_id       = latticeve_project.test.id
  name             = "vol-policy"
  target_type      = "volume"
  target_id        = latticeve_volume.test.id
  interval_minutes = 60
  retention_count  = 5
  enabled          = true
}

output "project_id" { value = latticeve_project.test.id }
output "project_name" { value = latticeve_project.test.name }
output "zone_id" { value = latticeve_zone.test.id }
output "zone_name" { value = latticeve_zone.test.name }
output "zone_description" { value = latticeve_zone.test.description }
output "vpc_id" { value = latticeve_vpc.test.id }
output "vpc_name" { value = latticeve_vpc.test.name }
output "provider_network_state" { value = latticeve_provider_network.test.state }
output "floating_ip_port_id" { value = latticeve_floating_ip.test.port_id }
output "lb_backend_port" { value = tolist(latticeve_load_balancer.test.backends)[0].port }
output "volume_size" { value = latticeve_volume.test.size_bytes }
output "volume_vm_id" { value = latticeve_volume.test.vm_id }
output "instance_group_vms" { value = sort(tolist(latticeve_instance_group.test.vm_ids)) }
output "affinity_group_vms" { value = sort(tolist(latticeve_affinity_group.test.vm_ids)) }
output "autoscale_min" { value = latticeve_autoscale_group.test.min_members }
output "autoscale_max" { value = latticeve_autoscale_group.test.max_members }
output "autoscale_desired" { value = latticeve_autoscale_group.test.desired_members }
output "autoscale_state" { value = latticeve_autoscale_group.test.state }
output "iso_vm_id" { value = latticeve_iso.test.vm_id }
output "k3s_worker_count" { value = latticeve_k3s_cluster.test.worker_count }
output "k3s_auto_upgrade" { value = latticeve_k3s_cluster.test.auto_upgrade_enabled }
output "k3s_upgrade_channel" { value = latticeve_k3s_cluster.test.upgrade_channel }
output "oidc_display_name" { value = latticeve_oidc_provider.test.display_name }
output "oidc_enabled" { value = latticeve_oidc_provider.test.enabled }
output "smtp_enabled" { value = latticeve_smtp_settings.test.enabled }
output "smtp_port" { value = latticeve_smtp_settings.test.port }
output "smtp_from_name" { value = latticeve_smtp_settings.test.from_name }
output "smtp_alert_count" { value = length(latticeve_smtp_settings.test.alert_recipients) }
output "smtp_has_password" { value = latticeve_smtp_settings.test.has_password }
output "project_member_role" { value = latticeve_project_member.test.role }
output "account_member_role" { value = latticeve_account_member.test.role }
output "alert_webhook_severity" { value = latticeve_alert_webhook.test.min_severity }
output "alert_webhook_has_secret" { value = latticeve_alert_webhook.test.has_secret }
output "alert_webhook_cat_count" { value = length(latticeve_alert_webhook.test.categories) }
output "snap_policy_interval" { value = latticeve_snapshot_policy.test.interval_minutes }
output "snap_policy_retention" { value = latticeve_snapshot_policy.test.retention_count }
output "snap_policy_enabled" { value = latticeve_snapshot_policy.test.enabled }
output "vm_one_id" { value = latticeve_vm.one.id }
output "vm_two_id" { value = latticeve_vm.two.id }
`, server.URL, "disabled", "", 8080, 1073741824, "one", "one", "one", 1, 2, 1, "enabled", "one", 0, false, "stable", "SSO", true, "project_reader", "account_reader")

	updated := fmt.Sprintf(`
terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {
  endpoint = %q
  api_key  = "lve_ak_test"
}

resource "latticeve_account" "test" {
  name = "acct"
}

resource "latticeve_project" "test" {
  account_id = latticeve_account.test.id
  name       = "proj-renamed"
}

resource "latticeve_zone" "test" {
  name        = "zone-renamed"
  description = "zone updated"
}

resource "latticeve_template" "test" {
  name                 = "ubuntu"
  image_ref            = "ubuntu-24.04"
  source_url           = "https://example.com/ubuntu.raw"
  os_type              = "linux"
  minimum_cpus         = 1
  minimum_memory_bytes = 1073741824
}

resource "latticeve_instance_type" "primary" {
  name            = "medium"
  cpus            = 2
  memory_bytes    = 2147483648
  root_disk_bytes = 21474836480
}

resource "latticeve_instance_type" "project_private" {
  project_id      = latticeve_project.test.id
  name            = "proj-small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_vm_offering" "test" {
  name            = "small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_vpc" "test" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "vpc-renamed"
  cidr       = "10.30.0.0/24"
}

resource "latticeve_network" "test" {
  project_id  = latticeve_project.test.id
  zone_id     = latticeve_zone.test.id
  offering_id = "offering-net"
  vpc_id      = latticeve_vpc.test.id
  name        = "net"
  ipv4_cidr   = "10.30.1.0/24"
}

resource "latticeve_vm" "one" {
  project_id  = latticeve_project.test.id
  name        = "one"
  template_id = latticeve_template.test.id
  offering_id = latticeve_vm_offering.test.id
  network_id  = latticeve_network.test.id
}

resource "latticeve_vm" "two" {
  project_id  = latticeve_project.test.id
  name        = "two"
  template_id = latticeve_template.test.id
  offering_id = latticeve_vm_offering.test.id
  network_id  = latticeve_network.test.id
}

resource "latticeve_provider_network" "test" {
  zone_id          = latticeve_zone.test.id
  name             = "phys"
  physical_network = "physnet1"
  vlan_id          = 100
  mtu              = 1500
  state            = "enabled"
}

resource "latticeve_floating_ip" "test" {
  project_id          = latticeve_project.test.id
  zone_id             = latticeve_zone.test.id
  provider_network_id = latticeve_provider_network.test.id
  port_id             = "port-456"
}

resource "latticeve_load_balancer" "test" {
  project_id = latticeve_project.test.id
  vpc_id     = latticeve_vpc.test.id
  name       = "lb"
  vip        = "10.30.0.100"
  protocol   = "tcp"
  vip_port   = 80

  backends {
    ip   = "10.30.1.10"
    port = 9090
  }
}

resource "latticeve_volume" "test" {
  project_id = latticeve_project.test.id
  zone_id    = latticeve_zone.test.id
  name       = "vol"
  size_bytes = 2147483648
  vm_id      = latticeve_vm.two.id
}

resource "latticeve_instance_group" "test" {
  project_id = latticeve_project.test.id
  name       = "ig"
  vm_ids     = [latticeve_vm.two.id]
}

resource "latticeve_affinity_group" "test" {
  project_id = latticeve_project.test.id
  name       = "ag"
  type       = "host_affinity"
  vm_ids     = [latticeve_vm.two.id]
}

resource "latticeve_autoscale_group" "test" {
  project_id      = latticeve_project.test.id
  name            = "asg"
  template_id     = latticeve_template.test.id
  offering_id     = latticeve_vm_offering.test.id
  network_id      = latticeve_network.test.id
  min_members     = 2
  max_members     = 4
  desired_members = 2
  state           = "disabled"
}

resource "latticeve_iso" "test" {
  project_id = latticeve_project.test.id
  name       = "iso"
  source_url = "https://example.invalid/os.iso"
  vm_id      = latticeve_vm.two.id
}

resource "latticeve_k3s_cluster" "test" {
  project_id                = latticeve_project.test.id
  name                      = "k3s"
  network_id                = latticeve_network.test.id
  k3s_version               = "v1.32.3+k3s1"
  template_id               = latticeve_template.test.id
  control_plane_offering_id = latticeve_vm_offering.test.id
  worker_offering_id        = latticeve_vm_offering.test.id
  worker_count              = 1
  auto_upgrade_enabled      = true
  upgrade_channel           = "latest"
}

resource "latticeve_oidc_provider" "test" {
  name          = "sso"
  display_name  = "SSO Updated"
  preset        = "oidc"
  issuer        = "https://issuer.example.invalid"
  client_id     = "client"
  client_secret = "secret"
  redirect_url  = "https://latticeve.example.invalid/callback"
  enabled       = false
}

resource "latticeve_smtp_settings" "test" {
  enabled            = false
  host               = "smtp2.example.invalid"
  port               = 2525
  tls_mode           = "tls"
  username           = "mailer2"
  from_address       = ""
  from_name          = "Ops"
  notify_invites     = false
  notify_alerts      = true
  alert_recipients   = ["ops2@example.invalid"]
  min_alert_severity = "critical"
}

resource "latticeve_project_member" "test" {
  project_id     = latticeve_project.test.id
  issuer         = "https://issuer.example.invalid"
  subject        = "user-1"
  principal_type = "user"
  role           = "project_admin"
}

resource "latticeve_account_member" "test" {
  account_id     = latticeve_account.test.id
  issuer         = "https://issuer.example.invalid"
  subject        = "user-2"
  principal_type = "user"
  role           = "account_admin"
}

resource "latticeve_alert_webhook" "test" {
  name         = "ops-hook"
  url          = "https://alerts.example.invalid/hook"
  clear_secret = true
  min_severity = "critical"
  categories   = ["infrastructure", "security"]
  enabled      = true
}

resource "latticeve_snapshot_policy" "test" {
  project_id       = latticeve_project.test.id
  name             = "vol-policy"
  target_type      = "volume"
  target_id        = latticeve_volume.test.id
  interval_minutes = 120
  retention_count  = 3
  enabled          = false
}

output "project_id" { value = latticeve_project.test.id }
output "project_name" { value = latticeve_project.test.name }
output "zone_id" { value = latticeve_zone.test.id }
output "zone_name" { value = latticeve_zone.test.name }
output "zone_description" { value = latticeve_zone.test.description }
output "vpc_id" { value = latticeve_vpc.test.id }
output "vpc_name" { value = latticeve_vpc.test.name }
output "provider_network_state" { value = latticeve_provider_network.test.state }
output "floating_ip_port_id" { value = latticeve_floating_ip.test.port_id }
output "lb_backend_port" { value = tolist(latticeve_load_balancer.test.backends)[0].port }
output "volume_size" { value = latticeve_volume.test.size_bytes }
output "volume_vm_id" { value = latticeve_volume.test.vm_id }
output "instance_group_vms" { value = sort(tolist(latticeve_instance_group.test.vm_ids)) }
output "affinity_group_vms" { value = sort(tolist(latticeve_affinity_group.test.vm_ids)) }
output "autoscale_min" { value = latticeve_autoscale_group.test.min_members }
output "autoscale_max" { value = latticeve_autoscale_group.test.max_members }
output "autoscale_desired" { value = latticeve_autoscale_group.test.desired_members }
output "autoscale_state" { value = latticeve_autoscale_group.test.state }
output "iso_vm_id" { value = latticeve_iso.test.vm_id }
output "k3s_worker_count" { value = latticeve_k3s_cluster.test.worker_count }
output "k3s_auto_upgrade" { value = latticeve_k3s_cluster.test.auto_upgrade_enabled }
output "k3s_upgrade_channel" { value = latticeve_k3s_cluster.test.upgrade_channel }
output "oidc_display_name" { value = latticeve_oidc_provider.test.display_name }
output "oidc_enabled" { value = latticeve_oidc_provider.test.enabled }
output "smtp_enabled" { value = latticeve_smtp_settings.test.enabled }
output "smtp_port" { value = latticeve_smtp_settings.test.port }
output "smtp_from_name" { value = latticeve_smtp_settings.test.from_name }
output "smtp_alert_count" { value = length(latticeve_smtp_settings.test.alert_recipients) }
output "smtp_has_password" { value = latticeve_smtp_settings.test.has_password }
output "project_member_role" { value = latticeve_project_member.test.role }
output "account_member_role" { value = latticeve_account_member.test.role }
output "alert_webhook_severity" { value = latticeve_alert_webhook.test.min_severity }
output "alert_webhook_has_secret" { value = latticeve_alert_webhook.test.has_secret }
output "alert_webhook_cat_count" { value = length(latticeve_alert_webhook.test.categories) }
output "snap_policy_interval" { value = latticeve_snapshot_policy.test.interval_minutes }
output "snap_policy_retention" { value = latticeve_snapshot_policy.test.retention_count }
output "snap_policy_enabled" { value = latticeve_snapshot_policy.test.enabled }
output "vm_one_id" { value = latticeve_vm.one.id }
output "vm_two_id" { value = latticeve_vm.two.id }
`, server.URL)

	tmp := t.TempDir()
	providerDir := filepath.Join(tmp, "providers")
	if err := os.MkdirAll(providerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(providerDir, "terraform-provider-latticeve"), ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building provider: %v\n%s", err, out)
	}
	workDir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cliConfig := fmt.Sprintf("provider_installation {\n  dev_overrides {\n    \"latticeve/latticeve\" = %q\n  }\n  direct {}\n}\n", providerDir)
	cliConfigPath := filepath.Join(tmp, "terraform.rc")
	if err := os.WriteFile(cliConfigPath, []byte(cliConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "TF_CLI_CONFIG_FILE="+cliConfigPath, "CHECKPOINT_DISABLE=1", "TF_IN_AUTOMATION=1")
	run := func(args ...string) (string, error) {
		cmd := exec.Command(tofu, args...)
		cmd.Dir = workDir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	apply := func(config string) map[string]any {
		t.Helper()
		if err := os.WriteFile(filepath.Join(workDir, "main.tf"), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		applyOut, err := run("apply", "-auto-approve", "-input=false", "-no-color")
		if err != nil {
			t.Fatalf("tofu apply failed: %v\n%s", err, applyOut)
		}
		outputOut, err := run("output", "-json")
		if err != nil {
			t.Fatalf("tofu output failed: %v\n%s", err, outputOut)
		}
		var outputs map[string]struct {
			Value any `json:"value"`
		}
		if err := json.Unmarshal([]byte(outputOut), &outputs); err != nil {
			t.Fatalf("parsing outputs: %v\n%s", err, outputOut)
		}
		values := make(map[string]any, len(outputs))
		for name, output := range outputs {
			values[name] = output.Value
		}
		return values
	}
	expect := func(values map[string]any, name string, want any) {
		t.Helper()
		if fmt.Sprint(values[name]) != fmt.Sprint(want) {
			t.Errorf("output %s = %v, want %v", name, values[name], want)
		}
	}

	initial := apply(base)
	expect(initial, "project_name", "proj")
	expect(initial, "zone_name", "zone")
	expect(initial, "zone_description", "zone")
	expect(initial, "vpc_name", "vpc")
	expect(initial, "provider_network_state", "disabled")
	expect(initial, "floating_ip_port_id", nil)
	expect(initial, "lb_backend_port", 8080)
	expect(initial, "volume_size", float64(1073741824))
	expect(initial, "volume_vm_id", initial["vm_one_id"])
	expect(initial, "autoscale_min", 1)
	expect(initial, "autoscale_max", 2)
	expect(initial, "autoscale_desired", 1)
	expect(initial, "autoscale_state", "enabled")
	expect(initial, "iso_vm_id", initial["vm_one_id"])
	expect(initial, "k3s_worker_count", 0)
	expect(initial, "k3s_auto_upgrade", false)
	expect(initial, "k3s_upgrade_channel", "stable")
	expect(initial, "oidc_display_name", "SSO")
	expect(initial, "oidc_enabled", true)
	expect(initial, "smtp_enabled", true)
	expect(initial, "smtp_port", 587)
	expect(initial, "smtp_from_name", "LatticeVE")
	expect(initial, "smtp_alert_count", 1)
	expect(initial, "smtp_has_password", true)
	expect(initial, "project_member_role", "project_reader")
	expect(initial, "account_member_role", "account_reader")
	expect(initial, "alert_webhook_severity", "warning")
	expect(initial, "alert_webhook_has_secret", true)
	expect(initial, "alert_webhook_cat_count", 1)
	expect(initial, "snap_policy_interval", 60)
	expect(initial, "snap_policy_retention", 5)
	expect(initial, "snap_policy_enabled", true)

	changed := apply(updated)
	expect(changed, "project_id", initial["project_id"])
	expect(changed, "project_name", "proj-renamed")
	expect(changed, "zone_id", initial["zone_id"])
	expect(changed, "zone_name", "zone-renamed")
	expect(changed, "zone_description", "zone updated")
	expect(changed, "vpc_id", initial["vpc_id"])
	expect(changed, "vpc_name", "vpc-renamed")
	expect(changed, "provider_network_state", "enabled")
	expect(changed, "floating_ip_port_id", "port-456")
	expect(changed, "lb_backend_port", 9090)
	expect(changed, "volume_size", float64(2147483648))
	expect(changed, "volume_vm_id", changed["vm_two_id"])
	expect(changed, "instance_group_vms", []any{changed["vm_two_id"]})
	expect(changed, "affinity_group_vms", []any{changed["vm_two_id"]})
	expect(changed, "autoscale_min", 2)
	expect(changed, "autoscale_max", 4)
	expect(changed, "autoscale_desired", 2)
	expect(changed, "autoscale_state", "disabled")
	expect(changed, "iso_vm_id", changed["vm_two_id"])
	expect(changed, "k3s_worker_count", 1)
	expect(changed, "k3s_auto_upgrade", true)
	expect(changed, "k3s_upgrade_channel", "latest")
	expect(changed, "oidc_display_name", "SSO Updated")
	expect(changed, "oidc_enabled", false)
	expect(changed, "smtp_enabled", false)
	expect(changed, "smtp_port", 2525)
	expect(changed, "smtp_from_name", "Ops")
	expect(changed, "smtp_alert_count", 1)
	expect(changed, "smtp_has_password", true)
	expect(changed, "project_member_role", "project_admin")
	expect(changed, "account_member_role", "account_admin")
	expect(changed, "alert_webhook_severity", "critical")
	expect(changed, "alert_webhook_has_secret", false)
	expect(changed, "alert_webhook_cat_count", 2)
	expect(changed, "snap_policy_interval", 120)
	expect(changed, "snap_policy_retention", 3)
	expect(changed, "snap_policy_enabled", false)

	planOut, err := run("plan", "-detailed-exitcode", "-input=false", "-no-color")
	if err != nil {
		t.Fatalf("tofu plan after update should be clean: %v\n%s", err, planOut)
	}
	destroyOut, err := run("destroy", "-auto-approve", "-input=false", "-no-color")
	if err != nil {
		t.Fatalf("tofu destroy failed: %v\n%s", err, destroyOut)
	}
	stateOut, err := run("state", "list")
	if err != nil {
		t.Fatalf("tofu state list failed: %v\n%s", err, stateOut)
	}
	if strings.TrimSpace(stateOut) != "" {
		t.Errorf("state should be empty after destroy, got:\n%s", stateOut)
	}
	api.mu.Lock()
	remainingProjects := len(api.projects)
	remainingZones := len(api.zones)
	remainingVPCs := len(api.vpcs)
	api.mu.Unlock()
	if remainingProjects != 0 || remainingZones != 0 || remainingVPCs != 0 {
		t.Errorf("expected projects/zones/vpcs deleted on destroy, got projects=%d zones=%d vpcs=%d", remainingProjects, remainingZones, remainingVPCs)
	}
}

func TestCLIFirecrackerRejectsSSH(t *testing.T) {
	tofu, err := exec.LookPath("/opt/homebrew/bin/tofu")
	if err != nil {
		tofu, err = exec.LookPath("tofu")
	}
	if err != nil {
		t.Skip("tofu is not installed")
	}
	tmp := t.TempDir()
	providerDir := filepath.Join(tmp, "providers")
	if err := os.MkdirAll(providerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(providerDir, "terraform-provider-latticeve"), ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building provider: %v\n%s", err, out)
	}
	workDir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := `
terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {
  endpoint = "http://127.0.0.1:1"
  api_key  = "lve_ak_test"
}

resource "latticeve_k3s_cluster" "bad" {
  project_id                = "11111111-1111-1111-1111-111111111111"
  name                      = "bad"
  network_id                = "22222222-2222-2222-2222-222222222222"
  k3s_version               = "v1.32.3+k3s1"
  template_id               = "33333333-3333-3333-3333-333333333333"
  control_plane_offering_id = "44444444-4444-4444-4444-444444444444"
  worker_offering_id        = "55555555-5555-5555-5555-555555555555"
  runtime                   = "firecracker"
  ssh_authorized_keys       = ["ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest"]
}
`
	if err := os.WriteFile(filepath.Join(workDir, "main.tf"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cliConfig := fmt.Sprintf("provider_installation {\n  dev_overrides {\n    \"latticeve/latticeve\" = %q\n  }\n  direct {}\n}\n", providerDir)
	cliConfigPath := filepath.Join(tmp, "terraform.rc")
	if err := os.WriteFile(cliConfigPath, []byte(cliConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tofu, "plan", "-input=false", "-no-color")
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "TF_CLI_CONFIG_FILE="+cliConfigPath, "CHECKPOINT_DISABLE=1", "TF_IN_AUTOMATION=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected plan to fail for Firecracker SSH keys, output:\n%s", out)
	}
	if !strings.Contains(string(out), "ssh_authorized_keys is not supported for Firecracker k3s clusters") {
		t.Fatalf("unexpected plan error:\n%s", out)
	}
}
