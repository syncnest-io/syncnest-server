package desktop

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

const downloadTicketTTL = 15 * time.Minute

var errInvalidDownloadTicket = errors.New("invalid download ticket")

type fileURLSigner struct {
	secret []byte
	now    func() time.Time
}

func newFileURLSigner(secret string) fileURLSigner {
	return fileURLSigner{secret: []byte(secret), now: time.Now}
}

func (s fileURLSigner) signDownload(ownerID, entryID int64, revision uint64) (string, time.Time) {
	expiresAt := s.currentTime().Add(downloadTicketTTL)
	expires := expiresAt.Unix()
	values := url.Values{}
	values.Set("revision", strconv.FormatUint(revision, 10))
	values.Set("expires", strconv.FormatInt(expires, 10))
	values.Set("signature", s.signature(ownerID, entryID, revision, expires))
	return "/files/downloads/" + strconv.FormatInt(entryID, 10) + "?" + values.Encode(), expiresAt
}

func (s fileURLSigner) verifyDownload(ownerID, entryID int64, values url.Values) (uint64, error) {
	revision, err := strconv.ParseUint(values.Get("revision"), 10, 64)
	if err != nil || revision == 0 {
		return 0, errInvalidDownloadTicket
	}
	expires, err := strconv.ParseInt(values.Get("expires"), 10, 64)
	if err != nil || expires <= s.currentTime().Unix() {
		return 0, errInvalidDownloadTicket
	}
	want, err := hex.DecodeString(s.signature(ownerID, entryID, revision, expires))
	if err != nil {
		return 0, errInvalidDownloadTicket
	}
	provided, err := hex.DecodeString(values.Get("signature"))
	if err != nil || !hmac.Equal(provided, want) {
		return 0, errInvalidDownloadTicket
	}
	return revision, nil
}

func (s fileURLSigner) signature(ownerID, entryID int64, revision uint64, expires int64) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = fmt.Fprintf(mac, "%d:%d:%d:%d", ownerID, entryID, revision, expires)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s fileURLSigner) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}
