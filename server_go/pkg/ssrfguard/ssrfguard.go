// Package ssrfguard 提供 SSRF 防护与 URL 规整的通用能力（零业务依赖）。
package ssrfguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrInvalidProxyURL 代理地址格式或协议非法
	ErrInvalidProxyURL = errors.New("代理地址格式错误,需要 protocol://host:port")
	// ErrPrivateProxyTarget 代理目标指向 localhost 或私网地址
	ErrPrivateProxyTarget = errors.New("代理地址指向私网/本地地址,禁止使用")
	// ErrProxyDNSFailed 代理域名 DNS 解析失败
	ErrProxyDNSFailed = errors.New("代理地址无法解析")

	allowedProxySchemes = map[string]bool{
		"http": true, "https": true, "socks5": true, "socks5h": true, "socks5+tls": true,
	}
)

// ValidateProxyURL 结构化解析 + 代理协议白名单(http/https/socks5 家族) + 私网字面量 + DNS 全解析(5s 超时)校验
func ValidateProxyURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ErrInvalidProxyURL
	}
	if !allowedProxySchemes[strings.ToLower(u.Scheme)] {
		return ErrInvalidProxyURL
	}
	host := u.Hostname()
	if host == "" {
		return ErrInvalidProxyURL
	}
	return ValidateHostNotPrivate(host)
}

// ValidateHostNotPrivate 校验裸 host(字面量 + DNS A/AAAA 全解析 5s 超时); 任一落 localhost/私网即拒, 无法解析即拒
func ValidateHostNotPrivate(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return ErrInvalidProxyURL
	}
	lower := strings.TrimSuffix(strings.ToLower(host), ".")
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return ErrPrivateProxyTarget
	}
	if ip := net.ParseIP(host); ip != nil {
		if IsPrivateIP(ip) {
			return ErrPrivateProxyTarget
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(addrs) == 0 {
		return ErrProxyDNSFailed
	}
	for _, a := range addrs {
		if IsPrivateIP(a.IP) {
			return ErrPrivateProxyTarget
		}
	}
	return nil
}

// ValidateExternalUrl DNS 预检查模式的 SSRF 防护
// 只允许 http/https 协议,拒绝 localhost/私网 IP
// 通过后仍按原 hostname 发请求(不直连 IP,避免 HTTPS 证书不匹配)
func ValidateExternalUrl(rawUrl string) error {
	u, err := url.Parse(rawUrl)
	if err != nil {
		return fmt.Errorf("URL 格式无效: %v", err)
	}

	// 只允许 http/https 且禁止内嵌凭据
	if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return fmt.Errorf("只允许无凭据的 http/https 协议")
	}

	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("hostname 不能为空")
	}
	if IsLoopbackHostname(host) {
		return fmt.Errorf("拒绝连接到本地回环地址: %s", host)
	}

	// DNS 解析
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("DNS 解析失败: %v", err)
	}

	for _, ip := range ips {
		if IsPrivateIP(ip) {
			return fmt.Errorf("拒绝连接到私网地址: %s -> %s", host, ip.String())
		}
	}
	return nil
}

// PinExternalURL 校验全部解析结果并固定目标 IP,供代理下载保留原 Host/SNI 而不让代理重新解析用户域名.
func PinExternalURL(ctx context.Context, rawURL string) (*url.URL, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return nil, fmt.Errorf("invalid external URL")
	}
	if IsPrivateHostname(u.Hostname()) {
		return nil, fmt.Errorf("external URL hostname is private")
	}
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	var addresses []net.IPAddr
	if ip := net.ParseIP(u.Hostname()); ip != nil {
		addresses = []net.IPAddr{{IP: ip}}
	} else {
		lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		addresses, err = net.DefaultResolver.LookupIPAddr(lookupCtx, u.Hostname())
		if err != nil || len(addresses) == 0 {
			return nil, fmt.Errorf("external URL DNS lookup failed")
		}
	}
	for _, address := range addresses {
		if IsPrivateIP(address.IP) {
			return nil, fmt.Errorf("external URL resolves to a private address")
		}
	}
	u.Host = net.JoinHostPort(addresses[0].IP.String(), port)
	u.Fragment = ""
	return u, nil
}

