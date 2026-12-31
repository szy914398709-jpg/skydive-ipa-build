package main

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"github.com/pion/turn/v4"
	"github.com/xtls/xray-core/core"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// No external node or OpenAI account. Route TEST-NET through a local VLESS
// Vision server whose only outbound is redirected to our own UDP echo socket.
func TestVisionMedia(t *testing.T) {
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	go func() {
		b := make([]byte, 2048)
		for {
			n, addr, e := udp.ReadFrom(b)
			if e != nil {
				return
			}
			_, _ = udp.WriteTo(b[:n], addr)
		}
	}()
	s := httptest.NewTLSServer(http.NotFoundHandler())
	pair := s.TLS.Certificates[0]
	port := s.Listener.Addr().(*net.TCPAddr).Port
	s.Close()
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	lines := func(typ string, der []byte) []string {
		return strings.Split(string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der})), "\n")
	}
	cert := obj{"certificate": lines("CERTIFICATE", pair.Certificate[0]), "key": lines("PRIVATE KEY", key)}
	user := share(testLink)
	srvJSON, _ := json.Marshal(obj{"log": obj{"loglevel": "none"}, "inbounds": []obj{{
		"listen": "127.0.0.1", "port": port, "protocol": "vless",
		"settings":       obj{"decryption": "none", "users": []obj{{"id": user.ID, "flow": user.Flow}}},
		"streamSettings": obj{"network": "tcp", "security": "tls", "tlsSettings": obj{"certificates": []obj{cert}}}}},
		"outbounds": []obj{{"protocol": "freedom", "settings": obj{"redirect": udp.LocalAddr().String(), "firewall": []obj{{"action": "allow", "network": "tcp,udp", "ip": []string{"127.0.0.1/32"}, "port": udp.LocalAddr().(*net.UDPAddr).Port}}}}}})
	srv, err := core.StartInstance("json", srvJSON)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	b, _ := config(user)
	var clientConf obj
	if err = json.Unmarshal(b, &clientConf); err != nil {
		t.Fatal(err)
	}
	out := clientConf["outbounds"].([]any)[0].(obj)
	settings := out["settings"].(obj)
	settings["address"] = "127.0.0.1"
	settings["port"] = port
	hash := sha256.Sum256(pair.Certificate[0])
	out["streamSettings"].(obj)["tlsSettings"].(obj)["pinnedPeerCertSha256"] = hex.EncodeToString(hash[:])
	b, _ = json.Marshal(clientConf)
	x, err := core.StartInstance("json", b)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	// Exercise the production HTTP client against a local TLS fixture.
	web := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "chatgpt.com" || r.Header.Get("Authorization") != "Bearer test-only" {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(201)
		w.Write([]byte("local response"))
	}))
	web.Listener.Close()
	web.Listener, err = net.Listen("tcp4", udp.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	web.StartTLS()
	defer web.Close()
	tr := proxyTransport(x)
	tr.TLSClientConfig.RootCAs = x509.NewCertPool()
	tr.TLSClientConfig.RootCAs.AddCert(web.Certificate())
	tr.TLSClientConfig.ServerName = "127.0.0.1"
	defer tr.CloseIdleConnections()
	reply, err := fetch(client(tr), input{URL: "https://chatgpt.com/test", Method: "POST", Headers: map[string]string{"Authorization": "Bearer test-only"}, Body: []byte("{}"), Timeout: 6})
	if err != nil || reply["status"] != 201 || string(reply["body"].([]byte)) != "local response" {
		t.Fatal("local HTTP fixture", err)
	}
	media, err := startMedia(x)
	if err != nil {
		t.Fatal(err)
	}
	defer stopMedia()
	addr := "127.0.0.1:" + strconv.Itoa(media["port"].(int))
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	c, err := turn.NewClient(&turn.ClientConfig{Conn: socket, TURNServerAddr: addr, STUNServerAddr: addr, Username: media["user"].(string), Password: media["password"].(string), Realm: "local.skydive"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err = c.Listen(); err != nil {
		t.Fatal(err)
	}
	conn, err := c.Allocate()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	peer := &net.UDPAddr{IP: net.IPv4(192, 0, 2, 80), Port: 443}
	for i := 0; i < 4; i++ {
		if err = conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		payload := strings.Repeat(strconv.Itoa(i), 1200)
		if _, err = conn.WriteTo([]byte(payload), peer); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 1500)
		n, source, err := conn.ReadFrom(buf)
		if err != nil {
			t.Fatal(err)
		}
		if source.String() != peer.String() || string(buf[:n]) != payload {
			t.Fatal("UDP relay mismatch")
		}
	}
}
