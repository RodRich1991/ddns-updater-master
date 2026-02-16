package publicip

import (
	"context"
	"errors"
	"net/netip"
	"sync"

	"github.com/qdm12/ddns-updater/pkg/publicip/dns"
	"github.com/qdm12/ddns-updater/pkg/publicip/http"
)

type ipFetcher interface {
	IP(ctx context.Context) (ip netip.Addr, err error)
	IP4(ctx context.Context) (ipv4 netip.Addr, err error)
	IP6(ctx context.Context) (ipv6 netip.Addr, err error)
	// Source should return a human-readable description of the
	// last underlying provider used (e.g. "http:ipify:ip4or6").
	Source() string
}

type Fetcher struct {
	settings settings
	fetchers []ipFetcher
	// Cycling effect if both are enabled
	counter *uint32 // 32 bit for 32 bit systems

	// lastSource holds the last provider used across all sub-fetchers.
	// It is protected by lastSourceMutex.
	lastSource      string
	lastSourceMutex sync.Mutex
}

var ErrNoFetchTypeSpecified = errors.New("at least one fetcher type must be specified")

func NewFetcher(dnsSettings DNSSettings, httpSettings HTTPSettings) (f *Fetcher, err error) {
	settings := settings{
		dns:  dnsSettings,
		http: httpSettings,
	}

	fetcher := &Fetcher{
		settings: settings,
		counter:  new(uint32),
	}

	if settings.dns.Enabled {
		subFetcher, err := dns.New(settings.dns.Options...)
		if err != nil {
			return nil, err
		}
		fetcher.fetchers = append(fetcher.fetchers, subFetcher)
	}

	if settings.http.Enabled {
		subFetcher, err := http.New(settings.http.Client, settings.http.Options...)
		if err != nil {
			return nil, err
		}
		fetcher.fetchers = append(fetcher.fetchers, subFetcher)
	}

	if len(fetcher.fetchers) == 0 {
		return nil, ErrNoFetchTypeSpecified
	}

	return fetcher, nil
}

func (f *Fetcher) IP(ctx context.Context) (ip netip.Addr, err error) {
	subFetcher := f.getSubFetcher()
	ip, err = subFetcher.IP(ctx)
	f.setLastSource(subFetcher)
	return ip, err
}

func (f *Fetcher) IP4(ctx context.Context) (ipv4 netip.Addr, err error) {
	subFetcher := f.getSubFetcher()
	ipv4, err = subFetcher.IP4(ctx)
	f.setLastSource(subFetcher)
	return ipv4, err
}

func (f *Fetcher) IP6(ctx context.Context) (ipv6 netip.Addr, err error) {
	subFetcher := f.getSubFetcher()
	ipv6, err = subFetcher.IP6(ctx)
	f.setLastSource(subFetcher)
	return ipv6, err
}

// setLastSource stores the last provider description from the given sub-fetcher.
func (f *Fetcher) setLastSource(subFetcher ipFetcher) {
	if subFetcher == nil {
		return
	}
	source := subFetcher.Source()
	if source == "" {
		return
	}
	f.lastSourceMutex.Lock()
	f.lastSource = source
	f.lastSourceMutex.Unlock()
}

// LastSource returns a description of the last public IP provider
// that was used across all sub-fetchers (HTTP/DNS).
func (f *Fetcher) LastSource() string {
	f.lastSourceMutex.Lock()
	defer f.lastSourceMutex.Unlock()
	return f.lastSource
}
