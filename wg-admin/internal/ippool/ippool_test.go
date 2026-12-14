package ippool

import (
	"strings"
	"testing"

	"wg-admin/internal/storage"
)

const testBaseConfig = `[Interface]
PrivateKey = test
Address = 10.245.80.1/24
ListenPort = 51820
`

func TestParseAddresses(t *testing.T) {
	addrs := ParseAddresses(testBaseConfig)
	if len(addrs) != 1 || addrs[0] != "10.245.80.1/24" {
		t.Fatalf("ParseAddresses() = %v, want [10.245.80.1/24]", addrs)
	}
}

func TestResolvePool_FromAddress(t *testing.T) {
	pool, err := ResolvePool(Config{}, ParseAddresses(testBaseConfig))
	if err != nil {
		t.Fatalf("ResolvePool() error = %v", err)
	}
	if pool != "10.245.80.0/24" {
		t.Fatalf("ResolvePool() = %q, want 10.245.80.0/24", pool)
	}
}

func TestResolvePool_Explicit(t *testing.T) {
	pool, err := ResolvePool(Config{PoolCIDR: "10.8.0.0/24"}, nil)
	if err != nil {
		t.Fatalf("ResolvePool() error = %v", err)
	}
	if pool != "10.8.0.0/24" {
		t.Fatalf("ResolvePool() = %q, want 10.8.0.0/24", pool)
	}
}

func TestAllocateNext_SkipsServerAndNetwork(t *testing.T) {
	ip, err := AllocateNext(Config{}, testBaseConfig, nil)
	if err != nil {
		t.Fatalf("AllocateNext() error = %v", err)
	}
	if ip != "10.245.80.2/32" {
		t.Fatalf("AllocateNext() = %q, want 10.245.80.2/32", ip)
	}
}

func TestAllocateNext_RespectsPeersAndExclude(t *testing.T) {
	peers := []*storage.Peer{
		{PublicKey: "a", AllowedIPs: []string{"10.245.80.2/32"}},
	}
	cfg := Config{Exclude: []string{"10.245.80.3"}}
	ip, err := AllocateNext(cfg, testBaseConfig, peers)
	if err != nil {
		t.Fatalf("AllocateNext() error = %v", err)
	}
	if ip != "10.245.80.4/32" {
		t.Fatalf("AllocateNext() = %q, want 10.245.80.4/32", ip)
	}
}

func TestAllocateNext_ExhaustedPool(t *testing.T) {
	peers := []*storage.Peer{
		{AllowedIPs: []string{"10.0.0.1/32"}},
		{AllowedIPs: []string{"10.0.0.2/32"}},
	}
	_, err := AllocateNext(Config{PoolCIDR: "10.0.0.0/30"}, "", peers)
	if err == nil || !strings.Contains(err.Error(), "no free IP") {
		t.Fatalf("AllocateNext() error = %v, want exhausted pool error", err)
	}
}

func TestBuildReport(t *testing.T) {
	peers := []*storage.Peer{
		{PublicKey: "pk1", AllowedIPs: []string{"10.245.80.10/32"}, Description: "client"},
	}
	report, err := BuildReport(Config{}, testBaseConfig, peers)
	if err != nil {
		t.Fatalf("BuildReport() error = %v", err)
	}
	if report.Pool != "10.245.80.0/24" {
		t.Fatalf("pool = %q", report.Pool)
	}
	if len(report.Server) != 1 || report.Server[0] != "10.245.80.1/24" {
		t.Fatalf("server = %v", report.Server)
	}
	if len(report.Peers) != 1 || report.Peers[0].AllowedIPs[0] != "10.245.80.10/32" {
		t.Fatalf("peers = %+v", report.Peers)
	}
}

func TestAllocatePeerDualStack(t *testing.T) {
	base := testBaseConfig + "Address = fd66::1/64\n"
	cfg := Config{PoolV6: "fd66::/64", Exclude: []string{"fd66::2"}}
	peers := []*storage.Peer{{AllowedIPs: []string{"fd66::3/128"}}}
	ips, err := AllocatePeer(cfg, base, peers)
	if err != nil || strings.Join(ips, ",") != "10.245.80.2/32,fd66::4/128" {
		t.Fatal(ips, err)
	}
	for _, pool := range []string{"fd66::/127", "invalid", "10.0.0.0/24", "fd66::1/64"} {
		cfg.PoolV6 = pool
		if ips, err := AllocatePeer(cfg, base, peers); err == nil || ips != nil {
			t.Fatal(pool, ips, err)
		}
	}
	cfg.PoolV6 = "fd66::/64"
	cfg.Exclude = []string{"fd66::/64"}
	if ips, err := AllocatePeer(cfg, base, nil); err == nil || ips != nil {
		t.Fatal(ips, err)
	}
}
