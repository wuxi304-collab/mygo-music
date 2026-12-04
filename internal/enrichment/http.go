package enrichment

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrBodyTooLarge = errors.New("enrichment: response body exceeds limit")

type HTTPClient struct {
	client    *http.Client
	maxBody   int64
	allowHTTP bool
	hosts     map[string]bool
}

func NewHTTPClient(timeout time.Duration, maxBody int64, allowHTTP bool, allowedHosts []string) *HTTPClient {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	if maxBody <= 0 {
		maxBody = 8 << 20
	}
	hosts := make(map[string]bool, len(allowedHosts))
	for _, host := range allowedHosts {
		hosts[strings.ToLower(host)] = true
	}
	return &HTTPClient{
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		maxBody:   maxBody,
		allowHTTP: allowHTTP,
		hosts:     hosts,
	}
}

func (c *HTTPClient) Do(req *http.Request) (*http.Response, error) {
	if err := validateHTTPURL(req.URL, c.allowHTTP, c.hosts); err != nil {
		return nil, &ProviderError{Kind: ErrorInvalid, Err: err}
	}
	response, err := c.client.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		return nil, &ProviderError{Kind: ErrorTransient, Err: errors.New("HTTP transport failed")}
	}
	if response.ContentLength > c.maxBody {
		response.Body.Close()
		return nil, &ProviderError{Kind: ErrorInvalid, Err: ErrBodyTooLarge}
	}
	response.Body = &limitedBody{ReadCloser: response.Body, remaining: c.maxBody}
	return response, nil
}

func validateHTTPURL(u *url.URL, allowHTTP bool, hosts map[string]bool) error {
	if u == nil || u.Host == "" || u.User != nil {
		return errors.New("invalid HTTP URL")
	}
	if len(hosts) > 0 && !hosts[strings.ToLower(u.Hostname())] {
		return errors.New("HTTP host is not allowed")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if !allowHTTP && !isLoopback(u.Hostname()) {
			return errors.New("insecure HTTP URL")
		}
		return nil
	default:
		return errors.New("unsupported HTTP URL scheme")
	}
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type limitedBody struct {
	io.ReadCloser
	remaining int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		var probe [1]byte
		n, err := b.ReadCloser.Read(probe[:])
		if n > 0 {
			return 0, ErrBodyTooLarge
		}
		if err == nil {
			err = ErrBodyTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.ReadCloser.Read(p)
	b.remaining -= int64(n)
	return n, err
}

func HTTPStatusError(status int, retryAfter time.Duration) error {
	kind := ErrorInvalid
	switch status {
	case http.StatusNotFound, http.StatusGone:
		kind = ErrorNotFound
	case http.StatusTooManyRequests:
		kind = ErrorRateLimited
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		kind = ErrorTransient
	}
	return &ProviderError{Kind: kind, RetryAfter: retryAfter, Err: fmt.Errorf("HTTP status %d", status)}
}
