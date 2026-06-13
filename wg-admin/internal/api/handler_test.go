package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"wg-admin/internal/logger"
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

// mockConfigManager is a mock implementation of config.ConfigManagerInterface for testing
type mockConfigManager struct {
	addPeerErr     error
	removePeerErr  error
	updatePeerErr  error
	generateErr    error
	applyConfigErr error
	generatePath   string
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

func (m *mockConfigManager) GenerateConfig() (string, error) {
	if m.generateErr != nil {
		return "", m.generateErr
	}
	return m.generatePath, nil
}

func (m *mockConfigManager) ApplyConfig() error {
	return m.applyConfigErr
}

func generateValidPublicKey() string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestHandler_AddPeer(t *testing.T) {
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	logger := logger.NewLogger()
	tmpDir := t.TempDir()
	peerStorage := storage.NewPeerStorage(tmpDir, logger)
	wgManager := &mockWGManager{}
	configManager := &mockConfigManager{}
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

	publicKey := generateValidPublicKey()
	reqBody := UpdatePeerRequest{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.3/32"},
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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	wgManager := &mockWGManager{
		reloadErr: &mockError{message: "reload error"},
	}
	configManager := &mockConfigManager{}
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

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
	handler := NewHandler(configManager, wgManager, peerStorage, logger)

	req := httptest.NewRequest(http.MethodPost, "/interface/down", nil)
	w := httptest.NewRecorder()

	handler.DownInterface(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("DownInterface() status = %d, want %d", w.Code, http.StatusOK)
	}
}

// mockError is a simple error implementation for testing
type mockError struct {
	message string
}

func (e *mockError) Error() string {
	return e.message
}
