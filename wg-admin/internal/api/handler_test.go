package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"wg-admin/internal/config"
	"wg-admin/internal/ippool"
	"wg-admin/internal/logger"
	"wg-admin/internal/service"
	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

// mockWGManager is a mock implementation of wg.WGManagerInterface for testing
type mockWGManager struct {
	applyConfigErr    error
	reloadErr         error
	restartErr        error
	upErr             error
	downErr           error
	getStatusErr      error
	createBackupErr   error
	createBackupPath  string
	interfaceStatus   *wg.InterfaceStatus
}

func (m *mockWGManager) ApplyConfig(configPath string) error {
	return m.applyConfigErr
}

func (m *mockWGManager) ReloadInterface() error {
	return m.reloadErr
}

func (m *mockWGManager) RestartInterface() error {
	return m.restartErr
}

func (m *mockWGManager) UpInterface() error {
	return m.upErr
}

func (m *mockWGManager) DownInterface() error {
	return m.downErr
}

func (m *mockWGManager) GetInterfaceStatus() (*wg.InterfaceStatus, error) {
	if m.getStatusErr != nil {
		return nil, m.getStatusErr
	}
	return m.interfaceStatus, nil
}

func (m *mockWGManager) CreateBackup() (string, error) {
	if m.createBackupErr != nil {
		return "", m.createBackupErr
	}
	return m.createBackupPath, nil
}

func (m *mockWGManager) ListBackups() ([]string, error) {
	return nil, nil
}

func (m *mockWGManager) ResolveBackupPath(name string) (string, error) {
	return "", fmt.Errorf("backup not found: %s", name)
}

// mockConfigManager is a mock implementation of config.ConfigManagerInterface for testing
type mockConfigManager struct {
	addPeerErr      error
	removePeerErr   error
	updatePeerErr   error
	rotatePeerErr   error
	restoreConfig   string
	restoreConfigErr error
	generateErr     error
	applyConfigErr  error
	generatePath    string
}

func (m *mockConfigManager) AddPeer(peer *storage.Peer) error {
	return m.addPeerErr
}

func (m *mockConfigManager) RemovePeer(publicKey string) error {
	return m.removePeerErr
}

func (m *mockConfigManager) UpdatePeer(peer *storage.Peer) error {
	return m.updatePeerErr
}

func (m *mockConfigManager) UpdatePeerFields(publicKey string, patch config.PeerPatch) error {
	return m.updatePeerErr
}

func (m *mockConfigManager) RotatePeer(oldPublicKey, newPublicKey string) error {
	return m.rotatePeerErr
}

func (m *mockConfigManager) RestoreConfig(backupName string) (string, error) {
	if m.restoreConfigErr != nil {
		return "", m.restoreConfigErr
	}
	return m.restoreConfig, nil
}

func (m *mockConfigManager) GenerateConfig() (string, error) {
	if m.generateErr != nil {
		return "", m.generateErr
	}
	return m.generatePath, nil
}

func (m *mockConfigManager) ApplyConfig() error {
	return m.applyConfigErr
}

func (m *mockConfigManager) ListAllocatedIPs() (*ippool.AllocatedReport, error) {
	return &ippool.AllocatedReport{Pool: "10.0.0.0/24"}, nil
}

func generateValidPublicKey() string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func newTestHandler(configManager config.ConfigManagerInterface, wgManager wg.WGManagerInterface, peerStorage *storage.PeerStorage, log *logger.Logger) *Handler {
	return NewHandler(service.NewPeerService(configManager, wgManager, peerStorage), log)
}

