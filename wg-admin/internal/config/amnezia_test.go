package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

func TestAWGDeploymentAndLifecycle(t *testing.T) {
	root := t.TempDir()
	system := filepath.Join(root, "wg_confs")
	peers := filepath.Join(root, "peers")
	interfaces := filepath.Join(root, "interfaces")
	bin := filepath.Join(root, "bin")
	mkdirTestDirs(t, system, peers, interfaces, bin)
	write := func(path, data string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), mode); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	const iface = "wg-ru-clients"
	baseFile := filepath.Join(interfaces, iface+".base.conf")
	base := "[Interface]\nPrivateKey = mock\nAddress = 10.245.80.1/24\nListenPort = 443\nMTU = 1280\nHeaderProtectionKey = secret\nS4 = 10\n"
	write(baseFile, base, 0600)
	final := filepath.Join(system, iface+".conf")
	log := logger.NewLogger()
	store := storage.NewPeerStorage(peers, log)
	backend := &wg.AmneziaManager{Manager: wg.NewManagerWithOptions(iface, root, system, 20, log)}
	manager := NewManagerWithPaths(root, system, iface, store, backend, log)
	key := generateValidPublicKey()
	t.Setenv("AWG_PUBLIC", key)
	t.Setenv("AWG_DIR", system)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("CAPTURE", filepath.Join(root, "capture"))
	write(filepath.Join(bin, "systemctl"), "#!/bin/sh\n[ \"$1\" = show ] || exit 42\nprintf 'active\\n'\n", 0700)
	write(filepath.Join(bin, "docker"), `#!/bin/sh
set -eu
case "$*" in
 "exec amneziawg-wg-ru-clients awg show wg-ru-clients dump") printf 'private\t%s\t443\toff\n' "$AWG_PUBLIC"; if [ -n "${LIVE_PEER:-}" ]; then printf '%s\t(none)\t(none)\t10.245.80.2/32\t0\t123\t456\toff\n' "$LIVE_PEER"; fi;;
 "exec amneziawg-wg-ru-clients awg-quick strip /config/wg_confs/"*) sed '/^Address =/d; /^MTU =/d' "$AWG_DIR/${5#/config/wg_confs/}";;
 "exec -i amneziawg-wg-ru-clients awg syncconf wg-ru-clients /dev/stdin") cat > "$CAPTURE"; [ -z "${FAIL_SYNC:-}" ];;
 *) exit 41;;
esac
`, 0700)
	if err := manager.RenderAWG(); err != nil {
		t.Fatal(err)
	}
	if read(final) != base {
		t.Fatal("first boot did not preserve interface")
	}
	peer := &storage.Peer{PublicKey: key, AllowedIPs: []string{"10.245.80.2/32"}}
	if err := manager.AddPeer(peer); err != nil {
		t.Fatal(err)
	}
	synced := read(os.Getenv("CAPTURE"))
	if !strings.Contains(synced, "HeaderProtectionKey = secret") || !strings.Contains(synced, "S4 = 10") || strings.Contains(synced, "Address =") || !strings.Contains(synced, key) {
		t.Fatal("incorrect live config")
	}
	t.Setenv("LIVE_PEER", key)
	status, err := backend.GetInterfaceStatus()
	if err != nil || len(status.Peers) != 1 || status.Peers[0].TransferTx != 456 {
		t.Fatalf("status failed: %v", err)
	}
	write(baseFile, strings.Replace(base, "1280", "1300", 1), 0600)
	if err := manager.RenderAWG(); err != nil {
		t.Fatal(err)
	}
	deployed := read(final)
	if !strings.Contains(deployed, "MTU = 1300") || !strings.Contains(deployed, key) {
		t.Fatal("redeploy lost peer or base")
	}
	before, _ := os.Stat(final)
	if err := manager.RenderAWG(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(final)
	if !os.SameFile(before, after) {
		t.Fatal("no-op render rewrote file")
	}
	t.Setenv("FAIL_SYNC", "yes")
	if err := manager.RemovePeer(key); err == nil || !store.Exists(key) || read(final) != deployed {
		t.Fatal("failed apply did not preserve disk and storage")
	}
	t.Setenv("FAIL_SYNC", "")
	if err := manager.RemovePeer(key); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIVE_PEER", "")
	backups, err := backend.ListBackups()
	if err != nil || len(backups) < 2 {
		t.Fatal("expected distinct backups")
	}
	if _, err := manager.RestoreConfig(backups[0]); err != nil {
		t.Fatal(err)
	}
	if !store.Exists(key) || read(final) != deployed {
		t.Fatal("restore did not recover peer data")
	}
	if err := store.Delete(key); err != nil {
		t.Fatal(err)
	}
	if err := manager.RenderAWG(); err == nil || read(final) != deployed {
		t.Fatal("unowned peer overwritten")
	}
	write(final, base, 0600)
	t.Setenv("LIVE_PEER", key)
	if err := manager.ApplyConfig(); err == nil {
		t.Fatal("unowned live peer overwritten")
	}
	t.Setenv("LIVE_PEER", "")
	write(filepath.Join(peers, "broken.json"), "{", 0600)
	if err := manager.RenderAWG(); err == nil {
		t.Fatal("invalid storage accepted")
	}
}
