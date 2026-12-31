package main

import (
	"encoding/hex"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func validateIntRange(min, max int64) schema.SchemaValidateFunc {
	return func(i interface{}, k string) ([]string, []error) {
		value, ok := i.(int)
		if !ok {
			return nil, []error{fmt.Errorf("%s: expected an integer", k)}
		}
		n := int64(value)
		if n < min || n > max {
			return nil, []error{fmt.Errorf("%s must be between %d and %d", k, min, max)}
		}
		return nil, nil
	}
}

func validateText(maxLen int, required bool) schema.SchemaValidateFunc {
	return func(i interface{}, k string) ([]string, []error) {
		value, ok := i.(string)
		if !ok {
			return nil, []error{fmt.Errorf("%s: expected a string", k)}
		}
		if !utf8.ValidString(value) || strings.ContainsRune(value, '\x00') || containsControlRune(value) {
			return nil, []error{fmt.Errorf("%s must be valid text without control characters", k)}
		}
		if utf8.RuneCountInString(value) > maxLen {
			return nil, []error{fmt.Errorf("%s must be at most %d characters", k, maxLen)}
		}
		if required && strings.TrimSpace(value) == "" {
			return nil, []error{fmt.Errorf("%s must not be empty", k)}
		}
		return nil, nil
	}
}

func containsControlRune(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func validateAbsolutePath(maxLen int) schema.SchemaValidateFunc {
	return func(i interface{}, k string) ([]string, []error) {
		value, ok := i.(string)
		if !ok {
			return nil, []error{fmt.Errorf("%s: expected a string", k)}
		}
		if strings.TrimSpace(value) == "" {
			return nil, nil
		}
		if !utf8.ValidString(value) || strings.ContainsRune(value, '\x00') || containsControlRune(value) {
			return nil, []error{fmt.Errorf("%s must be valid text without control characters", k)}
		}
		if utf8.RuneCountInString(value) > maxLen {
			return nil, []error{fmt.Errorf("%s must be at most %d characters", k, maxLen)}
		}
		if !strings.HasPrefix(value, "/") {
			return nil, []error{fmt.Errorf("%s must be an absolute path", k)}
		}
		for _, segment := range strings.Split(value, "/") {
			if segment == ".." {
				return nil, []error{fmt.Errorf("%s must not contain '..' path segments", k)}
			}
		}
		return nil, nil
	}
}

func validateUUIDString(i interface{}, k string) ([]string, []error) {
	value, ok := i.(string)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected a string", k)}
	}
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	if !validUUID(value) {
		return nil, []error{fmt.Errorf("%s must be a UUID", k)}
	}
	return nil, nil
}

func parseIPField(i interface{}, k string) (netip.Addr, []error) {
	value, ok := i.(string)
	if !ok {
		return netip.Addr{}, []error{fmt.Errorf("%s: expected a string", k)}
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(value))
	if err != nil {
		return netip.Addr{}, []error{fmt.Errorf("%s must be a valid IP address", k)}
	}
	if addr.Zone() != "" {
		return netip.Addr{}, []error{fmt.Errorf("%s must not include an IPv6 zone", k)}
	}
	return addr, nil
}

func validateHostAddress(i interface{}, k string) ([]string, []error) {
	addr, errs := parseIPField(i, k)
	if errs != nil {
		return nil, errs
	}
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() {
		return nil, []error{fmt.Errorf("%s must be a unicast address other than loopback or unspecified", k)}
	}
	return nil, nil
}

func validateIPv4Address(i interface{}, k string) ([]string, []error) {
	addr, errs := parseIPField(i, k)
	if errs != nil {
		return nil, errs
	}
	if !addr.Is4() || addr.Is4In6() || addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() {
		return nil, []error{fmt.Errorf("%s must be a valid unicast IPv4 address", k)}
	}
	return nil, nil
}

func validateIPv6Address(i interface{}, k string) ([]string, []error) {
	addr, errs := parseIPField(i, k)
	if errs != nil {
		return nil, errs
	}
	if !addr.Is6() || addr.Is4In6() || addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() {
		return nil, []error{fmt.Errorf("%s must be a valid unicast IPv6 address", k)}
	}
	return nil, nil
}

func parsePrefixField(i interface{}, k string) (netip.Prefix, []error) {
	value, ok := i.(string)
	if !ok {
		return netip.Prefix{}, []error{fmt.Errorf("%s: expected a string", k)}
	}
	prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
	if err != nil {
		return netip.Prefix{}, []error{fmt.Errorf("%s must be a valid CIDR prefix", k)}
	}
	if prefix != prefix.Masked() {
		return netip.Prefix{}, []error{fmt.Errorf("%s must be a canonical network prefix", k)}
	}
	return prefix, nil
}

func validateIPv4CIDR(i interface{}, k string) ([]string, []error) {
	prefix, errs := parsePrefixField(i, k)
	if errs != nil {
		return nil, errs
	}
	if !prefix.Addr().Is4() || prefix.Addr().Is4In6() {
		return nil, []error{fmt.Errorf("%s must be an IPv4 CIDR", k)}
	}
	return nil, nil
}

func validateIPv4OrIPv6CIDR(i interface{}, k string) ([]string, []error) {
	prefix, errs := parsePrefixField(i, k)
	if errs != nil {
		return nil, errs
	}
	if prefix.Addr().Is4In6() || (!prefix.Addr().Is4() && !prefix.Addr().Is6()) {
		return nil, []error{fmt.Errorf("%s must be an IPv4 or IPv6 CIDR", k)}
	}
	return nil, nil
}

func validateIPv6Prefix64(i interface{}, k string) ([]string, []error) {
	prefix, errs := parsePrefixField(i, k)
	if errs != nil {
		return nil, errs
	}
	if !prefix.Addr().Is6() || prefix.Addr().Is4In6() || prefix.Bits() != 64 {
		return nil, []error{fmt.Errorf("%s must be a canonical IPv6 /64 prefix", k)}
	}
	return nil, nil
}

func parseURLField(i interface{}, k string) (*url.URL, []error) {
	value, ok := i.(string)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected a string", k)}
	}
	value = strings.TrimSpace(value)
	if value == "" || !utf8.ValidString(value) || strings.ContainsRune(value, '\x00') || containsControlRune(value) {
		return nil, []error{fmt.Errorf("%s must be a valid URL", k)}
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.Opaque != "" || parsed.User != nil {
		return nil, []error{fmt.Errorf("%s must be an absolute URL without userinfo", k)}
	}
	return parsed, nil
}

func rejectLinkLocalMetadataHost(host string) error {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" {
		return fmt.Errorf("host is required")
	}
	switch host {
	case "metadata", "metadata.google.internal", "metadata.goog", "instance-data", "instance-data.ec2.internal":
		return fmt.Errorf("host %q is not allowed", host)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		addr = addr.Unmap()
		if addr.Zone() != "" || addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
			return fmt.Errorf("host %q is not allowed", host)
		}
		switch addr.String() {
		case "100.100.100.200", "fd00:ec2::254":
			return fmt.Errorf("host %q is not allowed", host)
		}
	}
	return nil
}

