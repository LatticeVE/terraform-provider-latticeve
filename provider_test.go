package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestProviderInternalValidate(t *testing.T) {
	p := Provider()
	if err := p.InternalValidate(); err != nil {
		t.Fatalf("provider schema is invalid: %v", err)
	}
}

func TestProviderRegistersResourcesAndDataSources(t *testing.T) {
	p := Provider()
	expectedResources := []string{
		"latticeve_account", "latticeve_project", "latticeve_zone", "latticeve_host",
		"latticeve_storage_pool", "latticeve_provider_network", "latticeve_template",
		"latticeve_instance_type", "latticeve_vm_offering", "latticeve_network_profile", "latticeve_network_offering", "latticeve_vm",
		"latticeve_network", "latticeve_vpc", "latticeve_vpc_route", "latticeve_vpc_peering",
		"latticeve_security_group", "latticeve_security_group_rule", "latticeve_floating_ip",
		"latticeve_load_balancer", "latticeve_volume", "latticeve_k3s_cluster", "latticeve_ssh_key",
		"latticeve_api_key", "latticeve_instance_group", "latticeve_affinity_group",
		"latticeve_autoscale_group", "latticeve_iso", "latticeve_port_forwarding",
		"latticeve_vpn_tunnel", "latticeve_bgp_peer", "latticeve_oidc_provider",
		"latticeve_smtp_settings", "latticeve_project_member", "latticeve_account_member",
		"latticeve_volume_snapshot", "latticeve_vm_snapshot",
	}
	for _, name := range expectedResources {
		if _, ok := p.ResourcesMap[name]; !ok {
			t.Errorf("resource %s is not registered", name)
		}
	}
	if _, ok := p.ResourcesMap["latticeve_volume"].Schema["source_snapshot_id"]; !ok {
		t.Error("latticeve_volume should expose source_snapshot_id")
	}
	expectedDataSources := []string{
		"latticeve_accounts", "latticeve_projects", "latticeve_zones", "latticeve_hosts",
		"latticeve_storage_pools", "latticeve_provider_networks", "latticeve_templates",
		"latticeve_instance_types", "latticeve_vm_offerings", "latticeve_network_profiles", "latticeve_network_offerings", "latticeve_vms",
		"latticeve_networks", "latticeve_vpcs", "latticeve_security_groups", "latticeve_volumes",
		"latticeve_k3s_clusters", "latticeve_ssh_keys", "latticeve_instance_groups",
		"latticeve_affinity_groups", "latticeve_autoscale_groups", "latticeve_isos",
		"latticeve_floating_ips", "latticeve_load_balancers", "latticeve_port_forwarding",
		"latticeve_vpn_tunnels", "latticeve_bgp_peers", "latticeve_vpc_peerings",
		"latticeve_api_keys", "latticeve_oidc_providers",
	}
	for _, name := range expectedDataSources {
		if _, ok := p.DataSourcesMap[name]; !ok {
			t.Errorf("data source %s is not registered", name)
		}
	}
	if p.ResourcesMap["latticeve_vm_offering"].DeprecationMessage == "" {
		t.Error("latticeve_vm_offering must be marked deprecated in favor of latticeve_instance_type")
	}
	if p.DataSourcesMap["latticeve_vm_offerings"].DeprecationMessage == "" {
		t.Error("latticeve_vm_offerings must be marked deprecated in favor of latticeve_instance_types")
	}
	if p.ResourcesMap["latticeve_network_offering"].DeprecationMessage == "" {
		t.Error("latticeve_network_offering must be marked deprecated in favor of latticeve_network_profile")
	}
	if p.DataSourcesMap["latticeve_network_offerings"].DeprecationMessage == "" {
		t.Error("latticeve_network_offerings must be marked deprecated in favor of latticeve_network_profiles")
	}
	if _, ok := p.ResourcesMap["latticeve_template"].Schema["source_url"]; !ok {
		t.Error("latticeve_template should expose source_url")
	}
	if !p.ResourcesMap["latticeve_template"].Schema["source_url"].Sensitive {
		t.Error("latticeve_template.source_url must be sensitive to hide presigned signatures")
	}
	if _, ok := p.ResourcesMap["latticeve_template"].Schema["source_sha256"]; !ok {
		t.Error("latticeve_template should expose source_sha256")
	}
	if _, ok := p.ResourcesMap["latticeve_template"].Schema["import_error"]; !ok {
		t.Error("latticeve_template should expose import_error")
	}
}

