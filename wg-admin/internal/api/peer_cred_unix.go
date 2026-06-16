//go:build linux

package api

import (
	"context"
	"net"
	"syscall"
)

type PeerCred struct {
	PID int
	UID int
	GID int
}

type peerCredContextKeyType struct{}

var peerCredContextKey = peerCredContextKeyType{}

func ConnContextWithPeerCred(ctx context.Context, c net.Conn) context.Context {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return ctx
	}

	cred, err := peerCredFromUnixConn(uc)
	if err != nil {
		return ctx
	}

	return context.WithValue(ctx, peerCredContextKey, cred)
}

func peerCredFromUnixConn(uc *net.UnixConn) (PeerCred, error) {
	var cred PeerCred
	raw, err := uc.SyscallConn()
	if err != nil {
		return cred, err
	}

	var controlErr error
	if err := raw.Control(func(fd uintptr) {
		ucred, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if err != nil {
			controlErr = err
			return
		}
		cred = PeerCred{
			PID: int(ucred.Pid),
			UID: int(ucred.Uid),
			GID: int(ucred.Gid),
		}
	}); err != nil {
		return cred, err
	}
	if controlErr != nil {
		return cred, controlErr
	}

	return cred, nil
}

func PeerCredFromContext(ctx context.Context) (PeerCred, bool) {
	cred, ok := ctx.Value(peerCredContextKey).(PeerCred)
	return cred, ok
}

// ContextWithPeerCred attaches peer credentials to a context (used in tests and by ConnContextWithPeerCred).
func ContextWithPeerCred(ctx context.Context, cred PeerCred) context.Context {
	return context.WithValue(ctx, peerCredContextKey, cred)
}