func rejectSensitiveURLHost(host string) error {
	if err := rejectLinkLocalMetadataHost(host); err != nil {
		return err
	}
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return fmt.Errorf("host %q is not allowed", host)
	}
	if addr, err := netip.ParseAddr(host); err == nil && addr.Unmap().IsLoopback() {
		return fmt.Errorf("host %q is not allowed", host)
	}
	return nil
}

func validateTemplateSourceURL(i interface{}, k string) ([]string, []error) {
	value, ok := i.(string)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected a string", k)}
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if len(value) > 2048 || strings.ContainsAny(value, "\x00\r\n\t ") || containsControlRune(value) {
		return nil, []error{fmt.Errorf("%s must be at most 2048 characters without whitespace", k)}
	}
	parsed, err := url.Parse(value)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Opaque != "" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" || parsed.RawFragment != "" {
		return nil, []error{fmt.Errorf("%s must be a public HTTPS URL without userinfo or fragment", k)}
	}
	host := parsed.Hostname()
	if err := rejectSensitiveURLHost(host); err != nil {
		return nil, []error{fmt.Errorf("%s: %v", k, err)}
	}
	if err := rejectNonPublicTemplateHost(host); err != nil {
		return nil, []error{fmt.Errorf("%s: %v", k, err)}
	}
	if port := parsed.Port(); port != "" {
		var n int
		for _, r := range port {
			if r < '0' || r > '9' {
				return nil, []error{fmt.Errorf("%s has an invalid port", k)}
			}
			n = n*10 + int(r-'0')
			if n > 65535 {
				return nil, []error{fmt.Errorf("%s has an invalid port", k)}
			}
		}
		if n < 1 {
			return nil, []error{fmt.Errorf("%s has an invalid port", k)}
		}
	}
	return nil, nil
}

var forbiddenTemplateHostPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("255.255.255.255/32"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001:db8::/32"),
}

func rejectNonPublicTemplateHost(host string) error {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return nil
	}
	addr = addr.Unmap()
	if addr.Zone() != "" || !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return fmt.Errorf("host %q is not a public address", host)
	}
	for _, prefix := range forbiddenTemplateHostPrefixes {
		if prefix.Contains(addr) {
			return fmt.Errorf("host %q is not a public address", host)
		}
	}
	return nil
}

func validateSHA256Hex(i interface{}, k string) ([]string, []error) {
	value, ok := i.(string)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected a string", k)}
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if len(value) != 64 {
		return nil, []error{fmt.Errorf("%s must be a 64-character SHA-256 hex digest", k)}
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return nil, []error{fmt.Errorf("%s must be a 64-character SHA-256 hex digest", k)}
	}
	return nil, nil
}

func validateHTTPSURL(i interface{}, k string) ([]string, []error) {
	parsed, errs := parseURLField(i, k)
	if errs != nil {
		return nil, errs
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, []error{fmt.Errorf("%s must be an explicit HTTPS URL without query or fragment", k)}
	}
	if err := rejectSensitiveURLHost(parsed.Hostname()); err != nil {
		return nil, []error{fmt.Errorf("%s: %v", k, err)}
	}
	return nil, nil
}