func TestProviderConfigure(t *testing.T) {
	t.Setenv("LATTICEVE_ENDPOINT", "http://127.0.0.1:8080")
	t.Setenv("LATTICEVE_API_KEY", "lve_ak_test")
	t.Setenv("LATTICEVE_INSECURE", "true")
	p := Provider()
	if err := p.InternalValidate(); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{}
	d := schema.TestResourceDataRaw(t, p.Schema, cfg)
	client, diags := configureProvider(context.Background(), d)
	if diags.HasError() {
		t.Fatalf("configure failed: %v", diags)
	}
	c := client.(*Client)
	if c.endpoint != "http://127.0.0.1:8080" {
		t.Errorf("unexpected endpoint %q", c.endpoint)
	}
	if c.apiKey != "lve_ak_test" {
		t.Errorf("unexpected api key")
	}
}

func TestClientSendsBearerAndParsesProblem(t *testing.T) {
	var gotAuth string
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": "Conflict", "status": 409, "detail": "already exists"})
	}))
	defer server.Close()

	client, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Get(context.Background(), "/api/v1/projects", nil)
	if err == nil {
		t.Fatal("expected API error")
	}
	if gotAuth != "Bearer lve_ak_test" {
		t.Errorf("authorization header = %q", gotAuth)
	}
	if gotPath != "/api/v1/projects" {
		t.Errorf("path = %q", gotPath)
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.Status != http.StatusConflict || !strings.Contains(apiErr.Error(), "already exists") {
		t.Errorf("unexpected error: %v", apiErr)
	}
}

func TestNewClientEndpointValidation(t *testing.T) {
	cases := []struct {
		name      string
		endpoint  string
		allowHTTP bool
		wantErr   bool
	}{
		{name: "loopback ipv4", endpoint: "http://127.0.0.1:8080"},
		{name: "loopback ipv6", endpoint: "http://[::1]:8080"},
		{name: "localhost", endpoint: "http://localhost:8080"},
		{name: "https remote", endpoint: "https://controller.example.com"},
		{name: "http remote rejected", endpoint: "http://controller.example.com", wantErr: true},
		{name: "http remote explicitly allowed", endpoint: "http://controller.example.com", allowHTTP: true},
		{name: "userinfo rejected", endpoint: "http://user:pass@127.0.0.1:8080", wantErr: true},
		{name: "query rejected", endpoint: "http://127.0.0.1:8080?token=secret", wantErr: true},
		{name: "fragment rejected", endpoint: "http://127.0.0.1:8080#fragment", wantErr: true},
		{name: "unsupported scheme", endpoint: "ftp://127.0.0.1:8080", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewClient(ClientConfig{
				Endpoint:          tc.endpoint,
				APIKey:            "lve_ak_test",
				AllowInsecureHTTP: tc.allowHTTP,
			})
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for endpoint %q", tc.endpoint)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for endpoint %q: %v", tc.endpoint, err)
			}
		})
	}
}

func TestNewClientCustomCA(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer server.Close()

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	untrusted, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := untrusted.Get(context.Background(), "/api/v1/health", nil); err == nil {
		t.Fatal("expected TLS verification failure without ca_cert")
	}
	trusted, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", CACertPEM: string(certPEM)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trusted.Get(context.Background(), "/api/v1/health", nil); err != nil {
		t.Fatalf("request with ca_cert failed: %v", err)
	}
	if _, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", CACertPEM: "not a certificate"}); err == nil {
		t.Fatal("expected invalid ca_cert to fail")
	}
	if _, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", Insecure: true, CACertPEM: string(certPEM)}); err == nil {
		t.Fatal("expected insecure + ca_cert to fail")
	}
}

