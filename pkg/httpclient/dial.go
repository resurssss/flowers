package httpclient

import (
	"context"
	"errors"
	"math/rand/v2"
	"net"
	"net/http"
	"time"
)

// dialTimeout is how long one copy of a service gets to accept the connection.
const dialTimeout = 300 * time.Millisecond

// spreadDial connects to one of the copies behind a name. docker compose --scale
// gives a name one address per copy; Go's dialer tries them in the same order every
// time and gives the first one the whole timeout, so one copy that does not answer
// (just started, its network not ready yet) eats every attempt. Here the addresses
// are shuffled, which also spreads the load, and each gets dialTimeout.
func spreadDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		return nil, err
	}
	return dialList(ctx, network, ips, port)
}

func dialList(ctx context.Context, network string, ips []string, port string) (net.Conn, error) {
	ips = append([]string(nil), ips...)
	rand.Shuffle(len(ips), func(i, j int) { ips[i], ips[j] = ips[j], ips[i] })
	var d net.Dialer
	var errs []error
	for _, ip := range ips {
		one, cancel := context.WithTimeout(ctx, dialTimeout)
		conn, err := d.DialContext(one, network, net.JoinHostPort(ip, port))
		cancel()
		if err == nil {
			return conn, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(errs...)
}

// newHTTP is the default client: spreadDial and enough idle connections for one
// service with many copies.
func newHTTP() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = spreadDial
	t.MaxIdleConnsPerHost = 32
	return &http.Client{Transport: t}
}