// SSRFSafeDialContext 成品下载 dial:解析并校验非私网 IP 后固定连接该 IP,关闭 DNS 重绑定窗口;对齐 NestJS ssrf_guard.
func SSRFSafeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	// IP 字面量: 直接校验(不解析)
	if ip := net.ParseIP(host); ip != nil {
		if IsPrivateIP(ip) {
			return nil, fmt.Errorf("SSRF blocked: 连接目标为私网地址 %s", host)
		}
		return dialer.DialContext(ctx, network, addr)
	}
	// localhost 系列(含尾部点 localhost.，可能不经 DNS): 直接拒
	if IsLoopbackHostname(host) {
		return nil, fmt.Errorf("SSRF blocked: 禁止连接 localhost")
	}
	// 域名: DNS 全解析(A + AAAA), 任一落私网即拒, 否则固定首个已验证 IP 连接(防 rebinding)
	rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(rctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("SSRF blocked: 域名解析失败 %s", host)
	}
	for _, a := range ips {
		if IsPrivateIP(a.IP) {
			return nil, fmt.Errorf("SSRF blocked: %s 解析到私网 IP %s", host, a.IP.String())
		}
	}
	return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
}

// IsPrivateIP 私网/保留/组播地址判定(全仓 SSRF 唯一 IP 判定口径;IPv4-mapped IPv6 按 IPv4 判)
// IPv4: RFC1918/loopback/link-local/0.0.0.0/8/CGN/IETF/TEST-NET/基准测试/组播 224/4/保留 240/4/广播
// IPv6: loopback/unspecified/link-local/组播 ff00::/8/ULA fc00::/7/site-local fec0::/10/文档 2001:db8::/32
func IsPrivateIP(ip net.IP) bool {
	// IPv4 私网
	privateRanges := []struct{ start, end net.IP }{
		{net.ParseIP("10.0.0.0"), net.ParseIP("10.255.255.255")},
		{net.ParseIP("172.16.0.0"), net.ParseIP("172.31.255.255")},
		{net.ParseIP("192.168.0.0"), net.ParseIP("192.168.255.255")},
		{net.ParseIP("127.0.0.0"), net.ParseIP("127.255.255.255")},
		{net.ParseIP("169.254.0.0"), net.ParseIP("169.254.255.255")},     // Link-local
		{net.ParseIP("0.0.0.0"), net.ParseIP("0.255.255.255")},           // Unspecified
		{net.ParseIP("100.64.0.0"), net.ParseIP("100.127.255.255")},      // CGNAT (RFC 6598)
		{net.ParseIP("192.0.0.0"), net.ParseIP("192.0.0.255")},           // IETF protocol assignments
		{net.ParseIP("192.0.2.0"), net.ParseIP("192.0.2.255")},           // TEST-NET-1 (RFC 5737)
		{net.ParseIP("198.51.100.0"), net.ParseIP("198.51.100.255")},     // TEST-NET-2 (RFC 5737)
		{net.ParseIP("203.0.113.0"), net.ParseIP("203.0.113.255")},       // TEST-NET-3 (RFC 5737)
		{net.ParseIP("198.18.0.0"), net.ParseIP("198.19.255.255")},       // Benchmarking (RFC 2544)
		{net.ParseIP("224.0.0.0"), net.ParseIP("239.255.255.255")},       // Multicast (RFC 5771)
		{net.ParseIP("240.0.0.0"), net.ParseIP("255.255.255.255")},       // Reserved
		{net.ParseIP("255.255.255.255"), net.ParseIP("255.255.255.255")}, // Broadcast
	}

	ip4 := ip.To4()
	if ip4 != nil {
		for _, r := range privateRanges {
			if bytesInRange(ip4, r.start.To4(), r.end.To4()) {
				return true
			}
		}
		return false
	}

	// IPv6:loopback / link-local(单播+多播) / unspecified(::) / 全局及任意 multicast(ff00::/8) 一律拒(#7)
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	// fc00::/7 (unique local)
	if len(ip) == net.IPv6len && (ip[0]&0xfe) == 0xfc {
		return true
	}
	// fec0::/10 (site-local, 已废弃仍拒;#7)
	if len(ip) == net.IPv6len && ip[0] == 0xfe && (ip[1]&0xc0) == 0xc0 {
		return true
	}
	// ::1
	if ip.Equal(net.IPv6loopback) {
		return true
	}
	ip16 := ip.To16()
	if ip16 != nil {
		// 2001:db8::/32 (documentation)
		if ip16[0] == 0x20 && ip16[1] == 0x01 && ip16[2] == 0x0d && ip16[3] == 0xb8 {
			return true
		}
		// 2001::/32 (Teredo tunneling)
		if ip16[0] == 0x20 && ip16[1] == 0x01 && ip16[2] == 0x00 && ip16[3] == 0x00 {
			return true
		}
		// 2001:2::/48 (Benchmarking)
		if ip16[0] == 0x20 && ip16[1] == 0x01 && ip16[2] == 0x00 && ip16[3] == 0x02 && ip16[4] == 0x00 && ip16[5] == 0x00 {
			return true
		}
		// 2002::/16 (6to4, embedded IPv4 in bytes 2..5)
		if ip16[0] == 0x20 && ip16[1] == 0x02 {
			return true
		}
		// 64:ff9b::/96 & 64:ff9b:1::/48 (NAT64, RFC 6052 / RFC 8215)
		if ip16[0] == 0x00 && ip16[1] == 0x64 && ip16[2] == 0xff && ip16[3] == 0x9b {
			return true
		}
		// ::/96 (deprecated IPv4-compatible IPv6)
		allZeroPrefix := true
		for i := 0; i < 12; i++ {
			if ip16[i] != 0 {
				allZeroPrefix = false
				break
			}
		}
		if allZeroPrefix {
			return true
		}
	}
	return false
}

