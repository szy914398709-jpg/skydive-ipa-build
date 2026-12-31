package main

import (
	"net"
	"net/url"
	"strings"
)

// Shadowrocket exports may wrap the endpoint independently of the feed.
// Parse only data fields. Do not feed URL parameters to an engine config.
func legacyEndpoint(raw string) (string, bool) {
	raw, e := url.PathUnescape(raw)
	if e != nil {
		return "", false
	}
	s := clean(decode(raw))
	if !strings.Contains(s, "@") {
		s, _ = url.PathUnescape(s)
	}
	if !strings.Contains(s, "@") {
		s = clean(decode(s))
	}
	user, server, ok := strings.Cut(s, "@")
	if !ok || strings.ContainsAny(server, "@?#\\\r\n") {
		return "", false
	}
	if prefix, id, found := strings.Cut(user, ":"); found {
		switch strings.ToLower(prefix) {
		case "auto", "none", "vless", "zero", "uuid":
			user = id
		default:
			return "", false
		}
	}
	user, _ = url.PathUnescape(user)
	user = canonicalID(user)
	if !uuid.MatchString(user) {
		return "", false
	}
	server = strings.TrimSuffix(server, "/")
	if !strings.HasPrefix(server, "[") && strings.Count(server, ":") > 1 {
		i := strings.LastIndex(server, ":")
		server = net.JoinHostPort(server[:i], server[i+1:])
	}
	return user + "@" + server, true
}
func canonicalID(user string) string {
	if len(user) == 32 {
		return user[:8] + "-" + user[8:12] + "-" + user[12:16] + "-" + user[16:20] + "-" + user[20:]
	}
	return user
}

// Use only fixed strings for diagnostics, never query names or values.
func linkProblem(line string, n node) importIssue {
	raw, tail, _ := strings.Cut(strings.TrimPrefix(line, "vless://"), "?")
	if !strings.Contains(raw, "@") {
		if _, ok := legacyEndpoint(raw); !ok {
			return "无法解码旧式节点地址或用户标识。请尝试用 Clash Meta 格式导入订阅。"
		}
	}
	query, _, _ := strings.Cut(tail, "#")
	q, err := url.ParseQuery(query)
	if err != nil {
		return "链接参数不完整，请重新复制。"
	}
	for _, k := range []string{"network", "type", "obfs"} {
		switch strings.ToLower(q.Get(k)) {
		case "", "tcp", "raw", "none", "0":
		default:
			return "节点不是支持的 TCP 传输，请选择 TCP + TLS 或 REALITY 节点。"
		}
	}
	if n.ID == "" {
		return "节点参数冲突、含不支持的选项或证书要求。请改用 Clash Meta 格式。"
	}
	if !uuid.MatchString(n.ID) {
		return "节点用户标识不是标准 UUID。"
	}
	if !validHost(n.Host) || !validHost(n.SNI) || n.Port < 1 || n.Port > 65535 {
		return "节点地址、端口或 TLS 服务器名称无效。"
	}
	if n.Security == "reality" {
		return "请检查 REALITY 公钥、短 ID 和 TLS 参数是否兼容。"
	}
	if n.Security != "tls" {
		return "节点缺少支持的 TLS 或 REALITY 安全参数。"
	}
	return "节点的 Vision、指纹或 ALPN 参数不兼容。请尝试其他节点。"
}
func normalizeLegacy(src url.Values) (url.Values, bool) {
	q := make(url.Values)
	for key, values := range src {
		if len(values) != 1 {
			return nil, false
		}
		v := strings.TrimSpace(values[0])
		if v == "" {
			continue
		}
		switch strings.ToLower(key) {
		case "tls", "xtls", "sni", "peer", "flow", "remark", "remarks", "security", "network", "pbk", "sid", "fp", "name":
			key = strings.ToLower(key)
		case "tls-host", "tlsservername", "servername", "server-name":
			key = "sni"
		case "short-id", "shortid", "reality-sid", "reality-short-id":
			key = "sid"
		case "public-key", "publickey", "reality-pbk", "reality-public-key":
			key = "pbk"
		case "fingerprint", "client-fingerprint", "utls":
			key = "fp"
		case "encryption":
			if v != "none" && v != "auto" {
				return nil, false
			}
			continue
		case "type", "obfs", "network-type", "headertype":
			switch strings.ToLower(v) {
			case "none", "tcp", "raw", "0":
				continue
			default:
				return nil, false
			}
		case "alpn":
			if v == "h2" || v == "http/1.1" || v == "h2,http/1.1" || v == "http/1.1,h2" {
				key = "alpn"
			} else {
				continue
			}
		case "allowinsecure", "insecure", "skip-cert-verify", "skipcertverify", "allow-insecure":
			// No skip-verification option exists in the generated configuration.
			continue
		case "ech", "echconfig", "pcs", "pinnedpeercertsha256", "pinsha256", "cert-sha256", "server-cert-fingerprint-sha256", "server-cert-public-key-sha256", "pqv", "mldsa65verify", "vcn", "reality-verify", "verify-peer-cert-by-name":
			return nil, false
		default:
			// Ignore unrecognized client UI metadata, not protocols or verification flags.
			k := strings.ToLower(key)
			for _, sensitive := range []string{"pin", "cert", "verify", "security", "obfs", "transport", "cipher", "key", "auth", "password", "plugin", "encrypt"} {
				if strings.Contains(k, sensitive) && k != "obfsparam" {
					return nil, false
				}
			}
			continue
		}
		if old := q.Get(key); old != "" && old != v {
			return nil, false
		}
		q.Set(key, v)
	}
	if q.Get("pbk") != "" {
		if q.Get("security") == "tls" {
			return nil, false
		}
		q.Set("security", "reality")
		q.Del("alpn")
	}
	if q.Get("tls") == "true" {
		q.Set("tls", "1")
	}
	if q.Get("xtls") == "2" && !q.Has("tls") && !q.Has("security") {
		q.Set("tls", "1")
	}
	if q.Get("fp") == "0" || q.Get("fp") == "none" {
		q.Del("fp")
	}
	if !q.Has("remark") && q.Has("name") {
		q.Set("remark", q.Get("name"))
	}
	return q, true
}
