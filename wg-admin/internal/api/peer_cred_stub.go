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

type peerCredContextKeyType struct{}

var peerCredContextKey = peerCredContextKeyType{}

func ConnContextWithPeerCred(ctx context.Context, c net.Conn) context.Context {
	return ctx
}

func ContextWithPeerCred(ctx context.Context, cred PeerCred) context.Context {
	return context.WithValue(ctx, peerCredContextKey, cred)
}

func PeerCredFromContext(ctx context.Context) (PeerCred, bool) {
	cred, ok := ctx.Value(peerCredContextKey).(PeerCred)
	return cred, ok
}
