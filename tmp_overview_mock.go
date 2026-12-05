package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/syncnest.web.v1.AdminService/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/syncnest.web.v1.AdminService/Login":
			fmt.Fprint(w, `{"user":{"id":"1","username":"admin","displayName":"Administrator","role":"admin","status":"enabled"},"accessToken":"test-access","refreshToken":"test-refresh","accessTokenExpiresAt":"2026-12-06T12:00:00Z","refreshTokenExpiresAt":"2026-12-12T12:00:00Z"}`)
		case "/syncnest.web.v1.AdminService/GetOverview":
			fmt.Fprint(w, `{"users":{"totalCount":"42","enabledCount":"39","disabledCount":"3","adminCount":"2"},"content":{"folderCount":"128","fileCount":"18320","logicalStorageBytes":"135291469824","blobCount":"14280","physicalStorageBytes":"95563022336","deduplicatedBytes":"39728447488","pendingBlobCount":"3","failedBlobCount":"2","deletingBlobCount":"1"},"uploads":{"activeCount":"6","completed24hCount":"184","failed24hCount":"3","expired24hCount":"2","aborted24hCount":"4"},"system":{"serviceName":"syncnest-admin","version":"0.8.0-dev","startedAt":"2026-12-01T03:00:00Z","status":"healthy"},"generatedAt":"2026-12-05T08:30:00Z"}`)
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	})
	_ = http.ListenAndServe("127.0.0.1:8080", nil)
}
