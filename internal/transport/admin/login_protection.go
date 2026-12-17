package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/syncnest-io/syncnest-server/pkg/cache"
)

const (
	loginWindow        = time.Minute
	loginIPLimit       = int64(60)
	loginUsernameLimit = int64(20)
	loginFailureWindow = 15 * time.Minute
	loginFailureLimit  = int64(5)
)

var errLoginProtectionUnavailable = errors.New("login protection unavailable")

type loginProtector struct {
	cache  cache.Cache
	logger loginLogger
}

type loginLogger interface {
	WarnContext(context.Context, string, ...any)
}

func newLoginProtector(store cache.Cache, logger loginLogger) *loginProtector {
	return &loginProtector{cache: store, logger: logger}
}

func (p *loginProtector) allow(ctx context.Context, username string) (bool, time.Duration, error) {
	if _, err := p.cache.Get(ctx, p.failureLockKey(username)); err == nil {
		return false, loginFailureWindow, nil
	} else if !errors.Is(err, cache.ErrNotFound) {
		return false, 0, errLoginProtectionUnavailable
	}
	ip := peerIP(ctx)
	ipCount, err := p.cache.Increment(ctx, "syncnest:admin:login:ip:"+keyHash(ip), loginWindow)
	if err != nil {
		return false, 0, errLoginProtectionUnavailable
	}
	usernameCount, err := p.cache.Increment(ctx, "syncnest:admin:login:user:"+keyHash(normalizeUsername(username)), loginWindow)
	if err != nil {
		return false, 0, errLoginProtectionUnavailable
	}
	if ipCount > loginIPLimit || usernameCount > loginUsernameLimit {
		return false, loginWindow, nil
	}
	return true, 0, nil
}

func (p *loginProtector) recordFailure(ctx context.Context, username string) (bool, int64, error) {
	count, err := p.cache.Increment(ctx, "syncnest:admin:login:failure:"+keyHash(normalizeUsername(username)), loginFailureWindow)
	if err != nil {
		return false, 0, errLoginProtectionUnavailable
	}
	if count >= loginFailureLimit {
		if err := p.cache.Set(ctx, p.failureLockKey(username), []byte("1"), loginFailureWindow); err != nil {
			return false, count, errLoginProtectionUnavailable
		}
		return true, count, nil
	}
	return false, count, nil
}

func (p *loginProtector) clearFailure(ctx context.Context, username string) {
	_ = p.cache.Delete(ctx, "syncnest:admin:login:failure:"+keyHash(normalizeUsername(username)))
	_ = p.cache.Delete(ctx, p.failureLockKey(username))
}

func (p *loginProtector) failureLockKey(username string) string {
	return "syncnest:admin:login:failure-lock:" + keyHash(normalizeUsername(username))
}

func (p *loginProtector) logFailure(ctx context.Context, username string, count int64) {
	if p.logger == nil {
		return
	}
	p.logger.WarnContext(ctx, "admin login failed", "username_hash", keyHash(normalizeUsername(username)), "failure_count", count, "peer_ip", peerIP(ctx))
}

func rateLimitedError(ctx context.Context, retryAfter time.Duration) error {
	if callInfo, ok := connect.CallInfoForServerContext(ctx); ok {
		callInfo.ResponseHeader().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
	}
	return connect.NewError(connect.CodeResourceExhausted, "too many login attempts")
}

func peerIP(ctx context.Context) string {
	if callInfo, ok := connect.CallInfoForServerContext(ctx); ok {
		peer := strings.TrimSpace(callInfo.PeerAddr)
		if host, _, err := net.SplitHostPort(peer); err == nil {
			return host
		}
		if peer != "" {
			return peer
		}
	}
	return "unknown"
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func keyHash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}
