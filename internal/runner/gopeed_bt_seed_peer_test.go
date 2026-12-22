package runner

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TEST_CASES: GPD-T-017, GPD-T-018
func TestBTSeedingPeerVerifiesActualPayload(t *testing.T) {
	checkBTUploadedPayload(t, btFixtureNames[0], false)
	checkBTUploadedPayload(t, btFixtureNames[0], true)
}

// TEST_CASES: GPD-T-020
func TestBTRatioPeerVerifiesActualPayload(t *testing.T) {
	checkBTUploadedPayload(t, btRatioName, true)
}

func checkBTUploadedPayload(t *testing.T, name string, inbound bool) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "leech"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "release"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	source := &btFixtureSource{root: root, seeding: true}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var conn net.Conn
	if inbound {
		var receiver net.Conn
		conn, receiver = net.Pipe()
		go source.peer(ctx, receiver, name)
	} else {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go source.serve(ctx, listener)
		conn, err = net.DialTimeout("tcp", listener.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	hash := sha1.Sum(btFixtureInfo(name))
	handshake := append([]byte("\x13BitTorrent protocol"), make([]byte, 8)...)
	handshake = append(handshake, hash[:]...)
	handshake = append(handshake, bytes.Repeat([]byte{'T'}, 20)...)
	readHandshake := func() {
		t.Helper()
		response := make([]byte, 68)
		if _, err := io.ReadFull(conn, response); err != nil || !bytes.Equal(response[28:48], hash[:]) {
			t.Fatal("wrong handshake", err)
		}
	}
	if inbound {
		readHandshake()
	}
	if _, err := conn.Write(handshake); err != nil {
		t.Fatal(err)
	}
	if !inbound {
		readHandshake()
	}
	if got, err := btReadMessage(conn); err != nil || !bytes.Equal(got, []byte{5, 0}) {
		t.Fatal("receiver bitfield", got, err)
	}
	if got, err := btReadMessage(conn); err != nil || !bytes.Equal(got, []byte{2}) {
		t.Fatal("receiver interest", got, err)
	}
	send := func(kind byte, body []byte) {
		t.Helper()
		msg := make([]byte, 5)
		binary.BigEndian.PutUint32(msg[:4], uint32(len(body)+1))
		msg[4] = kind
		if _, err := conn.Write(append(msg, body...)); err != nil {
			t.Fatal(err)
		}
	}
	send(1, nil)
	request, err := btReadMessage(conn)
	if err != nil || len(request) != 13 || request[0] != 6 {
		t.Fatal("no actual request", err)
	}
	if binary.BigEndian.Uint32(request[1:5]) != 0 || binary.BigEndian.Uint32(request[5:9]) != 0 || binary.BigEndian.Uint32(request[9:]) != 16384 {
		t.Fatal("unbounded request")
	}
	send(7, append(append([]byte{}, request[1:9]...), btFixtureContent(name)[:16384]...))
	request, err = btReadMessage(conn)
	if err != nil || len(request) != 13 || binary.BigEndian.Uint32(request[5:9]) != 16384 {
		t.Fatal("received data not acknowledged", err)
	}
	send(7, append(append([]byte{}, request[1:9]...), make([]byte, 16384)...))
	if _, err = btReadMessage(conn); err == nil {
		t.Fatal("corrupt upload accepted")
	}
	log, err := os.ReadFile(filepath.Join(root, "requests.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(log, []byte(`"received-upload"`)) != 1 || !bytes.Contains(log, []byte(`"invalid-upload"`)) {
		t.Fatal("corrupt data counted as uploaded")
	}
}
