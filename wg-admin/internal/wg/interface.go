package wg

// WGManagerInterface defines the interface for WireGuard management operations
type WGManagerInterface interface {
	ApplyConfig(configPath string) error
	ReloadInterface() error
	RestartInterface() error
	UpInterface() error
	DownInterface() error
	GetInterfaceStatus() (*InterfaceStatus, error)
	CreateBackup() (string, error)
	ListBackups() ([]string, error)
	ResolveBackupPath(name string) (string, error)
}

