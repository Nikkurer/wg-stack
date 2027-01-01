package main

import (
	"context"
	"flag"
	"net"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"wg-admin/internal/api"
	"wg-admin/internal/config"
	"wg-admin/internal/fsutil"
	"wg-admin/internal/ippool"
	"wg-admin/internal/logger"
	"wg-admin/internal/service"
	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

const (
	defaultSocketPath      = "/var/run/wg-admin.sock"
	defaultConfigDir       = "/etc/wireguard/wg-admin"
	defaultSystemConfigDir = "/etc/wireguard"
	defaultInterface       = "wg0"
	defaultBackupRetain    = 20
)

func main() {
	backend := flag.String("backend", "wireguard", "wireguard or amneziawg-docker")
	renderOnly := flag.Bool("render-only", false, "Render the AWG boot config offline, then exit")
	socketPath := flag.String("socket", defaultSocketPath, "Unix socket path")
	socketGroup := flag.String("socket-group", "", "Group name for Unix socket access (optional)")
	configDir := flag.String("config-dir", defaultConfigDir, "Configuration directory")
	systemConfigDir := flag.String("system-config-dir", defaultSystemConfigDir, "WireGuard system config directory")
	backupRetain := flag.Int("backup-retain", defaultBackupRetain, "Maximum number of config backups to keep")
	allowedUIDs := flag.String("allowed-uids", "", "Comma-separated list of UIDs allowed to call mutating API endpoints")
	interfaceName := flag.String("interface", defaultInterface, "WireGuard interface name")
	reconcileOnStart := flag.Bool("reconcile-on-start", true, "Reconcile drift on startup")
	reconcileSource := flag.String("reconcile-source", "storage", "Drift reconciliation source: storage (storage->wg) or wg (wg->storage)")
	ipPool := flag.String("ip-pool", "", "IPv4/IPv6 CIDR for automatic peer IP allocation (default: inferred from Address in base config)")
	ipPoolV6 := flag.String("ip-pool-v6", "", "Optional IPv6 CIDR paired with the primary IPv4 pool")
	ipExclude := flag.String("ip-exclude", "", "Comma-separated host IPs excluded from automatic allocation")
	flag.Parse()

	// Initialize logger
	logger := logger.NewLogger()
	if *backend != "wireguard" && *backend != wg.AWGBackend {
		logger.Fatal("Unknown backend")
	}
	if *renderOnly && *backend != wg.AWGBackend {
		logger.Fatal("-render-only requires amneziawg-docker")
	}
	if *backend == wg.AWGBackend && *interfaceName != "wg-ru-clients" {
		logger.Fatal("AWG backend manages only wg-ru-clients")
	}
	if *backend == wg.AWGBackend && *reconcileSource != "storage" {
		logger.Fatal("AWG requires -reconcile-source storage")
	}

	// Ensure required directories exist and are writable
	dirs := []string{
		*configDir,
		filepath.Join(*configDir, "peers"),
		filepath.Join(*configDir, "interfaces"),
		filepath.Join(*configDir, "backups"),
		*systemConfigDir,
	}
	for _, dir := range dirs {
		if err := fsutil.EnsureDir(dir, 0750); err != nil {
			logger.Fatal("Failed to prepare directory", "dir", dir, "error", err)
		}
	}

	if *backend == wg.AWGBackend {
		lock, err := os.OpenFile(filepath.Join(*configDir, ".wg-admin.lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			logger.Fatal("Cannot open AWG owner lock", "error", err)
		}
		defer lock.Close()
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			logger.Fatal("AWG state is locked: stop the other writer before rendering", "error", err)
		}
	}
	if !*renderOnly {
		if err := fsutil.CheckParentDirWritable(*socketPath); err != nil {
			logger.Fatal("Failed to prepare Unix socket path", "socket", *socketPath, "error", err)
		}
	}

	// Initialize storage
	peerStorage := storage.NewPeerStorage(filepath.Join(*configDir, "peers"), logger)

	// Initialize WireGuard manager
	native := wg.NewManagerWithOptions(*interfaceName, *configDir, *systemConfigDir, *backupRetain, logger)
	var wgManager wg.WGManagerInterface = native
	if *backend == wg.AWGBackend {
		wgManager = &wg.AmneziaManager{Manager: native}
	}

	var ipExcludeList []string
	if *ipExclude != "" {
		for _, part := range strings.Split(*ipExclude, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				ipExcludeList = append(ipExcludeList, part)
			}
		}
	}
	poolCfg := ippool.Config{PoolCIDR: *ipPool, PoolV6: *ipPoolV6, Exclude: ipExcludeList}
	configManager := config.NewManagerWithPaths(*configDir, *systemConfigDir, *interfaceName, peerStorage, wgManager, logger, poolCfg)
	if *renderOnly {
		if err := configManager.RenderAWG(); err != nil {
			logger.Fatal("Offline render failed", "error", err)
		}
		return
	}
	if *backend == wg.AWGBackend {
		if err := configManager.CheckAWGOwnership(); err != nil {
			logger.Fatal("AWG ownership check failed", "error", err)
		}
	} else if err := configManager.EnsureBaseConfig(); err != nil {
		logger.Fatal("Failed to initialize base config", "error", err)
	}

	// Initialize API handlers
	peerService := service.NewPeerService(configManager, wgManager, peerStorage)

	source, err := service.ParseReconcileSource(*reconcileSource)
	if err != nil {
		logger.Fatal("Invalid reconcile source", "error", err)
	}
	if *reconcileOnStart {
		service.ReconcileOnStartup(peerService, logger, source)
	}

	apiHandler := api.NewHandler(peerService, logger)

	// Setup HTTP server
	allowed := api.ParseAllowedUIDs(*allowedUIDs)
	mux := http.NewServeMux()
	mux.HandleFunc("/peer/add", api.RequireAllowedUID(allowed, logger, apiHandler.AddPeer))
	mux.HandleFunc("/peer/remove", api.RequireAllowedUID(allowed, logger, apiHandler.RemovePeer))
	mux.HandleFunc("/peer/update", api.RequireAllowedUID(allowed, logger, apiHandler.UpdatePeer))
	mux.HandleFunc("/peer/rotate", api.RequireAllowedUID(allowed, logger, apiHandler.RotatePeer))
	mux.HandleFunc("/peer/list", apiHandler.ListPeers)
	mux.HandleFunc("/peer/drift", apiHandler.PeerDrift)
	mux.HandleFunc("/peer/import-from-wg", api.RequireAllowedUID(allowed, logger, apiHandler.ImportFromWG))
	mux.HandleFunc("/config/restore", api.RequireAllowedUID(allowed, logger, apiHandler.RestoreConfig))
	mux.HandleFunc("/interface/reload", api.RequireAllowedUID(allowed, logger, apiHandler.ReloadInterface))
	mux.HandleFunc("/interface/restart", api.RequireAllowedUID(allowed, logger, apiHandler.RestartInterface))
	mux.HandleFunc("/interface/up", api.RequireAllowedUID(allowed, logger, apiHandler.UpInterface))
	mux.HandleFunc("/interface/down", api.RequireAllowedUID(allowed, logger, apiHandler.DownInterface))
	mux.HandleFunc("/interface/status", apiHandler.InterfaceStatus)
	mux.HandleFunc("/ip/allocated", apiHandler.ListAllocatedIPs)
	mux.HandleFunc("/routes/eu", api.RequireAllowedUID(allowed, logger, apiHandler.EURoutes))

	server := &http.Server{
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		ConnContext:  api.ConnContextWithPeerCred,
	}

	// Remove existing socket if present
	if _, err := os.Stat(*socketPath); err == nil {
		if err := os.Remove(*socketPath); err != nil {
			logger.Fatal("Failed to remove existing socket", "error", err)
		}
	}

	// Create Unix socket listener
	listener, err := net.Listen("unix", *socketPath)
	if err != nil {
		logger.Fatal("Failed to create Unix socket", "error", err)
	}

	if err := os.Chmod(*socketPath, 0660); err != nil {
		logger.Fatal("Failed to set socket permissions", "error", err)
	}
	if *socketGroup != "" {
		group, err := user.LookupGroup(*socketGroup)
		if err != nil {
			logger.Fatal("Failed to lookup socket group", "group", *socketGroup, "error", err)
		}
		gid, err := strconv.Atoi(group.Gid)
		if err != nil {
			logger.Fatal("Failed to parse socket group id", "group", *socketGroup, "error", err)
		}
		if err := os.Chown(*socketPath, 0, gid); err != nil {
			logger.Fatal("Failed to set socket group", "group", *socketGroup, "error", err)
		}
	}

	logger.Info("Starting wg-admin service",
		"socket", *socketPath,
		"config_dir", *configDir,
		"interface", *interfaceName)

	// Start server in goroutine
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			logger.Fatal("Server error", "error", err)
		}
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	logger.Info("Shutting down server...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("Error during server shutdown", "error", err)
	}

	// Cleanup socket
	if err := os.Remove(*socketPath); err != nil {
		logger.Error("Failed to remove socket", "error", err)
	}

	logger.Info("Server stopped")
}
