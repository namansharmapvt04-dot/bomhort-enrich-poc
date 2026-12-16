package enrich

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Fetcher does HTTP GETs with bounded retries, honouring Retry-After, and classifies failures.
type Fetcher struct {
	Client     *http.Client
	MaxRetries int                             // retries after the first attempt
	Backoff    func(attempt int) time.Duration // waits between attempts; tests pass zero
	Sleep      func(time.Duration)
}

func NewFetcher(timeout time.Duration) *Fetcher {
	return &Fetcher{
		Client:     &http.Client{Timeout: timeout},
		MaxRetries: 2,
		Backoff:    func(a int) time.Duration { return time.Duration(1<<a) * 500 * time.Millisecond },
		Sleep:      time.Sleep,
	}
}

// Result of one logical fetch.
type Result struct {
	Status int // final HTTP status, 0 when no response
	Body   []byte
	Reason string // "" on 200/404, else why it failed
	Tries  int
}

func (f *Fetcher) Get(ctx context.Context, url string) Result {
	var res Result
	for attempt := 0; attempt <= f.MaxRetries; attempt++ {
		res.Tries = attempt + 1
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return Result{Reason: "bad_request", Tries: res.Tries}
		}
		resp, err := f.Client.Do(req)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				res = Result{Reason: "timeout", Tries: res.Tries}
			} else if ctx.Err() != nil {
				return Result{Reason: "cancelled", Tries: res.Tries}
			} else {
				res = Result{Reason: "network", Tries: res.Tries}
			}
			f.Sleep(f.Backoff(attempt))
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound:
			return Result{Status: resp.StatusCode, Body: body, Tries: res.Tries}
		case resp.StatusCode == http.StatusTooManyRequests:
			res = Result{Status: resp.StatusCode, Reason: "rate_limited", Tries: res.Tries}
			wait := f.Backoff(attempt)
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
				wait = time.Duration(s) * time.Second
			}
			f.Sleep(wait)
		case resp.StatusCode >= 500:
			res = Result{Status: resp.StatusCode, Reason: "server_error", Tries: res.Tries}
			f.Sleep(f.Backoff(attempt))
		default:
			return Result{Status: resp.StatusCode, Reason: "unexpected_status", Tries: res.Tries}
		}
	}
	return res
}
