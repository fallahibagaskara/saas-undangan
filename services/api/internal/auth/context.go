package auth

import (
	"context"

	"github.com/google/uuid"
)

// Info adalah identitas terautentikasi yang dipasang middleware sesi ke context.
type Info struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	Role      string
	// TOTPVerified: sesi ini sudah menyelesaikan 2FA. Customer selalu true
	// (2FA tidak wajib); admin/support true hanya bila sessions.twofa_at
	// terisi. Route admin menolak sesi yang belum terverifikasi 2FA.
	TOTPVerified bool
}

// RequestMeta adalah metadata request (IP & User-Agent) untuk sesi & audit.
type RequestMeta struct {
	IP        string
	UserAgent string
}

type ctxKey int

const (
	infoKey ctxKey = iota
	metaKey
)

func WithInfo(ctx context.Context, info Info) context.Context {
	return context.WithValue(ctx, infoKey, info)
}

func InfoFrom(ctx context.Context) (Info, bool) {
	v, ok := ctx.Value(infoKey).(Info)
	return v, ok
}

func WithMeta(ctx context.Context, m RequestMeta) context.Context {
	return context.WithValue(ctx, metaKey, m)
}

func MetaFrom(ctx context.Context) RequestMeta {
	if v, ok := ctx.Value(metaKey).(RequestMeta); ok {
		return v
	}
	return RequestMeta{}
}
