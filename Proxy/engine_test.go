package main

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
)

const testLink = "vless://12345678-abcd-4000-8000-123456789abc@node.example.org:443?security=tls&type=tcp&flow=xtls-rprx-vision&sni=example.org#Test"

func TestImport(t *testing.T) {
	expected := share(testLink)
	expected.validate()
	older := "vless://" + base64.StdEncoding.EncodeToString([]byte("auto:"+expected.ID+"@node.example.org:443")) + "?remark=Test&tls=1&xtls=2&peer=example.org"
	if r, e := parse(base64.StdEncoding.EncodeToString([]byte(older))); e != nil || len(r.Nodes) != 1 || r.Nodes[0] != expected {
		t.Fatal("legacy subscription")
	}
	if _, e := parse(strings.Replace(testLink, "#", "&fp=unsafe#", 1)); e == nil {
		t.Fatal("unsafe fingerprint")
	}
	if _, e := parse(strings.Replace(testLink, "#", "&alpn=h2%2Chttp%2F1.1#", 1)); e != nil {
		t.Fatal("ALPN")
	}
	for _, s := range []string{testLink, base64.RawURLEncoding.EncodeToString([]byte(testLink)), base64.StdEncoding.EncodeToString([]byte(testLink + "\nss://ignore")), "proxies:\n  - {name: Test, type: vless, server: node.example.org, port: 443, uuid: 12345678-abcd-4000-8000-123456789abc, tls: true, flow: xtls-rprx-vision, servername: example.org}"} {
		r, e := parse(s)
		if e != nil || len(r.Nodes) != 1 || r.Nodes[0] != expected {
			t.Fatal("import failed")
		}
	}
	for _, s := range []string{"http://127.0.0.1", strings.Replace(testLink, "node.example.org", "localhost", 1), strings.Replace(testLink, "tls&", "none&", 1), strings.Replace(testLink, "tcp", "ws", 1), strings.Replace(testLink, "#", "&allowInsecure=1#", 1), strings.Repeat("a", limit+1)} {
		if _, e := parse(s); e == nil {
			t.Fatal("unsafe input")
		}
	}
	if _, e := fetch(&http.Client{}, input{Method: "GET", URL: "https://chatgpt.com.example.org/"}); e == nil {
		t.Fatal("invalid host")
	}
}
func TestEngine(t *testing.T) {
	for _, link := range []string{testLink, strings.Replace(testLink, "tls&", "reality&pbk=9rfLYNkAwAnVDE7WZB4h3sReKqvdV4hrf0w0cGp9hWM&sid=abcd&", 1)} {
		v, e := parse(link)
		if e != nil {
			t.Fatal(e)
		}
		b, e := config(v.Nodes[0])
		if e != nil || !strings.Contains(string(b), "vision-udp443") {
			t.Fatal("flow")
		}
		i, e := getEngine(v.Nodes[0], networkRoute{})
		if e != nil {
			t.Fatal("engine", e)
		}
		data, e := startMedia(i.Instance)
		if e != nil || data["port"].(int) <= 0 {
			t.Fatal("local TURN", e)
		}
		shutdown()
	}
}
