//go:build !linux

package api

import (
	"context"
	"net"
)

type PeerCred struct {
	PID int
	UID int
	GID int
}

func ConnContextWithPeerCred(ctx context.Context, c net.Conn) context.Context {
	return ctx
}

func PeerCredFromContext(ctx context.Context) (PeerCred, bool) {
	return PeerCred{}, false
}
