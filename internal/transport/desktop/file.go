package desktop

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
)

func (s *Service) fileHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /files/uploads/{upload_id}", s.uploadContent)
	mux.HandleFunc("GET /files/downloads/{entry_id}", s.downloadContent)
	return mux
}

func (s *Service) uploadContent(w http.ResponseWriter, r *http.Request) {
	currentUser, err := s.users.Current(r.Context(), bearerTokenFromAuthorization(r.Header.Get("Authorization")))
	if errors.Is(err, user.ErrInvalidSession) {
		writeFileError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if err != nil {
		writeFileError(w, http.StatusInternalServerError, "user lookup failed")
		return
	}
	uploadID, err := parseID(r.PathValue("upload_id"))
	if err != nil || uploadID == 0 {
		writeFileError(w, http.StatusBadRequest, "invalid upload ID")
		return
	}
	contentRange, err := parseContentRange(r.Header.Get("Content-Range"))
	if err != nil {
		writeFileError(w, http.StatusBadRequest, "invalid Content-Range header")
		return
	}
	if r.ContentLength < 0 {
		writeFileError(w, http.StatusBadRequest, "Content-Length header is required")
		return
	}
	if contentRange.present {
		rangeLength := contentRange.end - contentRange.offset + 1
		if uint64(r.ContentLength) != rangeLength {
			writeFileError(w, http.StatusBadRequest, "Content-Length does not match Content-Range")
			return
		}
	}
	if err := s.drive.UploadContent(r.Context(), currentUser.ID, uploadID, contentRange.offset, contentRange.end, contentRange.total, r.ContentLength, r.Body); err != nil {
		switch {
		case errors.Is(err, drive.ErrUploadNotFound):
			writeFileError(w, http.StatusNotFound, "upload session not found")
		case errors.Is(err, drive.ErrUploadExpired):
			writeFileError(w, http.StatusGone, "upload session expired")
		case errors.Is(err, drive.ErrChecksumMismatch), errors.Is(err, drive.ErrInvalidUpload):
			writeFileError(w, http.StatusUnprocessableEntity, "uploaded content did not match its metadata")
		case errors.Is(err, drive.ErrUploadOffset):
			writeFileError(w, http.StatusConflict, "upload offset does not match the server progress")
		case errors.Is(err, drive.ErrUploadIncomplete):
			// The partial buffer is kept and the session stays resumable, so this
			// is reported as a retryable conflict rather than a fatal 422 that
			// would make clients abort the upload session.
			writeFileError(w, http.StatusConflict, "upload content was not fully received")
		case errors.Is(err, drive.ErrUploadState):
			writeFileError(w, http.StatusConflict, "upload session is not writable")
		default:
			writeFileError(w, http.StatusInternalServerError, "file upload failed")
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) downloadContent(w http.ResponseWriter, r *http.Request) {
	currentUser, err := s.users.Current(r.Context(), bearerTokenFromAuthorization(r.Header.Get("Authorization")))
	if errors.Is(err, user.ErrInvalidSession) {
		writeFileError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if err != nil {
		writeFileError(w, http.StatusInternalServerError, "user lookup failed")
		return
	}
	entryID, err := parseID(r.PathValue("entry_id"))
	if err != nil || entryID == 0 {
		writeFileError(w, http.StatusBadRequest, "invalid entry ID")
		return
	}
	revision, err := s.signer.verifyDownload(currentUser.ID, entryID, r.URL.Query())
	if err != nil {
		writeFileError(w, http.StatusForbidden, "download URL is invalid or expired")
		return
	}
	entry, content, err := s.drive.OpenDownload(r.Context(), currentUser.ID, entryID, revision)
	if err != nil {
		switch {
		case errors.Is(err, drive.ErrDirectoryNotFound):
			writeFileError(w, http.StatusNotFound, "file not found")
		case errors.Is(err, drive.ErrInvalidFolder):
			writeFileError(w, http.StatusBadRequest, "invalid file")
		default:
			writeFileError(w, http.StatusInternalServerError, "file download failed")
		}
		return
	}
	defer content.Close()

	if entry.MediaType != "" {
		w.Header().Set("Content-Type", entry.MediaType)
	}
	if entry.ContentHash != "" {
		w.Header().Set("ETag", `"`+entry.ContentHash+`"`)
		if digest, decodeErr := hex.DecodeString(entry.ContentHash); decodeErr == nil {
			w.Header().Set("Content-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(digest)+":")
		}
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, no-store")
	if disposition := mime.FormatMediaType("attachment", map[string]string{"filename": entry.Name}); disposition != "" {
		w.Header().Set("Content-Disposition", disposition)
	}
	modifiedAt := entry.UpdatedAt
	if entry.ClientUpdatedAt.Valid {
		modifiedAt = entry.ClientUpdatedAt.Time
	}
	if modifiedAt.IsZero() {
		modifiedAt = time.Unix(0, 0)
	}
	http.ServeContent(w, r, entry.Name, modifiedAt, content)
}

func writeFileError(w http.ResponseWriter, status int, message string) {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Bearer realm="syncnest"`)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, message, status)
}

type parsedContentRange struct {
	offset  uint64
	end     uint64
	total   uint64
	present bool
}

// parseContentRange parses a PUT Content-Range such as
// "bytes 1048576-2097151/2097152". An empty header is treated as a fresh
// full-content upload starting at offset zero.
func parseContentRange(header string) (parsedContentRange, error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return parsedContentRange{}, nil
	}
	spec, ok := strings.CutPrefix(header, "bytes ")
	if !ok {
		return parsedContentRange{}, errors.New("content range must start with bytes")
	}
	rangePart, totalPart, ok := strings.Cut(spec, "/")
	if !ok {
		return parsedContentRange{}, errors.New("content range is missing the complete length")
	}
	start, end, ok := strings.Cut(rangePart, "-")
	if !ok {
		return parsedContentRange{}, errors.New("content range is missing the byte range")
	}
	offset, err := strconv.ParseUint(start, 10, 64)
	if err != nil {
		return parsedContentRange{}, err
	}
	last, err := strconv.ParseUint(end, 10, 64)
	if err != nil {
		return parsedContentRange{}, err
	}
	total, err := strconv.ParseUint(totalPart, 10, 64)
	if err != nil {
		return parsedContentRange{}, err
	}
	if total == 0 || last < offset || last >= total {
		return parsedContentRange{}, errors.New("content range is outside the complete length")
	}
	return parsedContentRange{offset: offset, end: last, total: total, present: true}, nil
}

// parseContentRangeOffset retains the offset-only helper for callers that do
// not need the rest of the range metadata.
func parseContentRangeOffset(header string) (uint64, error) {
	parsed, err := parseContentRange(header)
	if err != nil {
		return 0, err
	}
	return parsed.offset, nil
}
