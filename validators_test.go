package main

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func validatorErrors(t *testing.T, fn schema.SchemaValidateFunc, value interface{}) []error {
	t.Helper()
	_, errs := fn(value, "test_field")
	return errs
}

func expectValid(t *testing.T, fn schema.SchemaValidateFunc, value interface{}) {
	t.Helper()
	if errs := validatorErrors(t, fn, value); len(errs) > 0 {
		t.Fatalf("expected %v to be valid, got %v", value, errs)
	}
}

func expectInvalid(t *testing.T, fn schema.SchemaValidateFunc, value interface{}) {
	t.Helper()
	if errs := validatorErrors(t, fn, value); len(errs) == 0 {
		t.Fatalf("expected %v to be invalid", value)
	}
}

func TestValidateIPv4Address(t *testing.T) {
	for _, value := range []string{"10.0.0.1", "198.51.100.2"} {
		expectValid(t, validateIPv4Address, value)
	}
	for _, value := range []string{"", "0.0.0.0", "127.0.0.1", "224.0.0.1", "2001:db8::1", "10.0.0.1/24", "999.1.1.1"} {
		expectInvalid(t, validateIPv4Address, value)
	}
}

func TestValidateHostAddress(t *testing.T) {
	for _, value := range []string{"10.0.0.5", "2001:db8::5"} {
		expectValid(t, validateHostAddress, value)
	}
	for _, value := range []string{"127.0.0.1", "0.0.0.0", "224.0.0.1", "fe80::1%eth0", "not-an-ip"} {
		expectInvalid(t, validateHostAddress, value)
	}
}

func TestValidateCIDRValidators(t *testing.T) {
	for _, value := range []string{"10.0.0.0/24", "0.0.0.0/0"} {
		expectValid(t, validateIPv4CIDR, value)
	}
	for _, value := range []string{"10.0.0.1/24", "2001:db8::/64", "10.0.0.0/33", "10.0.0.0", "not-a-cidr"} {
		expectInvalid(t, validateIPv4CIDR, value)
	}

	for _, value := range []string{"10.0.0.0/8", "::/0"} {
		expectValid(t, validateIPv4OrIPv6CIDR, value)
	}
	for _, value := range []string{"10.0.0.1/24", "not-a-cidr"} {
		expectInvalid(t, validateIPv4OrIPv6CIDR, value)
	}

	expectValid(t, validateIPv6Prefix64, "2001:db8::/64")
	for _, value := range []string{"2001:db8::/48", "2001:db8::1/64", "192.0.2.0/24"} {
		expectInvalid(t, validateIPv6Prefix64, value)
	}

	expectValid(t, validateIPv6Address, "2001:db8::1")
	for _, value := range []string{"::1", "::", "192.0.2.1", "fe80::1%eth0"} {
		expectInvalid(t, validateIPv6Address, value)
	}
}

func TestValidateAbsolutePath(t *testing.T) {
	for _, value := range []string{"/var/lib/latticeve/pools", "/", ""} {
		expectValid(t, validateAbsolutePath(512), value)
	}
	for _, value := range []string{"var/lib/latticeve", "/var/../etc", "/var/\x00", "/var/\nlib"} {
		expectInvalid(t, validateAbsolutePath(512), value)
	}
	longPath := "/" + strings.Repeat("a", 600)
	expectInvalid(t, validateAbsolutePath(512), longPath)
}

func TestValidateText(t *testing.T) {
	expectValid(t, validateText(5, true), "hello")
	expectValid(t, validateText(5, false), "")
	expectInvalid(t, validateText(5, true), "")
	expectInvalid(t, validateText(5, true), "toolong")
	expectInvalid(t, validateText(5, true), "bad\nline")
}

func TestValidateUUIDString(t *testing.T) {
	expectValid(t, validateUUIDString, "11111111-1111-1111-1111-111111111111")
	expectValid(t, validateUUIDString, "")
	expectInvalid(t, validateUUIDString, "not-a-uuid")
}

func TestValidateURLs(t *testing.T) {
	for _, value := range []string{"https://issuer.example.com/realms/main", "https://example.invalid"} {
		expectValid(t, validateHTTPSURL, value)
	}
	for _, value := range []string{
		"http://issuer.example.com",
		"https://user:pass@issuer.example.com",
		"https://issuer.example.com?x=1",
		"https://issuer.example.com#fragment",
		"https://169.254.169.254/latest",
		"https://metadata.google.internal",
		"https://metadata.google.internal./",
		"https://[::ffff:169.254.169.254]/latest",
		"https://localhost/realms",
		"ftp://issuer.example.com",
	} {
		expectInvalid(t, validateHTTPSURL, value)
	}

	for _, value := range []string{"https://latticeve.example.com/callback", "http://127.0.0.1:8080/callback"} {
		expectValid(t, validateRedirectURL, value)
	}
	for _, value := range []string{
		"http://latticeve.example.com/callback",
		"https://latticeve.example.com/callback#fragment",
		"https://user:pass@latticeve.example.com/callback",
		"https://169.254.169.254/callback",
	} {
		expectInvalid(t, validateRedirectURL, value)
	}

	expectValid(t, validateISOURL, "https://example.com/os.iso")
	expectValid(t, validateISOURL, "http://example.com/os.iso")
	for _, value := range []string{
		"ftp://example.com/os.iso",
		"https://169.254.169.254/latest",
		"https://localhost/os.iso",
		"file:///etc/passwd",
		"https://example.com/os.iso#fragment",
	} {
		expectInvalid(t, validateISOURL, value)
	}
	warnings, errs := validateISOURL("http://example.com/os.iso", "test_field")
	if len(errs) > 0 || len(warnings) == 0 {
		t.Fatalf("plaintext ISO URL warnings=%v errs=%v", warnings, errs)
	}
}

