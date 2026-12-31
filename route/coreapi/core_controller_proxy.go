package coreapi

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"sync"
	"time"

	"routex-service/route/httphelper"
)

type controllerTransportCache struct {
	mu        sync.Mutex
	network   string
	address   string
	transport *http.Transport
}

var coreControllerTransports controllerTransportCache

func (c *controllerTransportCache) get(network string, address string) *http.Transport {
	c.mu.Lock()
	if c.transport != nil && c.network == network && c.address == address {
		transport := c.transport
		c.mu.Unlock()
		return transport
	}

	old := c.transport
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialCoreController(ctx, network, address)
		},
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second,
	}
	c.network = network
	c.address = address
	c.transport = transport
	c.mu.Unlock()

	if old != nil {
		old.CloseIdleConnections()
	}
	return transport
}

func (c *controllerTransportCache) reset() {
	c.mu.Lock()
	old := c.transport
	c.network = ""
	c.address = ""
	c.transport = nil
	c.mu.Unlock()

	if old != nil {
		old.CloseIdleConnections()
	}
}

func coreControllerProxy(w http.ResponseWriter, r *http.Request) {
	network, address, err := ensureCoreManager().ControllerEndpoint()
	if err != nil {
		httphelper.SendError(w, httphelper.ServiceUnavailable(err.Error()))
		return
	}

	targetPath := stripCoreControllerPrefix(r.URL.Path)
	proxy := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = "http"
			req.URL.Host = "mihomo.local"
			req.URL.Path = targetPath
			req.URL.RawPath = ""
			req.Host = "mihomo.local"
		},
		Transport: coreControllerTransports.get(network, address),
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			httphelper.SendError(w, fmt.Errorf("转发核心控制器请求失败：%w", err))
		},
	}

	proxy.ServeHTTP(w, r)
}

func stripCoreControllerPrefix(path string) string {
	for _, prefix := range []string{"/core/controller", "/controller"} {
		if after, ok := strings.CutPrefix(path, prefix); ok {
			if after == "" {
				return "/"
			}
			return after
		}
	}
	return path
}
