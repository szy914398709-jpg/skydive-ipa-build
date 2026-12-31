package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The native bridge must never surface an underlying URL, response body or node.
type importIssue string

func (i importIssue) Error() string { return string(i) }
func safeIssue(e error) string {
	var issue importIssue
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var timeout net.Error
	switch {
	case errors.As(e, &issue):
		return string(issue)
	case errors.As(e, &cert) || errors.As(e, &unknown):
		return "证书验证失败，请检查订阅域名和系统时间。"
	case errors.As(e, &dns):
		return "订阅域名解析失败。请用能刷新订阅的网络重试。"
	case errors.As(e, &timeout) && timeout.Timeout():
		return "下载订阅超时。请打开小火箭，刷新订阅后重试。"
	default:
		return "无法连接到订阅服务。请检查当前网络，或粘贴单个节点。"
	}
}
func clean(s string) string { return strings.Trim(s, " \t\r\n\ufeff\u200b\u00a0") }
func unwrap(s string) (string, error) {
	s = clean(s)
	if len(s) > limit {
		return "", importIssue("订阅超过 2 MiB。")
	}
	for depth := 0; depth < 3; depth++ {
		lower := strings.ToLower(s)
		switch {
		case strings.HasPrefix(lower, "shadowrocket://add/"):
			s = s[len("shadowrocket://add/"):]
			if strings.HasPrefix(strings.ToLower(s), "sub/") {
				s = "sub://" + s[4:]
			}
			if strings.HasPrefix(strings.ToLower(s), "sub%3a") || strings.HasPrefix(strings.ToLower(s), "https%3a") {
				s, _ = url.PathUnescape(s)
			}
		case strings.HasPrefix(lower, "sub://"):
			raw, _, _ := strings.Cut(s[6:], "#")
			raw, _, _ = strings.Cut(raw, "?")
			raw, _ = url.PathUnescape(raw)
			s = clean(decode(raw))
			if !strings.HasPrefix(strings.ToLower(s), "https://") {
				return "", importIssue("一键订阅链接无法解码，请复制原始 HTTPS 地址。")
			}
		case strings.HasPrefix(lower, "http://"):
			return "", importIssue("不支持明文 HTTP 订阅。请使用 HTTPS 或直接导入节点。")
		case strings.HasPrefix(lower, "https://"):
			return "https://" + s[8:], nil
		default:
			if s == "" {
				return "", importIssue("未读到内容。请重新复制。")
			}
			return s, nil
		}
	}
	return "", importIssue("一键链接格式不兼容，请复制原始 HTTPS 地址。")
}
func feedRedirect(next *http.Request, via []*http.Request) error {
	if len(via) > 3 {
		return importIssue("订阅跳转次数过多，请使用最终订阅地址。")
	}
	if len(via) == 0 || next.URL.Scheme != "https" || next.URL.User != nil || !strings.EqualFold(next.URL.Host, via[0].URL.Host) {
		return importIssue("订阅跳转到其他站点或非 HTTPS 地址，已停止。请从服务商复制直链。")
	}
	next.Header.Del("Referer")
	return nil
}
func feedDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil {
		return nil, invalid
	}
	ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
	if e != nil {
		return nil, e
	}
	var last error = importIssue("订阅域名解析到非公网地址，已停止。请检查网络或使用单节点。")
	for _, ip := range ips {
		if !publicIP(ip.IP) {
			continue
		}
		c, e := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(ip.IP.String(), port))
		if e == nil {
			return c, nil
		}
		last = e
	}
	return nil, last
}
func download(c *http.Client, addr, format string) (string, error) {
	req, e := http.NewRequest("GET", addr, nil)
	if e != nil || req.URL.Scheme != "https" || req.URL.User != nil || !validHost(req.URL.Hostname()) || len(addr) > 8192 {
		return "", importIssue("订阅地址无效，请复制完整的 HTTPS 链接。")
	}
	// Some providers negotiate the output format through client compatibility tokens.
	ua := "Skydive/1.1 (compatible; Shadowrocket)"
	switch format {
	case "clash":
		ua = "Clash.Meta/1.19 (compatible; Skydive/1.1)"
	case "v2ray":
		ua = "v2rayNG/1.10 (compatible; Skydive/1.1)"
	case "rocket":
		ua = "Shadowrocket/2.2 (compatible; Skydive/1.1)"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/plain, application/yaml, application/octet-stream, */*")
	res, e := c.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", importIssue("订阅服务返回 HTTP " + strconv.Itoa(res.StatusCode) + "。请检查订阅有效期、访问权限和地址。")
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil {
		return "", e
	}
	if len(b) > limit {
		return "", importIssue("订阅超过 2 MiB。请改用单个节点。")
	}
	return string(b), nil
}
func subscription(text, format string) (result, error) {
	s, e := unwrap(text)
	if e != nil {
		return result{}, e
	}
	if strings.HasPrefix(s, "https://") {
		t := transport()
		defer t.CloseIdleConnections()
		t.DialContext = feedDial
		c := client(t)
		c.Timeout = 20 * time.Second
		c.CheckRedirect = feedRedirect
		s, e = download(c, s, format)
		if e != nil {
			return result{}, e
		}
	}
	// A downloaded body is only data. Do not recursively fetch nested URLs.
	return parse(s)
}