func validateRedirectURL(i interface{}, k string) ([]string, []error) {
	parsed, errs := parseURLField(i, k)
	if errs != nil {
		return nil, errs
	}
	if parsed.Fragment != "" {
		return nil, []error{fmt.Errorf("%s must not contain a fragment", k)}
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return nil, []error{fmt.Errorf("%s must use http or https", k)}
	}
	if scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
		return nil, []error{fmt.Errorf("%s must use HTTPS for non-loopback hosts", k)}
	}
	if err := rejectLinkLocalMetadataHost(parsed.Hostname()); err != nil {
		return nil, []error{fmt.Errorf("%s: %v", k, err)}
	}
	return nil, nil
}

func validateISOURL(i interface{}, k string) ([]string, []error) {
	value, ok := i.(string)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected a string", k)}
	}
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, errs := parseURLField(i, k)
	if errs != nil {
		return nil, errs
	}
	if parsed.Fragment != "" {
		return nil, []error{fmt.Errorf("%s must not contain a fragment", k)}
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return nil, []error{fmt.Errorf("%s must use http or https", k)}
	}
	if err := rejectSensitiveURLHost(parsed.Hostname()); err != nil {
		return nil, []error{fmt.Errorf("%s: %v", k, err)}
	}
	if scheme == "http" {
		return []string{fmt.Sprintf("%s uses plaintext HTTP; prefer HTTPS", k)}, nil
	}
	return nil, nil
}

func validateQuotaMap(i interface{}, k string) ([]string, []error) {
	quotas, ok := i.(map[string]interface{})
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected a map of quota limits", k)}
	}
	allowed := map[string]bool{
		"instances":     true,
		"vcpus":         true,
		"memory_bytes":  true,
		"storage_bytes": true,
		"public_ipv4":   true,
	}
	var errs []error
	for name, raw := range quotas {
		if !allowed[name] {
			errs = append(errs, fmt.Errorf("%s[%q] is not a supported quota resource", k, name))
			continue
		}
		value, err := toInt64(raw)
		if err != nil || value < 0 {
			errs = append(errs, fmt.Errorf("%s[%q] must be a non-negative integer", k, name))
		}
	}
	return nil, errs
}

func validateVolumeSize(i interface{}, k string) ([]string, []error) {
	value, ok := i.(int)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected an integer", k)}
	}
	size := int64(value)
	if size < int64(1<<30) {
		return nil, []error{fmt.Errorf("%s must be at least 1 GiB", k)}
	}
	if size%512 != 0 {
		return nil, []error{fmt.Errorf("%s must be a multiple of 512 bytes", k)}
	}
	return nil, nil
}

func validateRootDiskBytes(i interface{}, k string) ([]string, []error) {
	value, ok := i.(int)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected an integer", k)}
	}
	size := int64(value)
	if size < 512 {
		return nil, []error{fmt.Errorf("%s must be at least 512 bytes", k)}
	}
	if size%512 != 0 {
		return nil, []error{fmt.Errorf("%s must be a multiple of 512 bytes", k)}
	}
	return nil, nil
}

func validateDeviceName(i interface{}, k string) ([]string, []error) {
	value, ok := i.(string)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected a string", k)}
	}
	if value == "" {
		return nil, nil
	}
	if len(value) != 3 || !strings.HasPrefix(value, "vd") || value[2] < 'b' || value[2] > 'z' {
		return nil, []error{fmt.Errorf("%s must be a device name from vdb to vdz", k)}
	}
	return nil, nil
}

func validateBGPHoldTime(i interface{}, k string) ([]string, []error) {
	value, ok := i.(int)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected an integer", k)}
	}
	if value == 0 {
		return nil, nil
	}
	if value < 3 || value > 65535 {
		return nil, []error{fmt.Errorf("%s must be 0 (controller default) or between 3 and 65535", k)}
	}
	return nil, nil
}

func validateHTTPOrHTTPSURL(i interface{}, k string) ([]string, []error) {
	value, ok := i.(string)
	if !ok {
		return nil, []error{fmt.Errorf("%s: expected a string", k)}
	}
	trimmed := strings.TrimSpace(value)
	if len(trimmed) < 8 || len(trimmed) > 2048 || strings.ContainsAny(trimmed, " \t\r\n\x00") || containsControlRune(trimmed) {
		return nil, []error{fmt.Errorf("%s must be a valid HTTP or HTTPS URL (8-2048 characters, no whitespace)", k)}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Opaque != "" || parsed.Host == "" || parsed.User != nil {
		return nil, []error{fmt.Errorf("%s must be a valid http:// or https:// URL without userinfo", k)}
	}
	if err := rejectSensitiveURLHost(parsed.Hostname()); err != nil {
		return nil, []error{fmt.Errorf("%s: %v", k, err)}
	}
	return nil, nil
}
