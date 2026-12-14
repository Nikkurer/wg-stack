package ippool

import (
	"fmt"
	"net"
	"net/netip"
	"strings"

	"wg-admin/internal/storage"
	"wg-admin/internal/validation"
)

// Config controls automatic peer IP allocation.
type Config struct {
	// PoolCIDR is the allocation pool (e.g. 10.245.80.0/24). Empty = infer from first Address in base config.
	PoolCIDR string
	PoolV6   string
	// Exclude holds host IPs never assigned to peers (in addition to server addresses).
	Exclude []string
}

// PeerAllocation describes a peer's allocated addresses.
type PeerAllocation struct {
	PublicKey   string   `json:"public_key"`
	Description string   `json:"description,omitempty"`
	AllowedIPs  []string `json:"allowed_ips"`
}

// AllocatedReport is the response for GET /ip/allocated.
type AllocatedReport struct {
	Pool   string           `json:"pool"`
	PoolV6 string           `json:"pool_v6,omitempty"`
	Server []string         `json:"server"`
	Peers  []PeerAllocation `json:"peers"`
}

// ParseAddresses extracts Address= lines from a WireGuard [Interface] config section.
func ParseAddresses(baseConfig string) []string {
	var addresses []string
	for _, line := range strings.Split(baseConfig, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, value, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "address") {
			for _, part := range strings.Split(value, ",") {
				part = strings.TrimSpace(part)
				if part != "" {
					addresses = append(addresses, part)
				}
			}
		}
	}
	return addresses
}

// ResolvePool returns the effective pool CIDR from config and base interface addresses.
func ResolvePool(cfg Config, serverAddresses []string) (string, error) {
	if cfg.PoolCIDR != "" {
		if err := validation.ValidateCIDR(cfg.PoolCIDR); err != nil {
			return "", fmt.Errorf("invalid ip pool: %w", err)
		}
		return cfg.PoolCIDR, nil
	}
	if len(serverAddresses) == 0 {
		return "", fmt.Errorf("ip pool not configured: set -ip-pool or Address in base config")
	}
	first := serverAddresses[0]
	_, network, err := net.ParseCIDR(first)
	if err != nil {
		return "", fmt.Errorf("invalid server Address %q: %w", first, err)
	}
	ones, bits := network.Mask.Size()
	if ones == bits {
		return "", fmt.Errorf("cannot infer ip pool from host Address %q: set -ip-pool explicitly", first)
	}
	return network.String(), nil
}

// BuildReport lists server addresses, peer allocations, and the resolved pool.
func BuildReport(cfg Config, baseConfig string, peers []*storage.Peer) (*AllocatedReport, error) {
	server := ParseAddresses(baseConfig)
	pool, err := ResolvePool(cfg, server)
	if err != nil {
		return nil, err
	}

	peerItems := make([]PeerAllocation, 0, len(peers))
	for _, peer := range peers {
		allowed := peer.AllowedIPs
		if allowed == nil {
			allowed = []string{}
		}
		peerItems = append(peerItems, PeerAllocation{
			PublicKey:   peer.PublicKey,
			Description: peer.Description,
			AllowedIPs:  append([]string(nil), allowed...),
		})
	}

	return &AllocatedReport{
		Pool: pool, PoolV6: cfg.PoolV6,
		Server: append([]string(nil), server...),
		Peers:  peerItems,
	}, nil
}

// AllocatePeer resolves both addresses before the manager persists the peer.
func AllocatePeer(cfg Config, base string, peers []*storage.Peer) ([]string, error) {
	first, err := AllocateNext(cfg, base, peers)
	if err != nil {
		return nil, err
	}
	if cfg.PoolV6 == "" {
		return []string{first}, nil
	}
	v6, err := netip.ParsePrefix(cfg.PoolV6)
	if strings.Contains(first, ":") || err != nil || !v6.Addr().Is6() || v6.Addr().Is4In6() || v6 != v6.Masked() {
		return nil, fmt.Errorf("dual-stack requires an IPv4 primary pool and an IPv6 network in -ip-pool-v6")
	}
	cfg.PoolCIDR = cfg.PoolV6
	second, err := AllocateNext(cfg, base, peers)
	if err != nil {
		return nil, err
	}
	return []string{first, second}, nil
}

