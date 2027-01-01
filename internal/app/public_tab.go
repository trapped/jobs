package app

import (
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/find"
)

type pauseEvent struct {
	ID      string `json:"requestId"`
	Type    string `json:"resourceType"`
	Frame   string `json:"frameId"`
	Status  int    `json:"responseStatusCode"`
	Failed  string `json:"responseErrorReason"`
	Headers []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"responseHeaders"`
	Request struct {
		URL    string `json:"url"`
		Method string `json:"method"`
	} `json:"request"`
}

type publicTab struct {
	*cdp
	home, origin, rootFrame string
}

type allowRequest struct {
	ID      string `json:"requestId"`
	Observe bool   `json:"interceptResponse,omitempty"`
}

// Limit the browser to the exact HTTPS origins even for requests outside
// this page's CDP target. Subtract Chromium's implicit loopback exceptions.
// A request on this target also has to pass the narrower path checks below.
func boardIsolation(origin, assets, scripts string) isolationOptions {
	return isolationOptions{Dispose: true, Proxy: "http://127.0.0.1:9", Direct: strings.Join([]string{"<-loopback>", origin + ":443", assets + ":443", scripts + ":443"}, ";")}
}

func (t *publicTab) evaluate(expr string) error {
	return issue(t.cdp, "Runtime.evaluate", struct {
		Expression string `json:"expression"`
		ByValue    bool   `json:"returnByValue"`
	}{expr, true})
}

type boardMessage struct {
	ID      int            `json:"id"`
	Error   jsontext.Value `json:"error"`
	Method  string         `json:"method"`
	Session string         `json:"sessionId"`
	Params  pauseEvent     `json:"params"`
	Result  struct {
		Exception jsontext.Value `json:"exceptionDetails"`
		Body      string         `json:"body"`
		Base64    bool           `json:"base64Encoded"`
		Value     struct {
			Data jsontext.Value `json:"value"`
		} `json:"result"`
	} `json:"result"`
}

func (p pauseEvent) statusError() error {
	var retry string
	for _, h := range p.Headers {
		if strings.EqualFold(h.Name, "Retry-After") {
			retry = h.Value
		}
	}
	return find.BrowserStatus(p.Status, retry)
}

func (t *publicTab) block(id string) error {
	return issue(t.cdp, "Fetch.failRequest", map[string]string{"requestId": id, "errorReason": "BlockedByClient"})
}

func (r boardMessage) payload(limit int) ([]byte, error) {
	var data []byte
	var e error
	if r.Result.Base64 {
		data, e = base64.StdEncoding.DecodeString(r.Result.Body)
	} else {
		data = []byte(r.Result.Body)
	}
	if e != nil || len(data) == 0 || len(data) > limit {
		return nil, find.ErrFeed
	}
	return data, nil
}

func (t *publicTab) receive() (boardMessage, error) {
	var r boardMessage
	if t.conn.SetReadDeadline(time.Now().Add(25*time.Second)) != nil {
		return r, find.ErrFeed
	}
	_, msg, e := t.conn.ReadMessage()
	if e != nil || json.Unmarshal(msg, &r) != nil || len(r.Error) > 0 || len(r.Result.Exception) > 0 {
		return r, find.ErrFeed
	}
	return r, nil
}

// A PDF request keeps its own slot. Serialize public visits so two board
// workers cannot open multiple Chromium crawlers on a shared host.
func (b *Browser) publicBoard(ctx context.Context, home, assets, scripts string, run func(*publicTab) error) error {
	if b == nil || home == "" {
		return find.ErrFeed
	}
	select {
	case b.boards <- struct{}{}:
		defer func() { <-b.boards }()
	case <-ctx.Done():
		return ctx.Err()
	}
	base, _ := url.Parse(home)
	origin := "https://" + base.Host
	err := isolated(ctx, b.endpoint+"&timeout=150000", boardIsolation(origin, assets, scripts), func(c *cdp) error {
		if _, e := send(c, "Network.setBypassServiceWorker", map[string]bool{"bypass": true}); e != nil {
			return e
		}
		if _, e := send(c, "Page.setDownloadBehavior", map[string]string{"behavior": "deny"}); e != nil {
			return e
		}
		r, e := send(c, "Page.getFrameTree", struct{}{})
		if e != nil || r.Result.Tree.Frame.ID == "" {
			return find.ErrFeed
		}
		t := publicTab{cdp: c, home: home, origin: origin, rootFrame: r.Result.Tree.Frame.ID}
		if _, e = send(c, "Fetch.enable", struct{}{}); e != nil {
			return e
		}
		if err := issue(t.cdp, "Page.navigate", map[string]string{"url": t.home}); err != nil {
			return err
		}
		return run(&t)
	})
	if errors.Is(err, errRender) {
		return find.ErrFeed
	}
	return err
}