func bytesInRange(ip, start, end net.IP) bool {
	for i := range ip {
		if ip[i] < start[i] || ip[i] > end[i] {
			if ip[i] < start[i] {
				return false
			}
			if ip[i] > end[i] {
				return false
			}
		}
	}
	return true
}

// IsPrivateHostname 检查 hostname 是否为私网 IP 字面量(不做 DNS 解析)
// 对齐 NestJS isPrivateHostname: 只拦截 IP 字面量,不拦截域名
func IsPrivateHostname(hostname string) bool {
	ip := net.ParseIP(hostname)
	if ip == nil {
		return false
	}
	return IsPrivateIP(ip)
}

// IsLoopbackHostname localhost / localhost. / .localhost / loopback IP 字面量(不做 DNS)
func IsLoopbackHostname(hostname string) bool {
	lower := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hostname)), ".")
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return true
	}
	ip := net.ParseIP(strings.TrimSpace(hostname))
	return ip != nil && ip.IsLoopback()
}

// IsLoopbackOrPrivateHost 私网 IP 字面量或 localhost(不做 DNS);订阅节点 Server 拒绝用
func IsLoopbackOrPrivateHost(hostname string) bool {
	if IsLoopbackHostname(hostname) {
		return true
	}
	return IsPrivateHostname(hostname)
}

// RejectPrivateOrLoopbackHost 字面量 + DNS 解析(超时);任一落 loopback/私网即拒;无法解析即拒
func RejectPrivateOrLoopbackHost(hostname string) error {
	host := strings.TrimSpace(hostname)
	if host == "" {
		return fmt.Errorf("hostname 不能为空")
	}
	if IsLoopbackHostname(host) {
		return fmt.Errorf("拒绝 loopback 主机: %s", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if IsPrivateIP(ip) || ip.IsLoopback() {
			return fmt.Errorf("拒绝私网地址: %s", host)
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("DNS 解析失败: %s", host)
	}
	for _, a := range addrs {
		if a.IP == nil {
			continue
		}
		if a.IP.IsLoopback() || IsPrivateIP(a.IP) {
			return fmt.Errorf("拒绝连接到私网地址: %s -> %s", host, a.IP.String())
		}
	}
	return nil
}
