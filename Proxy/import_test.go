package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func bridgeImport(t *testing.T, s string) (result, string) {
	t.Helper()
	cmd, _ := json.Marshal(obj{"op": "import", "text": s, "format": "rocket"})
	output := handle(cmd)
	if output == "" {
		t.Fatal("empty bridge reply")
	}
	var b struct {
		Nodes   []node
		Skipped int
		Issue   string
	}
	if json.Unmarshal([]byte(output), &b) != nil {
		t.Fatal("bridge returned invalid JSON")
	}
	if b.Issue != "" && (strings.Contains(output, "private-test") || strings.Contains(output, "example.org") || strings.Contains(output, "12345678-")) {
		t.Fatal("sensitive data in error")
	}
	return result{b.Nodes, b.Skipped}, b.Issue
}
func TestMobileImport(t *testing.T) {
	for _, s := range []string{
		testLink, strings.Replace(testLink, "#", "&udp=1&tfo=1&group=Demo#", 1),
		"VLESS://" + strings.TrimPrefix(testLink, "vless://"),
		"proxies:\n - {type: ss,port: bad,alpn: bad}\n - {type: vless,name: Test,server: node.example.org, port: '443',uuid: 12345678-abcd-4000-8000-123456789abc,tls: true,servername: example.org,network: tcp}",
		base64.RawURLEncoding.EncodeToString([]byte("\ufeff" + testLink + "\r" + testLink)),
		strings.Replace(testLink, "tls&", "reality&publicKey=9rfLYNkAwAnVDE7WZB4h3sReKqvdV4hrf0w0cGp9hWM&shortId=abcd&", 1),
	} {
		b, err := bridgeImport(t, s)
		if err != "" || len(b.Nodes) != 1 || b.Nodes[0].Name != "Test" {
			t.Fatal("unexpected import status", err)
		}
	}
	for _, s := range []string{"http://example.org/private-test", "https://127.0.0.1/private-test", "sub://invalid", "<html>private-test</html>", "vmess://private-test", strings.Replace(testLink, "#", "&allowInsecure=1#", 1), strings.Replace(testLink, "tcp", "ws", 1)} {
		b, issue := bridgeImport(t, s)
		if issue == "" || len(b.Nodes) > 0 {
			t.Fatal("rejected input did not report an error")
		}
	}
}
func TestLinks(t *testing.T) {
	const addr = "https://example.org/sub?token=private-test"
	for _, wrapper := range []string{"sub://", "shadowrocket://add/sub/", "shadowrocket://add/sub://"} {
		v, e := unwrap(wrapper + base64.RawURLEncoding.EncodeToString([]byte(addr)) + "#title")
		if v != addr || e != nil {
			t.Fatal("wrapper")
		}
	}
}
func TestSubscriptionDownload(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/ok", 302)
		case "/loop":
			http.Redirect(w, r, "/loop", 302)
		case "/cross":
			http.Redirect(w, r, "https://elsewhere.example.org/private-test", 302)
		case "/login":
			w.WriteHeader(403)
		case "/big":
			fmt.Fprint(w, strings.Repeat("a", limit+1))
		case "/ok":
			if r.Referer() != "" || !strings.Contains(r.UserAgent(), "Shadowrocket") {
				t.Error("invalid headers")
			}
			fmt.Fprint(w, testLink)
		}
	}))
	defer ts.Close()
	c := ts.Client()
	c.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, ts.Listener.Addr().String())
	}
	c.CheckRedirect = feedRedirect
	for _, path := range []string{"/same", "/ok", "/loop", "/cross", "/login", "/big"} {
		body, e := download(c, "https://example.com"+path+"?private-test", "rocket")
		if path == "/same" || path == "/ok" {
			if e != nil || body != testLink {
				t.Fatal("expected subscription", path, e)
			}
			continue
		}
		if e == nil || strings.Contains(safeIssue(e), "private-test") {
			t.Fatal("unsafe error")
		}
		if path == "/login" && !strings.Contains(safeIssue(e), "403") {
			t.Fatal("lost status")
		}
	}
	from, _ := url.Parse("https://demo.example.org/a")
	to, _ := url.Parse("http://demo.example.org/b")
	if feedRedirect(&http.Request{URL: to}, []*http.Request{{URL: from}}) == nil {
		t.Fatal("insecure redirect")
	}
}
