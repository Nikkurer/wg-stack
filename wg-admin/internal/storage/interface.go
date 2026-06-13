package storage

// Store defines peer persistence operations.
type Store interface {
	Save(*Peer) error
	Load(string) (*Peer, error)
	Delete(string) error
	ListAll() ([]*Peer, error)
	Exists(string) bool
}
