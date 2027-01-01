package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAsyncDeletionWaiters(t *testing.T) {
	orig := waitPollInterval
	waitPollInterval = 10 * time.Millisecond
	defer func() { waitPollInterval = orig }()

	var listReads, singleReads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/projects/p1/networks":
			if r.URL.Query().Get("include_deleting") != "true" {
				t.Errorf("expected include_deleting=true on list deletion poll, got %q", r.URL.RawQuery)
			}
			n := listReads.Add(1)
			if n < 2 {
				_ = json.NewEncoder(w).Encode(map[string]any{"networks": []any{map[string]any{"id": "net-1", "state": "deleting"}}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"networks": []any{}})
		case "/api/v1/projects/p1/k3s-clusters/c1":
			if r.URL.Query().Get("include_deleting") != "true" {
				t.Errorf("expected include_deleting=true on single deletion poll, got %q", r.URL.RawQuery)
			}
			singleReads.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"cluster": map[string]any{"id": "c1", "state": "error", "last_error": "node drain failed"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{endpoint: srv.URL, apiKey: "lve_ak_test", httpClient: srv.Client()}
	if err := waitForListedDeletion(context.Background(), client, "/api/v1/projects/p1/networks", "networks", "net-1"); err != nil {
		t.Fatalf("waitForListedDeletion err = %v", err)
	}
	if listReads.Load() < 2 {
		t.Fatalf("expected >= 2 list polls, got %d", listReads.Load())
	}
	if err := waitForSingleDeletion(context.Background(), client, "/api/v1/projects/p1/k3s-clusters/c1", "cluster", "c1"); err == nil || !strings.Contains(err.Error(), "node drain failed") {
		t.Fatalf("waitForSingleDeletion error = %v, want node drain failed", err)
	}
	if singleReads.Load() < 1 {
		t.Fatalf("expected >= 1 single poll, got %d", singleReads.Load())
	}
}

func TestSetAttrsClearsOmittedErrorsAndOIDCOverridesButPreservesExtras(t *testing.T) {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "job_id").computed(),
		field(kindString, "last_error").computed(),
		field(kindInt, "last_status_code").computed(),
		field(kindString, "auth_url").optional().computed().clearIfMissing(),
	}
	res := &schema.Resource{Schema: buildSchema(attrs)}
	d := res.TestResourceData()
	d.SetId("r1")
	_ = d.Set("job_id", "job-123")
	_ = d.Set("last_error", "previous boom")
	_ = d.Set("last_status_code", 502)
	_ = d.Set("auth_url", "https://idp.example.com/auth")

	if err := setAttrsWithExtras(d, attrs, map[string]any{"id": "r1"}, preserveExtrasMap(map[string]string{"job_id": "job_id"})); err != nil {
		t.Fatalf("setAttrsWithExtras err = %v", err)
	}
	if got := d.Get("job_id").(string); got != "job-123" {
		t.Fatalf("expected create extra job_id preserved, got %q", got)
	}
	if got := d.Get("last_error").(string); got != "" {
		t.Fatalf("expected omitted last_error cleared, got %q", got)
	}
	if got := d.Get("last_status_code").(int); got != 0 {
		t.Fatalf("expected omitted last_status_code cleared, got %d", got)
	}
	if got := d.Get("auth_url").(string); got != "" {
		t.Fatalf("expected omitted clearIfMissing auth_url cleared, got %q", got)
	}
}

func TestTemplateRequiresImageOrSourceURLOnCreate(t *testing.T) {
	res := resourceTemplate()
	d := res.TestResourceData()
	_ = d.Set("name", "empty-tpl")
	_ = d.Set("image_ref", "https://example.com/img.raw")
	_ = d.Set("os_type", "linux")
	_ = d.Set("minimum_cpus", 1)
	_ = d.Set("minimum_memory_bytes", 1073741824)
	client := &Client{endpoint: "http://127.0.0.1:1", apiKey: "lve_ak_test", httpClient: &http.Client{}}
	diags := res.CreateContext(context.Background(), d, client)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "image_file, source_url, source_vm_id, or source_snapshot_id") {
		t.Fatalf("expected missing image_file/source_url error, got %#v", diags)
	}
}

