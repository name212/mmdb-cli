// Copyright 2026
// license that can be found in the LICENSE file.

package store

import "net/netip"

type IPVersion interface {
	Name() string
	MatchVersion(*netip.Prefix) bool
}

type ipVersion struct {
	n string
	c func(*netip.Prefix) bool
}

func (v *ipVersion) Name() string {
	return v.n
}

func (v *ipVersion) MatchVersion(p *netip.Prefix) bool {
	return v.c(p)
}

var (
	ipv4 = &ipVersion{
		n: "ipv4",
		c: func(p *netip.Prefix) bool {
			return p.Addr().Is4()
		},
	}

	ipv6 = &ipVersion{
		n: "ipv6",
		c: func(p *netip.Prefix) bool {
			return p.Addr().Is6()
		},
	}
)

func IPv4Version() IPVersion {
	return ipv4
}

func IPv6Version() IPVersion {
	return ipv6
}
