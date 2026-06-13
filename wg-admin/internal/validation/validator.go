package validation

import (
	"encoding/base64"
	"fmt"
	"net"
	"strconv"
	"strings"
	"unicode"
)

// ValidatePublicKey checks if the public key is valid (Base64, 44 characters)
func ValidatePublicKey(key string) error {
	if key == "" {
		return fmt.Errorf("public key cannot be empty")
	}

	// WireGuard public keys are exactly 32 bytes, base64 encoded = 44 characters
	if len(key) != 44 {
		return fmt.Errorf("public key must be 44 characters long, got %d", len(key))
	}

	if strings.Contains(key, "/") {
		return fmt.Errorf("public key must not contain '/'")
	}

	// Try to decode as base64
	decoded, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		return fmt.Errorf("public key is not valid base64: %w", err)
	}

	if len(decoded) != 32 {
		return fmt.Errorf("public key must decode to 32 bytes, got %d", len(decoded))
	}

	return nil
}

// ValidateCIDR checks if the CIDR notation is valid
func ValidateCIDR(cidr string) error {
	if cidr == "" {
		return fmt.Errorf("CIDR cannot be empty")
	}

	_, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return fmt.Errorf("invalid CIDR format: %w", err)
	}

	if ipNet == nil {
		return fmt.Errorf("failed to parse CIDR: %s", cidr)
	}

	return nil
}

// ValidateAllowedIPs validates a list of CIDR addresses
func ValidateAllowedIPs(allowedIPs []string) error {
	if len(allowedIPs) == 0 {
		return fmt.Errorf("allowed_ips cannot be empty")
	}

	for _, ip := range allowedIPs {
		if err := ValidateCIDR(ip); err != nil {
			return fmt.Errorf("invalid allowed_ip %s: %w", ip, err)
		}
	}

	return nil
}

// SanitizeConfigValue rejects values that must not appear in WireGuard config files.
func SanitizeConfigValue(s string) error {
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' || unicode.IsControl(r) {
			return fmt.Errorf("value contains invalid control characters")
		}
	}
	return nil
}

// ValidateEndpoint validates endpoint format (host:port or [ipv6]:port)
func ValidateEndpoint(endpoint string) error {
	if endpoint == "" {
		return nil // Optional field
	}

	if err := SanitizeConfigValue(endpoint); err != nil {
		return fmt.Errorf("invalid endpoint: %w", err)
	}

	host, port, err := splitEndpointHostPort(endpoint)
	if err != nil {
		return err
	}

	if host == "" {
		return fmt.Errorf("endpoint host cannot be empty")
	}

	if net.ParseIP(host) == nil {
		if len(host) > 253 {
			return fmt.Errorf("endpoint hostname too long")
		}
	}

	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return fmt.Errorf("endpoint port must be between 1 and 65535")
	}

	return nil
}

func splitEndpointHostPort(endpoint string) (string, string, error) {
	if strings.HasPrefix(endpoint, "[") {
		idx := strings.LastIndex(endpoint, "]:")
		if idx == -1 {
			return "", "", fmt.Errorf("endpoint must be in format [ipv6]:port")
		}
		return endpoint[1:idx], endpoint[idx+2:], nil
	}

	parts := strings.Split(endpoint, ":")
	if len(parts) != 2 {
		return "", "", fmt.Errorf("endpoint must be in format host:port")
	}
	return parts[0], parts[1], nil
}

// CheckIPOverlap checks if two CIDR ranges overlap.
func CheckIPOverlap(cidr1, cidr2 string) (bool, error) {
	_, ipNet1, err := net.ParseCIDR(cidr1)
	if err != nil {
		return false, err
	}

	_, ipNet2, err := net.ParseCIDR(cidr2)
	if err != nil {
		return false, err
	}

	return ipNet1.Contains(ipNet2.IP) || ipNet2.Contains(ipNet1.IP), nil
}

// ValidateNoIPOverlap validates that no IP ranges in the list overlap.
func ValidateNoIPOverlap(allowedIPs []string) error {
	for i := 0; i < len(allowedIPs); i++ {
		for j := i + 1; j < len(allowedIPs); j++ {
			overlap, err := CheckIPOverlap(allowedIPs[i], allowedIPs[j])
			if err != nil {
				return err
			}
			if overlap {
				return fmt.Errorf("IP ranges overlap: %s and %s", allowedIPs[i], allowedIPs[j])
			}
		}
	}
	return nil
}

// ValidatePersistentKeepalive validates keepalive value (should be 0-65535)
func ValidatePersistentKeepalive(keepalive *int) error {
	if keepalive == nil {
		return nil // Optional field
	}

	if *keepalive < 0 || *keepalive > 65535 {
		return fmt.Errorf("persistent_keepalive must be between 0 and 65535, got %d", *keepalive)
	}

	return nil
}