func TestHandler_AddPeer(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	publicKey := generateValidPublicKey()
	reqBody := AddPeerRequest{
		PublicKey:   publicKey,
		AllowedIPs:  []string{"10.8.0.2/32"},
		Description: "Test peer",
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/add", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.AddPeer(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("AddPeer() status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp Response
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.Status != "ok" {
		t.Errorf("Response status = %s, want ok", resp.Status)
	}
}

func TestHandler_AddPeer_InvalidMethod(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodGet, "/peer/add", nil)
	w := httptest.NewRecorder()

	handler.AddPeer(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("AddPeer() status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandler_AddPeer_InvalidJSON(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodPost, "/peer/add", bytes.NewReader([]byte("invalid json")))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.AddPeer(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("AddPeer() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandler_AddPeer_InvalidPublicKey(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	reqBody := AddPeerRequest{
		PublicKey:  "invalid",
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/add", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.AddPeer(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("AddPeer() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandler_AddPeer_InvalidAllowedIPs(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	publicKey := generateValidPublicKey()
	reqBody := AddPeerRequest{
		PublicKey:  publicKey,
		AllowedIPs: []string{"invalid"},
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/add", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.AddPeer(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("AddPeer() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandler_AddPeer_ConfigError(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{
		addPeerErr: &mockError{message: "config error"},
	}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	publicKey := generateValidPublicKey()
	reqBody := AddPeerRequest{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/add", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.AddPeer(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("AddPeer() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHandler_RemovePeer(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	publicKey := generateValidPublicKey()
	reqBody := RemovePeerRequest{
		PublicKey: publicKey,
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/remove", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.RemovePeer(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("RemovePeer() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandler_RemovePeer_ConfigError(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{
		removePeerErr: &mockError{message: "config error"},
	}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	publicKey := generateValidPublicKey()
	reqBody := RemovePeerRequest{
		PublicKey: publicKey,
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/remove", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.RemovePeer(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("RemovePeer() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHandler_UpdatePeer(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	publicKey := generateValidPublicKey()
	
	// First add a peer
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}
	peerStorage.Save(peer)

	reqBody := UpdatePeerRequest{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.3/32"},
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/update", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.UpdatePeer(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("UpdatePeer() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandler_UpdatePeer_NotFound(t *testing.T) {
	handler, _ := setupHandlerWithRealConfig(t)

	publicKey := generateValidPublicKey()
	allowedIPs := []string{"10.8.0.3/32"}
	reqBody := UpdatePeerRequest{
		PublicKey:  publicKey,
		AllowedIPs: allowedIPs,
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/update", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.UpdatePeer(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("UpdatePeer() status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandler_RotatePeer(t *testing.T) {
	handler, peerStorage := setupHandlerWithRealConfig(t)

	oldKey := generateValidPublicKey()
	newKeyBytes := make([]byte, 32)
	for i := range newKeyBytes {
		newKeyBytes[i] = byte(i + 32)
	}
	newKey := base64.StdEncoding.EncodeToString(newKeyBytes)

	if err := peerStorage.Save(&storage.Peer{
		PublicKey:  oldKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	reqBody := RotatePeerRequest{
		OldPublicKey: oldKey,
		NewPublicKey: newKey,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/rotate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.RotatePeer(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("RotatePeer() status = %d, want %d", w.Code, http.StatusOK)
	}

	if !peerStorage.Exists(newKey) {
		t.Fatal("rotated peer should exist under new key")
	}
}

func TestHandler_RotatePeer_NotFound(t *testing.T) {
	handler, _ := setupHandlerWithRealConfig(t)

	oldKey := generateValidPublicKey()
	newKeyBytes := make([]byte, 32)
	for i := range newKeyBytes {
		newKeyBytes[i] = byte(i + 32)
	}
	newKey := base64.StdEncoding.EncodeToString(newKeyBytes)

	reqBody := RotatePeerRequest{
		OldPublicKey: oldKey,
		NewPublicKey: newKey,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/rotate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.RotatePeer(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("RotatePeer() status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandler_RestoreConfig(t *testing.T) {
	logger := logger.NewLogger()
	configManager := &mockConfigManager{restoreConfig: "wg0.conf-20250613-120000"}
	handler := newTestHandler(configManager, &mockWGManager{}, storage.NewPeerStorage(t.TempDir(), logger), logger)

	reqBody := RestoreConfigRequest{Backup: "wg0.conf-20250613-120000"}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/config/restore", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.RestoreConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("RestoreConfig() status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal response: %v", err)
	}
	data, ok := resp.Data.(map[string]interface{})
	if !ok || data["restored_from"] != "wg0.conf-20250613-120000" {
		t.Errorf("response data = %v, want restored_from", resp.Data)
	}
}

func TestHandler_RestoreConfig_NotFound(t *testing.T) {
	logger := logger.NewLogger()
	configManager := &mockConfigManager{restoreConfigErr: fmt.Errorf("backup not found: missing")}
	handler := newTestHandler(configManager, &mockWGManager{}, storage.NewPeerStorage(t.TempDir(), logger), logger)

	reqBody := RestoreConfigRequest{Backup: "wg0.conf-20250613-120000"}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/config/restore", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.RestoreConfig(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("RestoreConfig() status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandler_PeerDrift(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	if err := peerStorage.Save(&storage.Peer{
		PublicKey:  "stored-only",
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	wgManager := &mockWGManager{
		interfaceStatus: &wg.InterfaceStatus{
			Peers: []wg.PeerStatus{{PublicKey: "wg-only", AllowedIPs: []string{"10.8.0.3/32"}}},
		},
	}
	handler := newTestHandler(&mockConfigManager{}, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodGet, "/peer/drift", nil)
	w := httptest.NewRecorder()
	handler.PeerDrift(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("PeerDrift() status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal response: %v", err)
	}
	data, ok := resp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("response data type = %T, want map", resp.Data)
	}
	if data["in_sync"] != false {
		t.Errorf("in_sync = %v, want false", data["in_sync"])
	}
}

func TestHandler_ImportFromWG(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{
		interfaceStatus: &wg.InterfaceStatus{
			State: "UP",
			Peers: []wg.PeerStatus{{PublicKey: generateValidPublicKey(), AllowedIPs: []string{"10.8.0.9/32"}}},
		},
	}
	handler := newTestHandler(&mockConfigManager{}, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodPost, "/peer/import-from-wg", nil)
	w := httptest.NewRecorder()
	handler.ImportFromWG(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("ImportFromWG() status = %d, want %d, body=%s", w.Code, http.StatusOK, w.Body.String())
	}
}

func TestHandler_ListPeers(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{
		interfaceStatus: &wg.InterfaceStatus{
			Name:  "wg0",
			State: "UP",
			Peers: []wg.PeerStatus{},
		},
	}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	// Add some peers
	publicKey1 := generateValidPublicKey()
	publicKey2 := generateValidPublicKey()
	
	peers := []*storage.Peer{
		{
			PublicKey:  publicKey1,
			AllowedIPs: []string{"10.8.0.2/32"},
		},
		{
			PublicKey:  publicKey2,
			AllowedIPs: []string{"10.8.0.3/32"},
		},
	}

	for _, peer := range peers {
		peerStorage.Save(peer)
	}

	req := httptest.NewRequest(http.MethodGet, "/peer/list", nil)
	w := httptest.NewRecorder()

	handler.ListPeers(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListPeers() status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp Response
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.Status != "ok" {
		t.Errorf("Response status = %s, want ok", resp.Status)
	}
}

func TestHandler_ListPeers_WithStatus(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	
	publicKey1 := generateValidPublicKey()
	handshake := int64(1690000100)
	
	wgManager := &mockWGManager{
		interfaceStatus: &wg.InterfaceStatus{
			Name:  "wg0",
			State: "UP",
			Peers: []wg.PeerStatus{
				{
					PublicKey:       publicKey1,
					AllowedIPs:      []string{"10.8.0.2/32"},
					LatestHandshake: &handshake,
					TransferRx:      123123,
					TransferTx:      22222,
				},
			},
		},
	}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	// Add peer
	peer := &storage.Peer{
		PublicKey:  publicKey1,
		AllowedIPs: []string{"10.8.0.2/32"},
	}
	peerStorage.Save(peer)

	req := httptest.NewRequest(http.MethodGet, "/peer/list", nil)
	w := httptest.NewRecorder()

	handler.ListPeers(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListPeers() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandler_InterfaceStatus(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{
		interfaceStatus: &wg.InterfaceStatus{
			Name:      "wg0",
			PublicKey: "test-key",
			State:     "UP",
			Peers:     []wg.PeerStatus{},
		},
	}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodGet, "/interface/status", nil)
	w := httptest.NewRecorder()

	handler.InterfaceStatus(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("InterfaceStatus() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandler_InterfaceStatus_Error(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{
		getStatusErr: &mockError{message: "status error"},
	}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodGet, "/interface/status", nil)
	w := httptest.NewRecorder()

	handler.InterfaceStatus(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("InterfaceStatus() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHandler_ReloadInterface(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodPost, "/interface/reload", nil)
	w := httptest.NewRecorder()

	handler.ReloadInterface(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ReloadInterface() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandler_ReloadInterface_Error(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{
		applyConfigErr: &mockError{message: "reload error"},
	}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodPost, "/interface/reload", nil)
	w := httptest.NewRecorder()

	handler.ReloadInterface(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("ReloadInterface() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHandler_RestartInterface(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodPost, "/interface/restart", nil)
	w := httptest.NewRecorder()

	handler.RestartInterface(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("RestartInterface() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandler_UpInterface(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodPost, "/interface/up", nil)
	w := httptest.NewRecorder()

	handler.UpInterface(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("UpInterface() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandler_DownInterface(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodPost, "/interface/down", nil)
	w := httptest.NewRecorder()

	handler.DownInterface(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("DownInterface() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func setupHandlerWithRealConfig(t *testing.T) (*Handler, *storage.PeerStorage) {
	t.Helper()

	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	if err := os.MkdirAll(peersDir, 0755); err != nil {
		t.Fatalf("MkdirAll peers: %v", err)
	}
	if err := os.MkdirAll(interfacesDir, 0755); err != nil {
		t.Fatalf("MkdirAll interfaces: %v", err)
	}

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	wgManager := &mockWGManager{}
	systemDir := filepath.Join(tmpDir, "system")
	configManager := config.NewManagerWithPaths(tmpDir, systemDir, "wg0", peerStorage, wgManager, log)
	return newTestHandler(configManager, wgManager, peerStorage, log), peerStorage
}

func TestHandler_UpdatePeer_Endpoint(t *testing.T) {
	handler, peerStorage := setupHandlerWithRealConfig(t)
	publicKey := generateValidPublicKey()

	if err := peerStorage.Save(&storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	endpoint := "203.0.113.1:51820"
	reqBody := UpdatePeerRequest{
		PublicKey: publicKey,
		Endpoint:  &endpoint,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/update", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.UpdatePeer(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("UpdatePeer() status = %d, want %d", w.Code, http.StatusOK)
	}

	loaded, err := peerStorage.Load(publicKey)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.Endpoint != "203.0.113.1:51820" {
		t.Errorf("Endpoint = %q, want 203.0.113.1:51820", loaded.Endpoint)
	}
}

func TestHandler_UpdatePeer_Description(t *testing.T) {
	handler, peerStorage := setupHandlerWithRealConfig(t)
	publicKey := generateValidPublicKey()

	if err := peerStorage.Save(&storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	description := "updated label"
	reqBody := UpdatePeerRequest{
		PublicKey:   publicKey,
		Description: &description,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/update", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.UpdatePeer(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("UpdatePeer() status = %d, want %d", w.Code, http.StatusOK)
	}

	loaded, err := peerStorage.Load(publicKey)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.Description != "updated label" {
		t.Errorf("Description = %q, want updated label", loaded.Description)
	}
}

func TestHandler_UpdatePeer_PersistentKeepalive(t *testing.T) {
	handler, peerStorage := setupHandlerWithRealConfig(t)
	publicKey := generateValidPublicKey()
	keepalive := 42

	if err := peerStorage.Save(&storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	reqBody := UpdatePeerRequest{
		PublicKey:           publicKey,
		PersistentKeepalive: &keepalive,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/update", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.UpdatePeer(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("UpdatePeer() status = %d, want %d", w.Code, http.StatusOK)
	}

	loaded, err := peerStorage.Load(publicKey)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.PersistentKeepalive == nil || *loaded.PersistentKeepalive != 42 {
		t.Errorf("PersistentKeepalive = %v, want 42", loaded.PersistentKeepalive)
	}
}

func TestHandler_UpdatePeer_InvalidEndpoint(t *testing.T) {
	handler, peerStorage := setupHandlerWithRealConfig(t)
	publicKey := generateValidPublicKey()

	if err := peerStorage.Save(&storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	endpoint := "invalid-endpoint"
	reqBody := UpdatePeerRequest{
		PublicKey: publicKey,
		Endpoint:  &endpoint,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/update", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.UpdatePeer(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("UpdatePeer() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandler_UpdatePeer_ConfigError(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	wgManager := &mockWGManager{applyConfigErr: &mockError{message: "apply failed"}}
	configManager := config.NewManagerWithPaths(tmpDir, filepath.Join(tmpDir, "system"), "wg0", peerStorage, wgManager, log)
	handler := newTestHandler(configManager, wgManager, peerStorage, log)

	publicKey := generateValidPublicKey()
	if err := peerStorage.Save(&storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	description := "trigger update"
	reqBody := UpdatePeerRequest{
		PublicKey:   publicKey,
		Description: &description,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/peer/update", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.UpdatePeer(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("UpdatePeer() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHandler_ListPeers_MergesRuntimeStatus(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)

	publicKey := generateValidPublicKey()
	storedEndpoint := "10.0.0.1:51820"
	runtimeEndpoint := "203.0.113.9:51820"
	handshake := int64(1690000100)
	keepalive := 25

	if err := peerStorage.Save(&storage.Peer{
		PublicKey:           publicKey,
		AllowedIPs:          []string{"10.8.0.2/32"},
		Endpoint:            storedEndpoint,
		PersistentKeepalive: intPtr(10),
		Description:         "stored peer",
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	wgManager := &mockWGManager{
		interfaceStatus: &wg.InterfaceStatus{
			Name:  "wg0",
			State: "UP",
			Peers: []wg.PeerStatus{
				{
					PublicKey:           publicKey,
					AllowedIPs:          []string{"10.8.0.2/32"},
					LatestHandshake:     &handshake,
					TransferRx:          123123,
					TransferTx:          22222,
					Endpoint:            runtimeEndpoint,
					PersistentKeepalive: &keepalive,
				},
			},
		},
	}
	configManager := &mockConfigManager{}
	handler := newTestHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodGet, "/peer/list", nil)
	w := httptest.NewRecorder()
	handler.ListPeers(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("ListPeers() status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp Response
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	data, ok := resp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("response data type = %T, want map", resp.Data)
	}
	peersRaw, ok := data["peers"].([]interface{})
	if !ok || len(peersRaw) != 1 {
		t.Fatalf("peers = %v, want one peer", data["peers"])
	}
	peer0, ok := peersRaw[0].(map[string]interface{})
	if !ok {
		t.Fatalf("peer type = %T, want map", peersRaw[0])
	}

	if peer0["public_key"] != publicKey {
		t.Errorf("public_key = %v, want %q", peer0["public_key"], publicKey)
	}
	if peer0["description"] != "stored peer" {
		t.Errorf("description = %v, want stored peer", peer0["description"])
	}
	if peer0["endpoint"] != runtimeEndpoint {
		t.Errorf("endpoint = %v, want runtime %q", peer0["endpoint"], runtimeEndpoint)
	}
	if peer0["latest_handshake"] != float64(handshake) {
		t.Errorf("latest_handshake = %v, want %d", peer0["latest_handshake"], handshake)
	}
	if peer0["transfer_rx"] != float64(123123) {
		t.Errorf("transfer_rx = %v, want 123123", peer0["transfer_rx"])
	}
	if peer0["transfer_tx"] != float64(22222) {
		t.Errorf("transfer_tx = %v, want 22222", peer0["transfer_tx"])
	}
	if peer0["persistent_keepalive"] != float64(keepalive) {
		t.Errorf("persistent_keepalive = %v, want %d", peer0["persistent_keepalive"], keepalive)
	}
}

func intPtr(i int) *int {
	return &i
}

// mockError is a simple error implementation for testing
type mockError struct {
	message string
}

func (e *mockError) Error() string {
	return e.message
}
