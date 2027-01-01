package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/pion/logging"
	"github.com/pion/turn/v4"
	xnet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/core"
)

// A path generation and optional NWInterface name, supplied by iOS only.
// The subscription format has no way to select a host network interface.
type networkRoute struct {
	Interface  string
	Generation uint64
}
type input struct {
	Route                                networkRoute
	Op, Text, Method, URL, Token, Format string
	Node                                 node
	Body                                 []byte
	Headers                              map[string]string
	Timeout                              int
}
type engine struct {
	*core.Instance
	node   node
	route  networkRoute
	client *http.Client
}

var state struct {
	sync.Mutex
	active *engine
	media  *turn.Server
	token  string
	cancel context.CancelFunc
}

func stopMedia() {
	if state.media != nil {
		state.cancel()
		state.media.Close()
		state.media = nil
		state.token = ""
	}
}
func shutdown() {
	stopMedia()
	if e := state.active; e != nil {
		e.client.CloseIdleConnections()
		e.Instance.Close()
		state.active = nil
	}
}
func transport() *http.Transport {
	return &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 12 * time.Second, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 1 << 17, MaxIdleConns: 4}
}
func client(t *http.Transport) *http.Client {
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func targetOK(host string) bool {
	switch host {
	case "chatgpt.com", "api.openai.com", "auth.openai.com":
		return true
	}
	return false
}
func getEngine(n node, route networkRoute) (*engine, error) {
	if state.active != nil && state.active.node == n && state.active.route == route {
		return state.active, nil
	}
	if state.media != nil {
		return nil, invalid
	}
	shutdown()
	conf, err := routedConfig(n, route)
	if err != nil {
		return nil, invalid
	}
	x, err := core.StartInstance("json", conf)
	if err != nil {
		return nil, invalid
	}
	state.active = &engine{x, n, route, client(proxyTransport(x))}
	return state.active, nil
}
func proxyTransport(x *core.Instance) *http.Transport {
	t := transport()
	// Keep resumption tickets in this engine only, scoped to node and path.
	t.TLSClientConfig.ClientSessionCache = tls.NewLRUClientSessionCache(4)
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		h, p, err := net.SplitHostPort(addr)
		if err != nil || p != "443" || !targetOK(h) {
			return nil, invalid
		}
		return core.Dial(ctx, x, xnet.TCPDestination(xnet.ParseAddress(h), 443))
	}
	return t
}
func readBody(res *http.Response) ([]byte, error) {
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(b) > limit {
		return nil, invalid
	}
	return b, nil
}
func fetch(c *http.Client, i input) (obj, error) {
	u, e := url.Parse(i.URL)
	if e != nil || u.Scheme != "https" || u.User != nil || !targetOK(u.Host) || i.Method != "GET" && i.Method != "POST" {
		return nil, invalid
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(max(3, min(i.Timeout, 30)))*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, i.Method, i.URL, bytes.NewReader(i.Body))
	if e != nil {
		return nil, e
	}
	for k, v := range i.Headers {
		req.Header.Set(k, v)
	}
	res, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	b, e := readBody(res)
	if e != nil {
		return nil, e
	}
	return obj{"status": res.StatusCode, "body": b}, nil
}

// ICE-lite peers reply to the source of the connectivity check. The relay
// candidate is a placeholder, never a public IP address of this device.
type relay struct {
	ctx context.Context
	x   *core.Instance
}

func (r relay) Validate() error                                      { return nil }
func (r relay) AllocateConn(string, int) (net.Conn, net.Addr, error) { return nil, nil, invalid }
func (r relay) AllocatePacketConn(network string, port int) (net.PacketConn, net.Addr, error) {
	if network != "udp4" && network != "udp" || port != 0 {
		return nil, nil, invalid
	}
	pc, err := core.DialUDP(r.ctx, r.x)
	if err != nil {
		return nil, nil, err
	}
	var raw [2]byte
	rand.Read(raw[:])
	return pc, &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 49152 + int(raw[0]&63)*256 + int(raw[1])}, nil
}
func secret() string { var b [20]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func startMedia(x *core.Instance) (obj, error) {
	stopMedia()
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	user, pass := secret(), secret()
	ctx, cancel := context.WithCancel(context.Background())
	logger := logging.NewDefaultLoggerFactory()
	logger.DefaultLogLevel = logging.LogLevelDisabled
	srv, e := turn.NewServer(turn.ServerConfig{Realm: "local.skydive", LoggerFactory: logger,
		AuthHandler: func(name, realm string, src net.Addr) ([]byte, bool) {
			if name != user || realm != "local.skydive" {
				return nil, false
			}
			return turn.GenerateAuthKey(user, realm, pass), true
		},
		PacketConnConfigs: []turn.PacketConnConfig{{PacketConn: socket, RelayAddressGenerator: relay{ctx, x},
			PermissionHandler: func(_ net.Addr, ip net.IP) bool { return publicIP(ip) }}}})
	if e != nil {
		cancel()
		socket.Close()
		return nil, e
	}
	state.cancel = cancel
	state.token = user
	state.media = srv
	return obj{"port": socket.LocalAddr().(*net.UDPAddr).Port, "user": user, "password": pass}, nil
}
func execute(i input) (any, error) {
	if i.Op == "import" {
		return subscription(i.Text, i.Format)
	}
	state.Lock()
	switch i.Op {
	case "reset":
		shutdown()
		state.Unlock()
		return obj{}, nil
	case "close":
		if i.Token == state.token {
			stopMedia()
		}
		state.Unlock()
		return obj{}, nil
	case "http", "turn":
	default:
		state.Unlock()
		return nil, invalid
	}
	e, err := getEngine(i.Node, i.Route)
	if err != nil {
		state.Unlock()
		return nil, err
	}
	if i.Op == "turn" {
		defer state.Unlock()
		return startMedia(e.Instance)
	}
	state.Unlock()
	return fetch(e.client, i)
}
func handle(raw []byte) (response string) {
	defer func() {
		if recover() != nil {
			response = ""
		}
	}()
	var i input
	if len(raw) > 12<<20 || json.Unmarshal(raw, &i) != nil {
		return ""
	}
	v, e := execute(i)
	if e != nil && i.Op == "import" {
		v = obj{"Issue": safeIssue(e)}
	} else if e != nil {
		return ""
	}
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	return string(b)
}
func main() {}