func TestSecurityGroupRuleReadDistinguishesEmptyFromMalformed(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	res := resourceSecurityGroupRule()
	client := &Client{endpoint: srv.URL, apiKey: "lve_ak_test", httpClient: srv.Client()}

	// Omitted rules (omitempty empty slice) -> not found, clears ID, no error.
	d1 := res.TestResourceData()
	d1.SetId("rule-1")
	_ = d1.Set("project_id", "p1")
	_ = d1.Set("security_group_id", "sg-1")
	body = `{"security_group":{"id":"sg-1"}}`
	if diags := res.ReadContext(context.Background(), d1, client); diags.HasError() || d1.Id() != "" {
		t.Fatalf("expected omitted rules to clear ID without error, id=%q diags=%#v", d1.Id(), diags)
	}

	// Malformed non-array rules -> returns read error and preserves ID.
	d2 := res.TestResourceData()
	d2.SetId("rule-1")
	_ = d2.Set("project_id", "p1")
	_ = d2.Set("security_group_id", "sg-1")
	body = `{"security_group":{"id":"sg-1","rules":"oops"}}`
	if diags := res.ReadContext(context.Background(), d2, client); !diags.HasError() || d2.Id() != "rule-1" {
		t.Fatalf("expected malformed rules to error and keep ID, id=%q diags=%#v", d2.Id(), diags)
	}
}

func TestAlertWebhookRejectsHTTPURL(t *testing.T) {
	res := resourceAlertWebhook()
	_, errs := res.Schema["url"].ValidateFunc("http://hooks.example.com/alert", "url")
	if len(errs) == 0 {
		t.Fatal("expected alert webhook validator to reject http:// URL")
	}
	if _, errs := res.Schema["url"].ValidateFunc("https://hooks.example.com/alert", "url"); len(errs) != 0 {
		t.Fatalf("expected alert webhook validator to accept https:// URL, got %v", errs)
	}
}

func TestNetworkResourceVPCConstraints(t *testing.T) {
	res := resourceNetwork()
	if ext := res.Schema["external_provider_network_id"]; ext != nil {
		t.Fatalf("expected removed external_provider_network_id on latticeve_network, got %#v", ext)
	}
	vpc := res.Schema["vpc_id"]
	if vpc == nil || len(vpc.ConflictsWith) == 0 {
		t.Fatalf("expected vpc_id ConflictsWith to be set, got %#v", vpc)
	}
	prov := res.Schema["provider_network_id"]
	if prov == nil || len(prov.ConflictsWith) == 0 {
		t.Fatalf("expected provider_network_id ConflictsWith to be set, got %#v", prov)
	}
}

func TestVolumeShrinkRejectedAtPlanTime(t *testing.T) {
	res := resourceVolume()
	state := &terraform.InstanceState{
		ID: "11111111-1111-4111-8111-111111111111",
		Attributes: map[string]string{
			"id":         "11111111-1111-4111-8111-111111111111",
			"project_id": "22222222-2222-4222-8222-222222222222",
			"name":       "data",
			"format":     "raw",
			"size_bytes": "21474836480",
		},
	}
	if _, err := res.SimpleDiff(context.Background(), state, terraform.NewResourceConfigRaw(map[string]any{
		"project_id": "22222222-2222-4222-8222-222222222222",
		"name":       "data",
		"format":     "raw",
		"size_bytes": 10737418240,
	}), nil); err == nil || !strings.Contains(err.Error(), "grow-only") {
		t.Fatalf("expected shrink error, got %v", err)
	}
	if _, err := res.SimpleDiff(context.Background(), state, terraform.NewResourceConfigRaw(map[string]any{
		"project_id": "22222222-2222-4222-8222-222222222222",
		"name":       "data",
		"format":     "raw",
		"size_bytes": 32212254720,
	}), nil); err != nil {
		t.Fatalf("expected grow to pass, got %v", err)
	}
}

func TestOIDCProviderWriteOnlySecretCreateValidation(t *testing.T) {
	res := resourceOIDCProvider()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"name":         "sso",
		"issuer":       "https://idp.example.com",
		"client_id":    "cid",
		"redirect_url": "https://ctrl.example.com/auth/callback",
	})
	diags := res.CreateContext(context.Background(), d, &Client{})
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "client_secret is required") {
		t.Fatalf("expected missing client_secret create error, got %v", diags)
	}
}
