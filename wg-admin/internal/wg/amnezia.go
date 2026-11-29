package wg

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"wg-admin/internal/validation"
)

const AWGBackend = "amneziawg-docker"

type AmneziaManager struct {
	*Manager
}

func (m *AmneziaManager) container() string { return "amneziawg-" + m.interfaceName }

func awgCommand(input []byte, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s failed: %w", name, err)
	}
	return out, nil
}

func (m *AmneziaManager) ApplyConfig(path string) error {
	rel, err := filepath.Rel(m.systemConfigDir, path)
	if err != nil || !filepath.IsLocal(rel) || filepath.Base(rel) != m.interfaceName+".conf" {
		return fmt.Errorf("AWG candidate must be inside the mounted wg_confs directory")
	}
	conf, err := awgCommand(nil, "docker", "exec", m.container(), "awg-quick", "strip", filepath.Join("/config/wg_confs", rel))
	if err != nil {
		return fmt.Errorf("awg-quick strip: %w", err)
	}
	if !bytes.Contains(conf, []byte("[Interface]")) {
		return fmt.Errorf("awg-quick strip produced no interface")
	}
	_, err = awgCommand(conf, "docker", "exec", "-i", m.container(), "awg", "syncconf", m.interfaceName, "/dev/stdin")
	return err
}

func (m *AmneziaManager) unitAction(action string) error {
	_, err := awgCommand(nil, "systemctl", action, m.container()+".service")
	return err
}

func (m *AmneziaManager) UpInterface() error      { return m.unitAction("start") }
func (m *AmneziaManager) DownInterface() error    { return m.unitAction("stop") }
func (m *AmneziaManager) RestartInterface() error { return m.unitAction("restart") }
func (m *AmneziaManager) ReloadInterface() error {
	return m.ApplyConfig(filepath.Join(m.systemConfigDir, m.interfaceName+".conf"))
}

func (m *AmneziaManager) GetInterfaceStatus() (*InterfaceStatus, error) {
	state, err := awgCommand(nil, "systemctl", "show", "--property=ActiveState", "--value", m.container()+".service")
	if err != nil {
		return nil, err
	}
	switch strings.TrimSpace(string(state)) {
	case "inactive":
		return &InterfaceStatus{Name: m.interfaceName, State: "DOWN", Peers: []PeerStatus{}}, nil
	case "active":
	default:
		return nil, fmt.Errorf("AWG service not ready")
	}
	out, err := awgCommand(nil, "docker", "exec", m.container(), "awg", "show", m.interfaceName, "dump")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	header := strings.Split(lines[0], "\t")
	if len(header) < 4 || validation.ValidatePublicKey(header[1]) != nil {
		return nil, fmt.Errorf("invalid AWG interface status")
	}
	for _, line := range lines[1:] {
		fields := strings.Split(line, "\t")
		if len(fields) != 8 || validation.ValidatePublicKey(fields[0]) != nil {
			return nil, fmt.Errorf("invalid AWG peer status")
		}
		if fields[1] != "(none)" {
			return nil, fmt.Errorf("unmanaged preshared key on AWG peer; refusing lossy sync")
		}
	}
	status := m.parseWgShowDump(string(out))
	status.State = "UP"
	return status, nil
}
