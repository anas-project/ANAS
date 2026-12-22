package control

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/userinstance/gateway"
	"golang.org/x/net/websocket"
)

// UINST-R-026: hold both streams open on the same instance until revocation.
func TestRevokeClosesStreams(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "uinst-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := dir + "/backend"
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	closed := make(chan string, 2)
	mux.Handle("/ws", websocket.Handler(func(c *websocket.Conn) {
		defer func() { closed <- "ws" }()
		c.SetDeadline(time.Now().Add(10 * time.Second))
		var message string
		if websocket.Message.Receive(c, &message) == nil {
			websocket.Message.Send(c, message)
			websocket.Message.Receive(c, &message)
		}
	}))
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: ready\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		closed <- "events"
	})
	backend := &http.Server{Handler: mux}
	go backend.Serve(listener)
	defer backend.Close()
	l := lifecycle(t, settings(t), fakeInstances(), admitted)
	proxy := gateway.NewProxy(gateway.Backend{Socket: socket, Host: "app.invalid"})
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lease, err := l.Acquire(r.Context(), a)
		if err != nil {
			http.Error(w, "denied", 403)
			return
		}
		defer lease.Close()
		proxy.ServeHTTP(w, r.WithContext(lease.Context()))
	}))
	defer front.Close()
	client := front.Client()
	client.Timeout = 8 * time.Second
	resp, err := client.Get(front.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data := make([]byte, len("data: ready\n\n"))
	if _, err := io.ReadFull(resp.Body, data); err != nil || string(data) != "data: ready\n\n" {
		t.Fatalf("SSE %q: %v", data, err)
	}
	ws, err := websocket.Dial("ws"+strings.TrimPrefix(front.URL, "http")+"/ws", "", front.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	ws.SetDeadline(time.Now().Add(6 * time.Second))
	if err := websocket.Message.Send(ws, "hello"); err != nil {
		t.Fatal(err)
	}
	var message string
	if err := websocket.Message.Receive(ws, &message); err != nil || message != "hello" {
		t.Fatalf("WebSocket %q: %v", message, err)
	}
	if err := l.Revoke(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	timeout := time.After(3 * time.Second)
	for range 2 {
		select {
		case <-closed:
		case <-timeout:
			t.Fatal("backend stream still open after revoke")
		}
	}
	if err := websocket.Message.Receive(ws, &message); err == nil || os.IsTimeout(err) {
		t.Fatalf("WebSocket close: %v", err)
	}
	if _, err := resp.Body.Read(data); err == nil || os.IsTimeout(err) {
		t.Fatalf("SSE close: %v", err)
	}
}
