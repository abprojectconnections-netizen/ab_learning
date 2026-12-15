// Package clientip finds the address of the real client. Behind a reverse
// proxy (Caddy in staging/production) every request arrives from the proxy,
// so per-client limits would lump all users together. X-Forwarded-For is only
// believed when the request comes from a configured trusted proxy, because
// any client can send that header.
package clientip

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Resolver resolves client IPs given the trusted proxy ranges.
type Resolver struct {
	trusted []netip.Prefix
}

// Parse builds a Resolver from a comma-separated list of IPs and CIDRs.
// An empty list trusts no proxy: the socket address is always used.
func Parse(list string) (*Resolver, error) {
	r := &Resolver{}
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var p netip.Prefix
		var err error
		if strings.Contains(item, "/") {
			p, err = netip.ParsePrefix(item)
		} else {
			var a netip.Addr
			a, err = netip.ParseAddr(item)
			if err == nil {
				p = netip.PrefixFrom(a, a.BitLen())
			}
		}
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy %q", item)
		}
		r.trusted = append(r.trusted, p.Masked())
	}
	return r, nil
}

// TrustsEverything reports whether any range covers the whole address space,
// which would let every client choose its own IP.
func (r *Resolver) TrustsEverything() bool {
	for _, p := range r.trusted {
		if p.Bits() == 0 {
			return true
		}
	}
	return false
}

func (r *Resolver) isTrusted(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range r.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// IP returns the client address for r. When the socket peer is a trusted
// proxy, X-Forwarded-For is read from the right, skipping trusted hops, and
// the first untrusted address is the client.
func (r *Resolver) IP(req *http.Request) string {
	peer := socketIP(req.RemoteAddr)
	addr, err := netip.ParseAddr(peer)
	if err != nil || r == nil || !r.isTrusted(addr) {
		return peer
	}
	var hops []string
	for _, h := range req.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(h, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break // malformed: stop at the last address we could trust
		}
		hop = hop.Unmap()
		if !r.isTrusted(hop) {
			return hop.String()
		}
		peer = hop.String()
	}
	return peer
}

func socketIP(remote string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return strings.TrimSpace(remote)
	}
	return host
}

type ctxKey struct{}

// Middleware stores the resolved client IP in the request context.
func (r *Resolver) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ip := r.IP(req)
		next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKey{}, ip)))
	})
}

// From returns the IP stored by Middleware, or the socket address when the
// request did not pass through it (tests, direct handler use).
func From(req *http.Request) string {
	if ip, ok := req.Context().Value(ctxKey{}).(string); ok && ip != "" {
		return ip
	}
	return socketIP(req.RemoteAddr)
}
