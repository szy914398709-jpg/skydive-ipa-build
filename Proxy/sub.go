package main

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

const limit = 2 << 20

var invalid = errors.New("unsupported")
var uuid = regexp.MustCompile("(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
var dnsName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$")

type node struct {
	Name, Host, ID, SNI, Security, Flow, FP, Key, SID string
	ALPN                                              string
	Port                                              int
}
type result struct {
	Nodes   []node
	Skipped int
}

func publicIP(ip net.IP) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast()
}
func validHost(s string) bool {
	if ip := net.ParseIP(s); ip != nil {
		return publicIP(ip)
	}
	return dnsName.MatchString(s) && strings.Contains(s, ".") && !strings.HasSuffix(strings.ToLower(s), ".local")
}
func (n *node) validate() bool {
	if n.SNI == "" {
		n.SNI = n.Host
	}
	if n.Name == "" {
		n.Name = n.Host
	}
	if n.FP == "" {
		n.FP = "chrome"
	}
	if strings.EqualFold(n.FP, "unsafe") {
		return false
	}
	if n.ALPN != "" {
		if n.Security != "tls" || len(n.ALPN) > 32 {
			return false
		}
		for _, v := range strings.Split(n.ALPN, ",") {
			if v != "h2" && v != "http/1.1" {
				return false
			}
		}
	}
	if !validHost(n.Host) || !validHost(n.SNI) || n.Port < 1 || n.Port > 65535 || !uuid.MatchString(n.ID) || len(n.Name) > 256 || len(n.FP) > 24 {
		return false
	}
	switch n.Flow {
	case "", "xtls-rprx-vision", "xtls-rprx-vision-udp443":
	default:
		return false
	}
	if n.Security == "tls" {
		return n.Key == "" && n.SID == ""
	}
	if n.Security != "reality" || len(n.SID) > 16 {
		return false
	}
	key, e := base64.RawURLEncoding.DecodeString(n.Key)
	_, err := hex.DecodeString(n.SID)
	return e == nil && len(key) == 32 && err == nil
}
func share(line string) node {
	if len(line) > 8192 || !strings.HasPrefix(line, "vless://") {
		return node{}
	}
	// Older Shadowrocket feeds encode each endpoint as well as the feed.
	raw, tail, _ := strings.Cut(strings.TrimPrefix(line, "vless://"), "?")
	if !strings.Contains(raw, "@") {
		value := decode(raw)
		if !strings.HasPrefix(value, "auto:") {
			return node{}
		}
		value = strings.TrimPrefix(value, "auto:")
		if strings.ContainsAny(value, "?#") {
			return node{}
		}
		line = "vless://" + value + "?" + tail
	}
	u, e := url.Parse(line)
	if e != nil || u.Scheme != "vless" || u.User == nil || u.Path != "" && u.Path != "/" {
		return node{}
	}
	if _, has := u.User.Password(); has {
		return node{}
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return node{}
	}
	for k, vs := range q {
		if len(vs) != 1 {
			return node{}
		}
		v := vs[0]
		switch k {
		case "type", "network":
			if v != "" && v != "tcp" && v != "raw" {
				return node{}
			}
		case "headerType", "encryption", "obfs":
			if v != "" && v != "none" {
				return node{}
			}
		case "allowInsecure", "insecure", "skip-cert-verify":
			if v != "" && v != "0" && v != "false" {
				return node{}
			}
		case "spx", "path":
			if v != "" && v != "/" {
				return node{}
			}
		case "tls":
			if v != "1" && v != "true" {
				return node{}
			}
		case "xtls":
			if v != "2" && v != "0" {
				return node{}
			}
		case "packetEncoding", "packet-encoding":
			if v != "" && v != "xudp" {
				return node{}
			}
		case "sni", "security", "flow", "fp", "pbk", "sid", "remarks", "remark", "peer", "alpn", "public-key", "short-id":
		default:
			if v != "" {
				return node{}
			}
		}
	}
	port, _ := strconv.Atoi(u.Port())
	first := func(parts ...string) string {
		for _, v := range parts {
			if v != "" {
				return v
			}
		}
		return ""
	}
	key := first(q.Get("pbk"), q.Get("public-key"))
	mode, flow := q.Get("security"), q.Get("flow")
	if mode == "" && q.Get("tls") != "" {
		mode = "tls"
		if key != "" {
			mode = "reality"
		}
	}
	if q.Get("xtls") == "2" {
		flow = "xtls-rprx-vision"
	}
	return node{Name: first(u.Fragment, q.Get("remark"), q.Get("remarks")), Host: u.Hostname(), Port: port, ID: u.User.Username(), Security: mode, Flow: flow, SNI: first(q.Get("sni"), q.Get("peer")), FP: q.Get("fp"), Key: key, SID: first(q.Get("sid"), q.Get("short-id")), ALPN: q.Get("alpn")}
}
func decode(s string) string {
	s = strings.TrimRight(strings.Join(strings.Fields(s), ""), "=")
	for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, e := enc.DecodeString(s); e == nil {
			return string(b)
		}
	}
	return ""
}
func parse(s string) (result, error) {
	var out result
	seen := map[node]bool{}
	if len(s) > limit {
		return out, invalid
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
	if !strings.Contains(s, ":") {
		s = decode(s)
	}
	add := func(n node) {
		if !n.validate() || seen[n] || len(out.Nodes) >= 256 {
			out.Skipped++
			return
		}
		seen[n] = true
		out.Nodes = append(out.Nodes, n)
	}
	if strings.Contains(s, "proxies:") || strings.HasPrefix(s, "{") {
		var y struct {
			Proxies []struct {
				ALPN                                                                 []string
				Name, Type, Server, UUID, Servername, SNI, Flow, Network, Encryption string
				Port                                                                 int
				TLS                                                                  bool
				FP                                                                   string `yaml:"client-fingerprint"`
				Skip                                                                 bool   `yaml:"skip-cert-verify"`
				Reality                                                              struct {
					Key string `yaml:"public-key"`
					SID string `yaml:"short-id"`
				} `yaml:"reality-opts"`
			}
		}
		if yaml.Unmarshal([]byte(s), &y) != nil {
			return out, invalid
		}
		for _, p := range y.Proxies {
			if p.Type != "vless" || !p.TLS || p.Skip || p.Network != "" && p.Network != "tcp" && p.Network != "raw" || p.Encryption != "" && p.Encryption != "none" {
				out.Skipped++
				continue
			}
			if p.Servername == "" {
				p.Servername = p.SNI
			}
			mode := "tls"
			if p.Reality.Key != "" {
				mode = "reality"
			}
			add(node{p.Name, p.Server, p.UUID, p.Servername, mode, p.Flow, p.FP, p.Reality.Key, p.Reality.SID, strings.Join(p.ALPN, ","), p.Port})
		}
	} else {
		for _, l := range strings.Split(s, "\n") {
			l = strings.TrimSpace(l)
			if l != "" && !strings.HasPrefix(l, "#") {
				add(share(l))
			}
		}
	}
	if len(out.Nodes) == 0 {
		return out, invalid
	}
	return out, nil
}

type obj = map[string]any

func config(n node) ([]byte, error) {
	if !n.validate() {
		return nil, invalid
	}
	security := obj{"serverName": n.SNI, "fingerprint": n.FP}
	if n.ALPN != "" {
		security["alpn"] = strings.Split(n.ALPN, ",")
	}
	if n.Security == "reality" {
		security["password"] = n.Key
		security["shortId"] = n.SID
	}
	stream := obj{"network": "tcp", "security": n.Security, n.Security + "Settings": security}
	flow := n.Flow
	if flow == "xtls-rprx-vision" {
		flow += "-udp443"
	}
	settings := obj{"address": n.Host, "port": n.Port, "id": n.ID, "flow": flow, "encryption": "none"}
	return json.Marshal(obj{"log": obj{"loglevel": "none", "access": "none", "error": "none"}, "outbounds": []obj{{"protocol": "vless", "settings": settings, "streamSettings": stream}}})
}
