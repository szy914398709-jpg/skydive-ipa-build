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
	legacy := !strings.Contains(raw, "@")
	if legacy {
		value, ok := legacyEndpoint(raw)
		if !ok {
			return node{}
		}
		line = "vless://" + value + "?" + strings.ReplaceAll(tail, "&amp;", "&")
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
	if legacy {
		cleaned, ok := normalizeLegacy(q)
		if !ok {
			return node{}
		}
		q = cleaned
	}
	aliases := map[string]string{
		"publicKey": "pbk", "reality-pbk": "pbk", "reality-public-key": "pbk",
		"shortId": "sid", "shortID": "sid", "reality-sid": "sid", "reality-short-id": "sid",
		"serverName": "sni", "servername": "sni", "fingerprint": "fp", "client-fingerprint": "fp",
		"allowinsecure": "allowInsecure", "skipCertVerify": "skip-cert-verify",
	}
	for original, normalized := range aliases {
		if q.Has(original) {
			if q.Has(normalized) && q.Get(original) != q.Get(normalized) {
				return node{}
			}
			if len(q[original]) != 1 {
				return node{}
			}
			q.Set(normalized, q.Get(original))
			delete(q, original)
		}
	}
	for k, vs := range q {
		if len(vs) != 1 {
			return node{}
		}
		v := vs[0]
		switch k {
		case "udp", "udp-relay", "tfo", "fast-open", "tcp-fast-open", "group", "name", "label", "flag", "tag", "emoji", "remarkBase64":
			// Descriptive fields and optional hints, never passed to the engine.
		case "type", "network":
			if v != "" && v != "tcp" && v != "raw" {
				return node{}
			}
		case "headerType", "encryption", "obfs":
			if v != "" && v != "none" {
				return node{}
			}
		case "allowInsecure", "insecure", "skip-cert-verify":
			if v != "" && v != "0" && !strings.EqualFold(v, "false") {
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
	if key != "" {
		key = strings.TrimRight(strings.NewReplacer("+", "-", " ", "-", "/", "_").Replace(key), "=")
	}
	mode, flow := q.Get("security"), q.Get("flow")
	if mode == "" && (q.Get("tls") != "" || key != "") {
		mode = "tls"
		if key != "" {
			mode = "reality"
		}
	}
	if q.Get("xtls") == "2" {
		flow = "xtls-rprx-vision"
	}
	if flow == "none" {
		flow = ""
	}
	if mode == "reality" && q.Get("alpn") == "h2,http/1.1" {
		q.Del("alpn")
	}
	return node{Name: first(u.Fragment, q.Get("remark"), q.Get("remarks")), Host: u.Hostname(), Port: port, ID: canonicalID(u.User.Username()), Security: mode, Flow: flow, SNI: first(q.Get("sni"), q.Get("peer")), FP: q.Get("fp"), Key: key, SID: first(q.Get("sid"), q.Get("short-id")), ALPN: q.Get("alpn")}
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
	s = clean(s)
	if s == "" {
		return out, importIssue("订阅响应为空，请检查地址或套餐状态。")
	}
	for j := 0; j < 2 && !strings.Contains(s, ":"); j++ {
		next := clean(decode(s))
		if next == "" {
			break
		}
		s = next
	}
	if strings.HasPrefix(s, "<") {
		return out, importIssue("收到的是网页。请复制订阅直链，或更换订阅格式。")
	}
	count := 0
	var lastProblem importIssue
	add := func(n node) {
		if !n.validate() || seen[n] || len(out.Nodes) >= 256 {
			out.Skipped++
			return
		}
		seen[n] = true
		out.Nodes = append(out.Nodes, n)
	}
	if strings.Contains(s, "proxies:") || strings.HasPrefix(s, "{") {
		type proxy struct {
			ALPN                                                                 []string
			Name, Type, Server, UUID, Servername, SNI, Flow, Network, Encryption string
			Port                                                                 string
			TLS                                                                  bool
			FP                                                                   string `yaml:"client-fingerprint"`
			Skip                                                                 bool   `yaml:"skip-cert-verify"`
			Reality                                                              struct {
				Key string `yaml:"public-key"`
				SID string `yaml:"short-id"`
			} `yaml:"reality-opts"`
		}
		var y struct{ Proxies []yaml.Node }
		if yaml.Unmarshal([]byte(s), &y) != nil {
			return out, importIssue("无法解析 Clash 配置。请切换到 V2Ray 格式。")
		}
		for _, raw := range y.Proxies {
			var p proxy
			if raw.Decode(&p) != nil {
				out.Skipped++
				continue
			}
			if p.Type == "vless" {
				count++
			}
			port, _ := strconv.Atoi(p.Port)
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
			add(node{p.Name, p.Server, p.UUID, p.Servername, mode, p.Flow, p.FP, p.Reality.Key, p.Reality.SID, strings.Join(p.ALPN, ","), port})
		}
	} else {
		for _, l := range strings.FieldsFunc(s, func(r rune) bool { return r == '\r' || r == '\n' }) {
			l = clean(l)
			if strings.HasPrefix(strings.ToLower(l), "vless://") {
				count++
				l = "vless://" + l[8:]
			}
			if l != "" && !strings.HasPrefix(l, "#") {
				n := share(l)
				if strings.HasPrefix(l, "vless://") && !n.validate() {
					lastProblem = linkProblem(l, n)
				}
				add(n)
			}
		}
	}
	if len(out.Nodes) == 0 {
		if count > 0 {
			if count == 1 && lastProblem != "" {
				return out, lastProblem
			}
			return out, importIssue("识别到 " + strconv.Itoa(count) + " 个 VLESS 节点，均未通过格式或安全检查。请尝试 Clash 格式或单条 TCP + TLS / REALITY 链接。")
		}
		return out, importIssue("未识别到 VLESS 节点。请尝试其他订阅格式，或复制单个节点的分享链接。")
	}
	return out, nil
}

type obj = map[string]any

func config(n node) ([]byte, error) { return routedConfig(n, networkRoute{}) }
func routedConfig(n node, route networkRoute) ([]byte, error) {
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
	if name := route.Interface; name != "" {
		if len(name) > 15 {
			return nil, invalid
		}
		for _, r := range name {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
				return nil, invalid
			}
		}
		stream["sockopt"] = obj{"interface": name}
	}
	flow := n.Flow
	if flow == "xtls-rprx-vision" {
		flow += "-udp443"
	}
	settings := obj{"address": n.Host, "port": n.Port, "id": n.ID, "flow": flow, "encryption": "none"}
	return json.Marshal(obj{"log": obj{"loglevel": "none", "access": "none", "error": "none"}, "outbounds": []obj{{"protocol": "vless", "settings": settings, "streamSettings": stream}}})
}