// AllocateNext picks the next free /32 (IPv4) or /128 (IPv6) in the pool.
func AllocateNext(cfg Config, baseConfig string, peers []*storage.Peer) (string, error) {
	server := ParseAddresses(baseConfig)
	pool, err := ResolvePool(cfg, server)
	if err != nil {
		return "", err
	}

	prefix, err := netip.ParsePrefix(pool)
	if err != nil {
		return "", fmt.Errorf("invalid ip pool: %w", err)
	}
	if !prefix.Addr().Is4() && !prefix.Addr().Is6() {
		return "", fmt.Errorf("unsupported ip pool: %s", pool)
	}

	occupied, err := occupiedCIDRs(server, peers, cfg.Exclude)
	if err != nil {
		return "", err
	}

	suffix := "/32"
	if prefix.Addr().Is6() {
		suffix = "/128"
	}

	// Skip entire occupied subnets, including potentially large IPv6 ranges.
	addr := prefix.Addr()
	if prefix.Bits() < addr.BitLen() {
		addr = addr.Next()
	}
search:
	for addr.IsValid() && prefix.Contains(addr) && !isBroadcast(addr, prefix) {
		for _, raw := range occupied {
			block, err := netip.ParsePrefix(raw)
			if err != nil {
				return "", fmt.Errorf("invalid occupied prefix: %w", err)
			}
			if block.Contains(addr) {
				last := block.Masked().Addr().AsSlice()
				for bit := block.Bits(); bit < len(last)*8; bit++ {
					last[bit/8] |= 1 << (7 - bit%8)
				}
				end, _ := netip.AddrFromSlice(last)
				addr = end.Next()
				continue search
			}
		}
		return addr.String() + suffix, nil
	}
	return "", fmt.Errorf("no free IP addresses in pool %s", pool)
}

// NormalizeHostCIDR reduces an Address or CIDR to a single-host prefix (/32 or /128).
func NormalizeHostCIDR(cidr string) (string, error) {
	ip, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return "", err
	}
	if ip == nil {
		ip = ipNet.IP
	}
	if ip.To4() != nil {
		return ip.String() + "/32", nil
	}
	return ip.String() + "/128", nil
}

func occupiedCIDRs(server []string, peers []*storage.Peer, exclude []string) ([]string, error) {
	var occupied []string
	for _, addr := range server {
		host, err := NormalizeHostCIDR(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid server address %q: %w", addr, err)
		}
		occupied = append(occupied, host)
	}
	for _, ip := range exclude {
		ip = strings.TrimSpace(ip)
		if ip == "" {
			continue
		}
		if !strings.Contains(ip, "/") {
			if strings.Contains(ip, ":") {
				ip += "/128"
			} else {
				ip += "/32"
			}
		}
		if err := validation.ValidateCIDR(ip); err != nil {
			return nil, fmt.Errorf("invalid excluded ip %q: %w", ip, err)
		}
		occupied = append(occupied, ip)
	}
	for _, peer := range peers {
		occupied = append(occupied, peer.AllowedIPs...)
	}
	return occupied, nil
}

func isBroadcast(addr netip.Addr, prefix netip.Prefix) bool {
	if !addr.Is4() {
		return false
	}
	last, ok := broadcastAddr(prefix)
	if !ok {
		return false
	}
	return addr == last
}

func broadcastAddr(prefix netip.Prefix) (netip.Addr, bool) {
	if !prefix.Addr().Is4() {
		return netip.Addr{}, false
	}
	ip := prefix.Addr().As4()
	mask := net.CIDRMask(prefix.Bits(), 32)
	for i := range ip {
		ip[i] |= ^mask[i]
	}
	return netip.AddrFrom4(ip), true
}
