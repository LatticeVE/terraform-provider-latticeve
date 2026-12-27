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

type smtpMockAPI struct {
	mu          sync.Mutex
	settings    map[string]any
	puts        []map[string]any
	deleteCalls int
}

func newSMTPMockAPI() *smtpMockAPI {
	return &smtpMockAPI{
		settings: map[string]any{
			"enabled":            false,
			"host":               "",
			"port":               json.Number("587"),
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
	}
}

func (m *smtpMockAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer lve_ak_test" {
		writeProblem(w, http.StatusUnauthorized, "missing bearer token")
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/cluster/smtp":
		m.mu.Lock()
		response := copySMTPResponse(m.settings)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"smtp": response})
	case r.Method == http.MethodPut && r.URL.Path == "/api/v1/cluster/smtp":
		var body map[string]any
		decoder := json.NewDecoder(r.Body)
		decoder.UseNumber()
		if err := decoder.Decode(&body); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		m.mu.Lock()
		m.puts = append(m.puts, body)
		for key, value := range body {
			if key == "password" {
				m.settings["has_password"] = toString(value) != ""
				continue
			}
			m.settings[key] = value
		}
		m.settings["updated_at"] = "2026-01-02T00:00:00Z"
		response := copySMTPResponse(m.settings)
		m.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"smtp": response})
	case r.Method == http.MethodDelete:
		m.mu.Lock()
		m.deleteCalls++
		m.mu.Unlock()
		writeProblem(w, http.StatusMethodNotAllowed, "delete is not supported")
	default:
		writeProblem(w, http.StatusNotFound, "not found")
	}
}

func copySMTPResponse(settings map[string]any) map[string]any {
	response := make(map[string]any, len(settings))
	for key, value := range settings {
		if key == "password" {
			continue
		}
		response[key] = value
	}
	return response
}

func TestResourceSMTPSettingsLifecycle(t *testing.T) {
	api := newSMTPMockAPI()
	server := httptest.NewServer(api)
	defer server.Close()

	client, err := NewClient(ClientConfig{Endpoint: server.URL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	resource := resourceSMTPSettings()
	ctx := context.Background()

	createData := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"enabled":          true,
		"host":             "smtp.example.invalid",
		"username":         "mailer",
		"password":         "smtp-secret",
		"from_address":     "noreply@example.invalid",
		"notify_invites":   true,
		"notify_alerts":    true,
		"alert_recipients": []any{"ops@example.invalid"},
	})
	if diags := resource.CreateContext(ctx, createData, client); diags.HasError() {
		t.Fatalf("create diagnostics: %v", diags)
	}
	if createData.Id() != smtpSettingsResourceID {
		t.Fatalf("resource ID = %q, want %q", createData.Id(), smtpSettingsResourceID)
	}
	if got := createData.Get("id"); got != smtpSettingsResourceID {
		t.Fatalf("id attribute = %q, want %q", got, smtpSettingsResourceID)
	}
	if got := createData.Get("has_password"); got != true {
		t.Fatalf("has_password = %v, want true", got)
	}
	if got := createData.Get("port"); got != 587 {
		t.Fatalf("default port = %v, want 587", got)
	}
	if got := createData.Get("tls_mode"); got != "starttls" {
		t.Fatalf("default tls_mode = %v, want starttls", got)
	}
	api.mu.Lock()
	if len(api.puts) != 1 {
		api.mu.Unlock()
		t.Fatalf("PUT count = %d, want 1", len(api.puts))
	}
	createPayload := api.puts[0]
	api.mu.Unlock()
	if toString(createPayload["password"]) != "smtp-secret" {
		t.Fatalf("create password = %v", createPayload["password"])
	}
	if toString(createPayload["port"]) != "587" {
		t.Fatalf("create port = %v, want 587", createPayload["port"])
	}

	updateData := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"has_password":       true,
		"enabled":            false,
		"host":               "smtp2.example.invalid",
		"username":           "mailer2",
		"from_address":       "",
		"from_name":          "Ops",
		"notify_invites":     false,
		"notify_alerts":      true,
		"alert_recipients":   []any{},
		"min_alert_severity": "critical",
	})
	updateData.SetId(smtpSettingsResourceID)
	if diags := resource.UpdateContext(ctx, updateData, client); diags.HasError() {
		t.Fatalf("update diagnostics: %v", diags)
	}
	api.mu.Lock()
	if len(api.puts) != 2 {
		api.mu.Unlock()
		t.Fatalf("PUT count = %d, want 2", len(api.puts))
	}
	updatePayload := api.puts[1]
	api.mu.Unlock()
	if _, present := updatePayload["password"]; present {
		t.Fatalf("omitted password should not be sent, got %v", updatePayload["password"])
	}
	if updateData.Get("has_password") != true {
		t.Fatalf("has_password after preserved password = %v, want true", updateData.Get("has_password"))
	}
	if updateData.Get("enabled") != false || updateData.Get("from_name") != "Ops" {
		t.Fatalf("unexpected updated state: enabled=%v from_name=%v", updateData.Get("enabled"), updateData.Get("from_name"))
	}

	clearData := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{
		"enabled":          false,
		"host":             "smtp2.example.invalid",
		"username":         "mailer2",
		"clear_password":   true,
		"from_address":     "",
		"notify_invites":   false,
		"notify_alerts":    true,
		"alert_recipients": []any{},
	})
	clearData.SetId(smtpSettingsResourceID)
	if diags := resource.UpdateContext(ctx, clearData, client); diags.HasError() {
		t.Fatalf("clear password diagnostics: %v", diags)
	}
	api.mu.Lock()
	if len(api.puts) != 3 {
		api.mu.Unlock()
		t.Fatalf("PUT count = %d, want 3", len(api.puts))
	}
	clearPayload := api.puts[2]
	api.mu.Unlock()
	if value, present := clearPayload["password"]; !present || value != "" {
		t.Fatalf("clear_password should send an empty password, got present=%v value=%v", present, value)
	}
	if clearData.Get("has_password") != false {
		t.Fatalf("has_password after clear = %v, want false", clearData.Get("has_password"))
	}

	importData := resource.Data(nil)
	importData.SetId(smtpSettingsResourceID)
	imported, err := resource.Importer.StateContext(ctx, importData, client)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(imported) != 1 || imported[0].Id() != smtpSettingsResourceID {
		t.Fatalf("imported IDs = %v", imported)
	}

	if diags := resource.DeleteContext(ctx, clearData, client); diags.HasError() {
		t.Fatalf("delete diagnostics: %v", diags)
	}
	if clearData.Id() != "" {
		t.Fatalf("delete should clear ID, got %q", clearData.Id())
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.deleteCalls != 0 {
		t.Fatalf("delete should be a no-op, got %d DELETE calls", api.deleteCalls)
	}
}
