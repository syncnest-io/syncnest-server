package admin

import "testing"

func TestIsLocalHTTPHost(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{host: "localhost", want: true},
		{host: "localhost:8080", want: true},
		{host: "127.0.0.1:8080", want: true},
		{host: "192.168.1.20", want: true},
		{host: "10.0.0.8:8080", want: true},
		{host: "172.16.0.4", want: true},
		{host: "[::1]:8080", want: true},
		{host: "syncnest.example.com", want: false},
		{host: "203.0.113.10:8080", want: false},
	}
	for _, test := range tests {
		t.Run(test.host, func(t *testing.T) {
			if got := isLocalHTTPHost(test.host); got != test.want {
				t.Fatalf("isLocalHTTPHost(%q) = %v, want %v", test.host, got, test.want)
			}
		})
	}
}