func TestClientRejectsRedirectsWithoutForwardingCredentials(t *testing.T) {
	var redirectedTo bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectedTo = true
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer lve_ak_test" {
			t.Errorf("initial authorization header = %q", got)
		}
		http.Redirect(w, r, target.URL+"/steal", http.StatusFound)
	}))
	defer redirector.Close()

	client, err := NewClient(ClientConfig{Endpoint: redirector.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Get(context.Background(), "/api/v1/projects", nil)
	if err == nil {
		t.Fatal("expected redirect to be rejected")
	}
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Status != http.StatusFound {
		t.Fatalf("expected 302 API error, got %T %v", err, err)
	}
	if redirectedTo {
		t.Fatal("redirect target must not be contacted")
	}
}

func TestClientUploadStreamsBody(t *testing.T) {
	const payload = "streamed-image-payload"
	var gotBody string
	var gotLength int64
	var gotType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		gotLength = r.ContentLength
		gotType = r.Header.Get("Content-Type")
		_ = json.NewEncoder(w).Encode(map[string]any{"raw_size_bytes": len(raw)})
	}))
	defer server.Close()

	client, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Upload(context.Background(), "/api/v1/templates/id/import", strings.NewReader(payload), int64(len(payload))); err != nil {
		t.Fatal(err)
	}
	if gotBody != payload || gotLength != int64(len(payload)) || gotType != "application/octet-stream" {
		t.Fatalf("upload body=%q length=%d type=%q", gotBody, gotLength, gotType)
	}
}

func TestProviderConfigureWarnings(t *testing.T) {
	t.Setenv("LATTICEVE_ENDPOINT", "http://controller.example.com:8080")
	t.Setenv("LATTICEVE_API_KEY", "lve_ak_test")
	t.Setenv("LATTICEVE_INSECURE", "true")
	t.Setenv("LATTICEVE_ALLOW_INSECURE_HTTP", "true")
	p := Provider()
	d := schema.TestResourceDataRaw(t, p.Schema, map[string]any{})
	_, diags := configureProvider(context.Background(), d)
	if diags.HasError() {
		t.Fatalf("configure failed: %v", diags)
	}
	warnings := 0
	for _, d := range diags {
		if d.Severity == diag.Warning {
			warnings++
		}
	}
	if warnings != 2 {
		t.Fatalf("warnings = %d, want 2: %v", warnings, diags)
	}
}

func TestPathEscapingAndUUIDValidation(t *testing.T) {
	attrs := []attrSpec{field(kindString, "project_id").optional()}
	d := schema.TestResourceDataRaw(t, buildSchema(attrs), map[string]any{"project_id": "../evil?x=1#frag"})
	got := resolvePath("/api/v1/projects/{project_id}/items", d)
	if strings.Contains(got, "..") || strings.Contains(got, "?") || strings.Contains(got, "#") {
		t.Fatalf("unsafe path: %q", got)
	}
	if got != "/api/v1/projects/%2E%2E%2Fevil%3Fx=1%23frag/items" {
		t.Fatalf("escaped path = %q", got)
	}
	if !validUUID("11111111-1111-1111-1111-111111111111") {
		t.Fatal("valid UUID rejected")
	}
	for _, invalid := range []string{"", "../evil", "11111111-1111-1111-1111-11111111111", "11111111-1111-1111-1111-11111111111g"} {
		if validUUID(invalid) {
			t.Fatalf("invalid UUID accepted: %q", invalid)
		}
	}
}

func TestTemplateImageValidation(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "image.raw")
	if err := os.WriteFile(inside, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, info, err := validateTemplateImageFileInDir(inside, root, 1024)
	if err != nil {
		t.Fatalf("valid image rejected: %v", err)
	}
	wantResolved, err := filepath.EvalSymlinks(inside)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != wantResolved || info.Size() != 5 {
		t.Fatalf("resolved=%q want=%q size=%d", resolved, wantResolved, info.Size())
	}

	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := validateTemplateImageFileInDir(outside, root, 1024); err == nil {
		t.Fatal("image outside working directory was accepted")
	}
	if _, _, err := validateTemplateImageFileInDir(inside, root, 4); err == nil {
		t.Fatal("oversized image was accepted")
	}
	empty := filepath.Join(root, "empty.raw")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := validateTemplateImageFileInDir(empty, root, 1024); err == nil {
		t.Fatal("empty image was accepted")
	}
	if _, _, err := validateTemplateImageFileInDir(root, root, 1024); err == nil {
		t.Fatal("directory was accepted as image_file")
	}
	link := filepath.Join(root, "link.raw")
	if err := os.Symlink(outside, link); err == nil {
		if _, _, err := validateTemplateImageFileInDir(link, root, 1024); err == nil {
			t.Fatal("symlink escaping working directory was accepted")
		}
	}
}

