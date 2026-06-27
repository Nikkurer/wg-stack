package validation

import (
	"encoding/base64"
	"testing"
)

// generateValidPublicKey generates a valid WireGuard public key for testing
func generateValidPublicKey() string {
	// Generate 32 random bytes and encode as base64
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestValidatePublicKey(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		wantErr bool
	}{
		{
			name:    "valid public key",
			key:     generateValidPublicKey(),
			wantErr: false,
		},
		{
			name:    "empty key",
			key:     "",
			wantErr: true,
		},
		{
			name:    "too short key",
			key:     "short",
			wantErr: true,
		},
		{
			name:    "too long key",
			key:     "this_is_a_very_long_key_that_exceeds_the_required_length_of_44_characters",
			wantErr: true,
		},
		{
			name:    "invalid base64",
			key:     "invalid_base64_key_that_is_exactly_44_chars!!",
			wantErr: true,
		},
		{
			name:    "wrong length after decode",
			key:     base64.StdEncoding.EncodeToString([]byte("short")),
			wantErr: true,
		},
		{
			name:    "valid public key with slash",
			key:     "Pz8/Pz8/Pz8/Pz8/Pz8/Pz8/Pz8/Pz8/Pz8/Pz8/Pz8=",
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePublicKey(tt.key)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidatePublicKey() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateCIDR(t *testing.T) {
	tests := []struct {
		name    string
		cidr    string
		wantErr bool
	}{
		{
			name:    "valid IPv4 CIDR",
			cidr:    "10.8.0.2/32",
			wantErr: false,
		},
		{
			name:    "valid IPv4 CIDR with subnet",
			cidr:    "10.8.0.0/24",
			wantErr: false,
		},
		{
			name:    "valid IPv6 CIDR",
			cidr:    "2001:db8::/32",
			wantErr: false,
		},
		{
			name:    "empty CIDR",
			cidr:    "",
			wantErr: true,
		},
		{
			name:    "invalid format",
			cidr:    "10.8.0.2",
			wantErr: true,
		},
		{
			name:    "invalid IP",
			cidr:    "999.999.999.999/32",
			wantErr: true,
		},
		{
			name:    "invalid mask",
			cidr:    "10.8.0.2/99",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateCIDR(tt.cidr)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateCIDR() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateAllowedIPs(t *testing.T) {
	tests := []struct {
		name      string
		allowedIPs []string
		wantErr   bool
	}{
		{
			name:      "valid single IP",
			allowedIPs: []string{"10.8.0.2/32"},
			wantErr:   false,
		},
		{
			name:      "valid multiple IPs",
			allowedIPs: []string{"10.8.0.2/32", "10.8.0.3/32"},
			wantErr:   false,
		},
		{
			name:      "valid IPv6",
			allowedIPs: []string{"2001:db8::1/128"},
			wantErr:   false,
		},
		{
			name:      "empty list",
			allowedIPs: []string{},
			wantErr:   true,
		},
		{
			name:      "nil list",
			allowedIPs: nil,
			wantErr:   true,
		},
		{
			name:      "invalid IP in list",
			allowedIPs: []string{"10.8.0.2/32", "invalid"},
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateAllowedIPs(tt.allowedIPs)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateAllowedIPs() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateEndpoint(t *testing.T) {
	tests := []struct {
		name    string
		endpoint string
		wantErr bool
	}{
		{
			name:     "valid IPv4 endpoint",
			endpoint: "192.168.1.1:51820",
			wantErr:  false,
		},
		{
			name:     "valid hostname endpoint",
			endpoint: "example.com:51820",
			wantErr:  false,
		},
		// IPv6 endpoints in WireGuard typically use brackets, but our validator
		// expects host:port format. For now, we'll skip this test case or use IPv4
		// {
		// 	name:     "valid IPv6 endpoint",
		// 	endpoint: "[2001:db8::1]:51820",
		// 	wantErr:  false,
		// },
		{
			name:     "empty endpoint (optional)",
			endpoint: "",
			wantErr:  false,
		},
		{
			name:     "missing port",
			endpoint: "192.168.1.1",
			wantErr:  true,
		},
		{
			name:     "missing host",
			endpoint: ":51820",
			wantErr:  true,
		},
		{
			name:     "invalid format",
			endpoint: "192.168.1.1:51820:extra",
			wantErr:  true,
		},
		{
			name:     "hostname too long",
			endpoint: generateLongHostname(254) + ":51820",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEndpoint(tt.endpoint)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateEndpoint() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateEndpoint_NewlineRejected(t *testing.T) {
	endpoint := "evil.example.com\n[Peer]\nPublicKey = injected:51820"
	if err := ValidateEndpoint(endpoint); err == nil {
		t.Fatal("expected newline in endpoint to be rejected")
	}
}

func TestValidateEndpoint_IPv6(t *testing.T) {
	if err := ValidateEndpoint("[2001:db8::1]:51820"); err != nil {
		t.Errorf("ValidateEndpoint() error = %v, want nil", err)
	}
}

func TestValidateEndpoint_InvalidPort(t *testing.T) {
	if err := ValidateEndpoint("example.com:0"); err == nil {
		t.Fatal("expected port 0 to be rejected")
	}
	if err := ValidateEndpoint("example.com:70000"); err == nil {
		t.Fatal("expected port 70000 to be rejected")
	}
}

func generateLongHostname(length int) string {
	hostname := make([]byte, length)
	for i := range hostname {
		hostname[i] = 'a'
	}
	return string(hostname)
}

func TestValidatePersistentKeepalive(t *testing.T) {
	validValue := 25
	invalidLow := -1
	invalidHigh := 65536
	zeroValue := 0
	maxValue := 65535

	tests := []struct {
		name      string
		keepalive *int
		wantErr   bool
	}{
		{
			name:      "valid value",
			keepalive: &validValue,
			wantErr:   false,
		},
		{
			name:      "zero value",
			keepalive: &zeroValue,
			wantErr:   false,
		},
		{
			name:      "max value",
			keepalive: &maxValue,
			wantErr:   false,
		},
		{
			name:      "nil (optional)",
			keepalive: nil,
			wantErr:   false,
		},
		{
			name:      "negative value",
			keepalive: &invalidLow,
			wantErr:   true,
		},
		{
			name:      "too high value",
			keepalive: &invalidHigh,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePersistentKeepalive(tt.keepalive)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidatePersistentKeepalive() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

