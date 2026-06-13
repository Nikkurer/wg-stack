package validation

import (
	"encoding/base64"
	"fmt"
	"net"
	"strings"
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

// ValidateEndpoint validates endpoint format (host:port)
func ValidateEndpoint(endpoint string) error {
	if endpoint == "" {
		return nil // Optional field
	}

	parts := strings.Split(endpoint, ":")
	if len(parts) != 2 {
		return fmt.Errorf("endpoint must be in format host:port")
	}

	host := parts[0]
	port := parts[1]

	if host == "" {
		return fmt.Errorf("endpoint host cannot be empty")
	}

	// Validate host (IP or hostname)
	if net.ParseIP(host) == nil {
		// Not an IP, check if it's a valid hostname
		if len(host) > 253 {
			return fmt.Errorf("endpoint hostname too long")
		}
	}

	// Validate port
	if port == "" {
		return fmt.Errorf("endpoint port cannot be empty")
	}

	return nil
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

