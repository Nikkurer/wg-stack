package validation

import (
	"fmt"
	"net"
	"testing"
)

// CheckIPOverlap checks if two CIDR ranges overlap
func CheckIPOverlap(cidr1, cidr2 string) (bool, error) {
	_, ipNet1, err := net.ParseCIDR(cidr1)
	if err != nil {
		return false, err
	}

	_, ipNet2, err := net.ParseCIDR(cidr2)
	if err != nil {
		return false, err
	}

	// Check if networks overlap
	return ipNet1.Contains(ipNet2.IP) || ipNet2.Contains(ipNet1.IP), nil
}

// ValidateNoIPOverlap validates that no IP ranges in the list overlap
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

func TestCheckIPOverlap(t *testing.T) {
	tests := []struct {
		name    string
		cidr1   string
		cidr2   string
		want    bool
		wantErr bool
	}{
		{
			name:    "overlapping /32 in /24",
			cidr1:   "10.8.0.0/24",
			cidr2:   "10.8.0.2/32",
			want:    true,
			wantErr: false,
		},
		{
			name:    "overlapping /24 in /16",
			cidr1:   "10.8.0.0/16",
			cidr2:   "10.8.0.0/24",
			want:    true,
			wantErr: false,
		},
		{
			name:    "same ranges",
			cidr1:   "10.8.0.2/32",
			cidr2:   "10.8.0.2/32",
			want:    true,
			wantErr: false,
		},
		{
			name:    "non-overlapping ranges",
			cidr1:   "10.8.0.2/32",
			cidr2:   "10.8.0.3/32",
			want:    false,
			wantErr: false,
		},
		{
			name:    "different subnets",
			cidr1:   "10.8.0.0/24",
			cidr2:   "10.8.1.0/24",
			want:    false,
			wantErr: false,
		},
		{
			name:    "invalid CIDR 1",
			cidr1:   "invalid",
			cidr2:   "10.8.0.2/32",
			want:    false,
			wantErr: true,
		},
		{
			name:    "invalid CIDR 2",
			cidr1:   "10.8.0.2/32",
			cidr2:   "invalid",
			want:    false,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CheckIPOverlap(tt.cidr1, tt.cidr2)
			if (err != nil) != tt.wantErr {
				t.Errorf("CheckIPOverlap() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("CheckIPOverlap() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateNoIPOverlap(t *testing.T) {
	tests := []struct {
		name      string
		allowedIPs []string
		wantErr   bool
	}{
		{
			name:      "no overlap",
			allowedIPs: []string{"10.8.0.2/32", "10.8.0.3/32", "10.8.0.4/32"},
			wantErr:   false,
		},
		{
			name:      "overlapping ranges",
			allowedIPs: []string{"10.8.0.0/24", "10.8.0.2/32"},
			wantErr:   true,
		},
		{
			name:      "same ranges",
			allowedIPs: []string{"10.8.0.2/32", "10.8.0.2/32"},
			wantErr:   true,
		},
		{
			name:      "empty list",
			allowedIPs: []string{},
			wantErr:   false,
		},
		{
			name:      "single IP",
			allowedIPs: []string{"10.8.0.2/32"},
			wantErr:   false,
		},
		{
			name:      "different subnets",
			allowedIPs: []string{"10.8.0.0/24", "10.8.1.0/24"},
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateNoIPOverlap(tt.allowedIPs)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateNoIPOverlap() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