func TestValidateQuotaMap(t *testing.T) {
	expectValid(t, validateQuotaMap, map[string]interface{}{
		"instances":     10,
		"vcpus":         20,
		"memory_bytes":  int64(1 << 30),
		"storage_bytes": 0,
		"public_ipv4":   2,
	})
	expectInvalid(t, validateQuotaMap, map[string]interface{}{"unknown": 1})
	expectInvalid(t, validateQuotaMap, map[string]interface{}{"instances": -1})
	expectInvalid(t, validateQuotaMap, map[string]interface{}{"instances": "ten"})
}

func TestValidateVolumeSizeAndDeviceName(t *testing.T) {
	for _, value := range []int{1 << 30, 2 << 30} {
		expectValid(t, validateVolumeSize, value)
	}
	for _, value := range []int{0, 512, (1 << 30) + 1} {
		expectInvalid(t, validateVolumeSize, value)
	}

	for _, value := range []string{"", "vdb", "vdz"} {
		expectValid(t, validateDeviceName, value)
	}
	for _, value := range []string{"vda", "vdA", "sdb", "vdb1"} {
		expectInvalid(t, validateDeviceName, value)
	}
}

func TestValidateBGPAndIntRange(t *testing.T) {
	for _, value := range []int{0, 3, 90, 65535} {
		expectValid(t, validateBGPHoldTime, value)
	}
	for _, value := range []int{-1, 1, 2, 65536} {
		expectInvalid(t, validateBGPHoldTime, value)
	}

	asn := validateIntRange(1, 4294967295)
	expectValid(t, asn, 1)
	expectValid(t, asn, 4294967295)
	expectInvalid(t, asn, 0)
	expectInvalid(t, asn, 4294967296)
}

func TestValidateHTTPOrHTTPSURL(t *testing.T) {
	for _, value := range []string{
		"https://hooks.example.com/latticeve",
		"https://10.0.10.20:8443/alerts",
		"https://alerts.internal:8443/v1/webhook?token=abc",
	} {
		expectValid(t, validateHTTPOrHTTPSURL, value)
	}
	for _, value := range []string{
		"",
		"ftp://example.com/webhook",
		"https://",
		"https://hooks.example.com/with space",
		"hooks.example.com/webhook",
		"http://127.0.0.1:9000/alerts",
		"https://localhost:9000/alerts",
		"https://[::1]:9000/alerts",
		"https://169.254.169.254/latest/meta-data",
		"http://metadata.google.internal/computeMetadata/v1",
		"https://100.100.100.200/latest",
		"https://[fd00:ec2::254]/latest",
		"https://[::ffff:169.254.169.254]/latest",
		"https://user:pass@hooks.example.com/hook",
	} {
		expectInvalid(t, validateHTTPOrHTTPSURL, value)
	}
}

func TestValidateTemplateSourceURL(t *testing.T) {
	for _, value := range []string{
		"",
		"https://objects.example.com/image.raw?sig=secret",
		"https://8.8.8.8/image.raw",
		"https://[2606:4700:4700::1111]/image.raw",
	} {
		expectValid(t, validateTemplateSourceURL, value)
	}
	for _, value := range []string{
		"http://objects.example.com/image.raw",
		"https://localhost/image.raw",
		"https://127.0.0.1/image.raw",
		"https://[::1]/image.raw",
		"https://10.0.0.1/image.raw",
		"https://172.16.0.1/image.raw",
		"https://192.168.1.1/image.raw",
		"https://169.254.169.254/latest/meta-data",
		"https://metadata.google.internal/computeMetadata/v1",
		"https://[::ffff:127.0.0.1]/image.raw",
		"https://100.64.0.1/image.raw",
		"https://0.1.2.3/image.raw",
		"https://[64:ff9b::10.0.0.1]/image.raw",
		"https://objects.example.com:99999/image.raw",
		"https://[2001:db8::1]/image.raw",
		"https://user:pass@objects.example.com/image.raw",
		"https://objects.example.com/image.raw#fragment",
	} {
		expectInvalid(t, validateTemplateSourceURL, value)
	}
}
