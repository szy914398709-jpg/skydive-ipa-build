package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestRocketExport(t *testing.T) {
	endpoint := "none:12345678-abcd-4000-8000-123456789abc@node.example.org:443"
	link := "vless://" + base64.RawURLEncoding.EncodeToString([]byte(endpoint)) + "?remarks=Test&xtls=2&peer=example.org&tls=1&obfs=none&alterId=0&udp=1&mux=0&allowInsecure=1"
	for _, s := range []string{link, base64.StdEncoding.EncodeToString([]byte(link)), strings.ReplaceAll(link, "&", "&amp;"), strings.Replace(link, "none:", "auto:", 1)} {
		b, e := bridgeImport(t, s)
		if e != "" || len(b.Nodes) != 1 {
			t.Fatal("compatibility", e)
		}
		n := b.Nodes[0]
		if n.Flow != "xtls-rprx-vision" || n.SNI != "example.org" || n.Security != "tls" || n.Name != "Test" {
			t.Fatal("legacy mapping")
		}
		conf, err := config(n)
		if err != nil || strings.Contains(strings.ToLower(string(conf)), "insecure") {
			t.Fatal("TLS validation")
		}
	}
	for _, bad := range []string{link + "&pinSHA256=private-test", link + "&plugin=private-test", strings.Replace(link, "obfs=none", "obfs=websocket", 1), strings.Replace(link, "tls=1", "tls=0", 1)} {
		if _, e := parse(bad); e == nil {
			t.Fatal("rejected format accepted")
		}
	}
}
