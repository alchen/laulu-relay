package main

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"os"
	"regexp"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const maxFrame = 16 << 10

var routeID = regexp.MustCompile(`^[a-f0-9]{32}$`)

type waitingHost struct {
	phone chan *websocket.Conn
	done  chan struct{}
}
type relay struct {
	token   string
	slots   chan struct{}
	mu      sync.Mutex
	waiting map[string]*waitingHost
}

func (r *relay) connect(w http.ResponseWriter, req *http.Request) {
	room, role := req.PathValue("room"), req.PathValue("role")
	if !routeID.MatchString(room) || (role != "host" && role != "phone") {
		http.NotFound(w, req)
		return
	}
	if role == "host" && subtle.ConstantTimeCompare([]byte(req.Header.Get("Authorization")), []byte("Bearer "+r.token)) != 1 {
		http.Error(w, "Registration required", http.StatusUnauthorized)
		return
	}
	select {
	case r.slots <- struct{}{}:
	default:
		http.Error(w, "Relay busy", 503)
		return
	}
	defer func() { <-r.slots }()
	// These routes have no cookies or ambient browser authority. The relay
	// makes no trust decision about phones; the host authenticates them.
	upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second, CheckOrigin: func(*http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(maxFrame)
	if role == "phone" {
		r.mu.Lock()
		host := r.waiting[room]
		if host != nil {
			delete(r.waiting, room)
			host.phone <- conn
		}
		r.mu.Unlock()
		if host == nil {
			closeWith(conn, 4004, "No waiting host")
			return
		}
		// Keep this upgraded connection and its capacity slot until forwarding ends.
		<-host.done
		return
	}
	host := &waitingHost{phone: make(chan *websocket.Conn, 1), done: make(chan struct{})}
	r.mu.Lock()
	if r.waiting[room] != nil {
		r.mu.Unlock()
		closeWith(conn, 4009, "Host already waiting")
		return
	}
	r.waiting[room] = host
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.waiting[room] == host {
			delete(r.waiting, room)
		}
		r.mu.Unlock()
	}()
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	var phone *websocket.Conn
	select {
	case phone = <-host.phone:
	case <-timer.C:
		r.mu.Lock()
		if r.waiting[room] == host {
			delete(r.waiting, room)
			r.mu.Unlock()
			return
		}
		// The phone claimed the room concurrently with the timeout.
		r.mu.Unlock()
		phone = <-host.phone
	}
	defer close(host.done)
	defer phone.Close()
	if write(conn, websocket.TextMessage, []byte("ready")) != nil || write(phone, websocket.TextMessage, []byte("ready")) != nil {
		return
	}
	forward(conn, phone)
}

func closeWith(conn *websocket.Conn, code int, message string) {
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, message), time.Now().Add(time.Second))
}

func write(conn *websocket.Conn, kind int, frame []byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	return conn.WriteMessage(kind, frame)
}

func forward(a, b *websocket.Conn) {
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, pair := range [][2]*websocket.Conn{{a, b}, {b, a}} {
		wg.Go(func() {
			for {
				if pair[0].SetReadDeadline(time.Now().Add(45*time.Second)) != nil {
					break
				}
				kind, frame, err := pair[0].ReadMessage()
				if err != nil || kind != websocket.BinaryMessage || write(pair[1], kind, frame) != nil {
					break
				}
			}
			_ = pair[0].Close()
			_ = pair[1].Close()
		})
	}
	go func() {
		select {
		case <-stop:
		case <-time.After(6 * time.Hour):
			_ = a.Close()
			_ = b.Close()
		}
	}()
	wg.Wait()
	close(stop)
}

func main() {
	token := os.Getenv("RELAY_REGISTRATION_TOKEN")
	if len(token) < 32 {
		log.Fatal("Set RELAY_REGISTRATION_TOKEN to a random secret of at least 32 characters")
	}
	addr := os.Getenv("RELAY_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	r := &relay{token: token, slots: make(chan struct{}, 128), waiting: make(map[string]*waitingHost)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/{role}/{room}", r.connect)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192}
	log.Print("Relay listening on ", addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
