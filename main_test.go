package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRendezvous(t *testing.T) {
	const room = "0123456789abcdef0123456789abcdef"
	r := &relay{token: strings.Repeat("x", 32), slots: make(chan struct{}, 8), waiting: make(map[string]*waitingHost)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/{role}/{room}", r.connect)
	server := httptest.NewServer(mux)
	defer server.Close()
	dial := func(role, token string) (*websocket.Conn, int, error) {
		header := make(http.Header)
		if token != "" {
			header.Set("Authorization", "Bearer "+token)
		}
		conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/v1/"+role+"/"+room, header)
		if resp != nil {
			defer resp.Body.Close()
			return conn, resp.StatusCode, err
		}
		return conn, 0, err
	}
	if conn, status, _ := dial("host", ""); status != 401 {
		if conn != nil {
			conn.Close()
		}
		t.Fatalf("unregistered host: HTTP %d", status)
	}
	offline, _, err := dial("phone", "")
	if err != nil {
		t.Fatal(err)
	}
	offline.SetReadDeadline(time.Now().Add(time.Second))
	_, _, err = offline.ReadMessage()
	offline.Close()
	if !websocket.IsCloseError(err, 4004) {
		t.Fatalf("waiting host absent: %v", err)
	}
	mac, _, err := dial("host", r.token)
	if err != nil {
		t.Fatal(err)
	}
	defer mac.Close()
	deadline := time.Now().Add(time.Second)
	for {
		r.mu.Lock()
		waiting := r.waiting[room] != nil
		r.mu.Unlock()
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("host never registered")
		}
		time.Sleep(time.Millisecond)
	}
	phone, _, err := dial("phone", "")
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	for _, c := range []*websocket.Conn{mac, phone} {
		c.SetReadDeadline(time.Now().Add(time.Second))
		kind, data, err := c.ReadMessage()
		if err != nil || kind != websocket.TextMessage || string(data) != "ready" {
			t.Fatalf("bad rendezvous: %d %q %v", kind, data, err)
		}
	}
	for _, pair := range [][2]*websocket.Conn{{mac, phone}, {phone, mac}} {
		if err := pair[0].WriteMessage(websocket.BinaryMessage, []byte{0, 127, 255}); err != nil {
			t.Fatal(err)
		}
		kind, b, err := pair[1].ReadMessage()
		if err != nil || kind != websocket.BinaryMessage || string(b) != string([]byte{0, 127, 255}) {
			t.Fatalf("bad forwarded frame: %d %v %v", kind, b, err)
		}
	}
	if err := phone.WriteMessage(websocket.BinaryMessage, make([]byte, maxFrame+1)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := mac.ReadMessage(); !websocket.IsUnexpectedCloseError(err) {
		t.Fatalf("oversize frame did not end rendezvous: %v", err)
	}
}
