package preview

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalOnly(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := localOnly(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 3000}, ok)
	for host, want := range map[string]int{
		"127.0.0.1:3000": 200, "localhost:3000": 200, "LOCALHOST": 200, "[::1]:3000": 200,
		"evil.example:3000": 403, "192.168.1.5:3000": 403,
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("Host %s: got %d, want %d", host, w.Code, want)
		}
	}
	// Listening for every computer, by request: any name is fine.
	open := localOnly(&net.TCPAddr{IP: net.IPv4zero, Port: 3000}, ok)
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "192.168.1.5:3000"
	w := httptest.NewRecorder()
	open.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Errorf("open server: got %d", w.Code)
	}
}