func TestWriteOnlySecretSchemas(t *testing.T) {
	if !resourceOIDCProvider().Schema["client_secret"].WriteOnly {
		t.Error("OIDC client_secret must be write-only")
	}
	if resourceOIDCProvider().Schema["client_secret"].Required {
		t.Error("OIDC client_secret must be optional for updates")
	}
	if !resourceSMTPSettings().Schema["password"].WriteOnly {
		t.Error("SMTP password must be write-only")
	}
	if !resourceAlertWebhook().Schema["secret"].WriteOnly {
		t.Error("alert webhook secret must be write-only")
	}
	if !resourceVPNTunnel().Schema["pre_shared_key"].WriteOnly {
		t.Error("VPN tunnel pre_shared_key must be write-only")
	}
	if !resourceBackupTarget().Schema["s3_secret_access_key"].WriteOnly {
		t.Error("backup target s3_secret_access_key must be write-only")
	}
	if !resourceBackupTarget().Schema["s3_ca_cert_pem"].WriteOnly {
		t.Error("backup target s3_ca_cert_pem must be write-only")
	}
	backendConfig := resourceStoragePool().Schema["backend_config"].Elem.(*schema.Resource)
	if !backendConfig.Schema["ceph_secret"].WriteOnly {
		t.Error("storage pool ceph_secret must be write-only")
	}
}

func TestSetOneAttrHonorsNoSet(t *testing.T) {
	attrs := []attrSpec{field(kindString, "secret").optional().inputOnly()}
	d := schema.TestResourceDataRaw(t, buildSchema(attrs), map[string]any{"secret": "keep"})
	if err := setOneAttr(d, attrs, "secret", "overwrite"); err != nil {
		t.Fatal(err)
	}
	if got := d.Get("secret"); got != "keep" {
		t.Fatalf("secret = %v, want keep", got)
	}
}

func TestClientNewIdempotencyKey(t *testing.T) {
	key, err := newIdempotencyKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != 36 || strings.Count(key, "-") != 4 {
		t.Fatalf("unexpected idempotency key %q", key)
	}
}

func TestBuildPayloadSkipsParentAndComputedFields(t *testing.T) {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().skipCreate(),
		field(kindString, "name").required(),
		field(kindInt, "size").optional(),
		field(kindString, "state").computed(),
	}
	d := schema.TestResourceDataRaw(t, buildSchema(attrs), map[string]any{
		"project_id": "11111111-1111-1111-1111-111111111111",
		"name":       "demo",
		"size":       3,
	})
	payload, err := buildPayload(d, attrs)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["project_id"]; ok {
		t.Errorf("project_id should not be sent in create payload")
	}
	if _, ok := payload["state"]; ok {
		t.Errorf("computed state should not be sent in create payload")
	}
	if payload["name"] != "demo" || payload["size"] != 3 {
		t.Errorf("unexpected payload: %#v", payload)
	}
}

func TestDataSourceVMsK3sClusterOwnership(t *testing.T) {
	const projectID = "11111111-1111-4111-8111-111111111111"
	const clusterID = "22222222-2222-4222-8222-222222222222"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/projects/"+projectID+"/vms" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"vms": []map[string]any{
				{
					"id":               "33333333-3333-4333-8333-333333333331",
					"project_id":       projectID,
					"name":             "k3s-fc-k3s-server-0",
					"runtime":          "firecracker",
					"state":            "running",
					"cpus":             2,
					"memory_bytes":     2147483648,
					"root_disk_bytes":  12884901888,
					"k3s_cluster_id":   clusterID,
					"k3s_cluster_name": "fc-k3s",
				},
				{
					"id":              "33333333-3333-4333-8333-333333333332",
					"project_id":      projectID,
					"name":            "standalone-vm",
					"runtime":         "libvirt",
					"state":           "running",
					"cpus":            2,
					"memory_bytes":    2147483648,
					"root_disk_bytes": 12884901888,
				},
			},
		})
	}))
	defer server.Close()

	client, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ds := dataSourceVMs()

	// Unfiltered read exposes k3s_cluster_id / k3s_cluster_name on K3s VM and empty on standalone VM.
	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{"project_id": projectID})
	if diags := ds.ReadContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("unfiltered ReadContext failed: %v", diags)
	}
	items := d.Get("items").([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 VMs, got %d", len(items))
	}
	first := items[0].(map[string]any)
	second := items[1].(map[string]any)
	if first["k3s_cluster_id"] != clusterID || first["k3s_cluster_name"] != "fc-k3s" {
		t.Fatalf("unexpected k3s VM fields: %#v", first)
	}
	if second["k3s_cluster_id"] != "" || second["k3s_cluster_name"] != "" {
		t.Fatalf("expected empty k3s fields on standalone VM: %#v", second)
	}

	// Filtered by k3s_cluster_id returns only the K3s-owned VM.
	df := schema.TestResourceDataRaw(t, ds.Schema, map[string]any{
		"project_id":     projectID,
		"k3s_cluster_id": clusterID,
	})
	if diags := ds.ReadContext(context.Background(), df, client); diags.HasError() {
		t.Fatalf("filtered ReadContext failed: %v", diags)
	}
	filteredItems := df.Get("items").([]any)
	if len(filteredItems) != 1 || filteredItems[0].(map[string]any)["name"] != "k3s-fc-k3s-server-0" {
		t.Fatalf("unexpected filtered items: %#v", filteredItems)
	}
}

func TestProjectZoneVPCMutableSchemas(t *testing.T) {
	project := resourceProject()
	if project.Schema["name"].ForceNew {
		t.Error("latticeve_project.name should support in-place updates")
	}
	if project.UpdateContext == nil {
		t.Error("latticeve_project should define UpdateContext")
	}

	zone := resourceZone()
	if zone.Schema["name"].ForceNew {
		t.Error("latticeve_zone.name should support in-place updates")
	}
	if zone.Schema["description"].ForceNew {
		t.Error("latticeve_zone.description should support in-place updates")
	}
	if zone.UpdateContext == nil {
		t.Error("latticeve_zone should define UpdateContext")
	}

	vpc := resourceVPC()
	if vpc.Schema["name"].ForceNew {
		t.Error("latticeve_vpc.name should support in-place updates")
	}
	if vpc.UpdateContext == nil {
		t.Error("latticeve_vpc should define UpdateContext")
	}
}

func TestZoneUpdateSendsNameAndDescription(t *testing.T) {
	const zoneID = "11111111-1111-4111-8111-111111111111"
	var gotMethod string
	var gotPath string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/zones/"+zoneID:
			gotMethod = r.Method
			gotPath = r.URL.Path
			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				t.Errorf("decode body: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"zone": map[string]any{
					"id":          zoneID,
					"name":        gotBody["name"],
					"description": gotBody["description"],
					"state":       "enabled",
					"created_at":  "2026-01-01T00:00:00Z",
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/zones":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"zones": []map[string]any{{
					"id":          zoneID,
					"name":        "zone-a",
					"description": "updated desc",
					"state":       "enabled",
					"created_at":  "2026-01-01T00:00:00Z",
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	res := resourceZone()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"name":        "zone-a",
		"description": "updated desc",
	})
	d.SetId(zoneID)
	if diags := res.UpdateContext(context.Background(), d, client); diags.HasError() {
		t.Fatalf("UpdateContext failed: %v", diags)
	}
	if gotMethod != http.MethodPatch || gotPath != "/api/v1/zones/"+zoneID {
		t.Fatalf("unexpected request %s %s", gotMethod, gotPath)
	}
	if gotBody["name"] != "zone-a" || gotBody["description"] != "updated desc" {
		t.Fatalf("PATCH body missing name or description: %#v", gotBody)
	}
}
