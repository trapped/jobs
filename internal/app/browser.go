package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"html/template"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// Each operation opens its own disposable Chromium. The PDF renderer
// and the pinned public board reader never share browser state or inputs.
type Browser struct {
	endpoint string
	slot     chan struct{}
	boards   chan struct{}
}

// The on-demand supervisor allows 60s for a cold start. Chromium still
// needs time to accept the WebSocket and render after the port opens.
const renderTimeout = 90 * time.Second

var errRender = errors.New("browser rendering unavailable")
var errRenderBusy = &Problem{429, "A PDF is already being prepared. Try again shortly."}

func NewBrowser(endpoint, token string) (*Browser, error) {
	if endpoint == "" && token == "" {
		return nil, nil
	}
	u, e := url.Parse(endpoint)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || token == "" || (u.Scheme != "ws" && u.Scheme != "wss") {
		return nil, errRender
	}
	q := url.Values{"token": {token}}
	u.RawQuery = q.Encode()
	return &Browser{endpoint: u.String(), slot: make(chan struct{}, 1), boards: make(chan struct{}, 1)}, nil
}

type frame[P any] struct {
	ID      int    `json:"id"`
	Session string `json:"sessionId,omitempty"`
	Method  string `json:"method"`
	Params  P      `json:"params"`
}
type reply struct {
	ID     int            `json:"id"`
	Error  jsontext.Value `json:"error"`
	Result struct {
		Context string `json:"browserContextId"`
		Target  string `json:"targetId"`
		Session string `json:"sessionId"`
		Data    string `json:"data"`
		Tree    struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	} `json:"result"`
}
type cdp struct {
	conn    *websocket.Conn
	session string
	id      int
}

func issue[P any](b *cdp, method string, params P) error {
	b.id++
	payload, e := json.Marshal(frame[P]{b.id, b.session, method, params})
	if e != nil || b.conn.WriteMessage(websocket.TextMessage, payload) != nil {
		return errRender
	}
	return nil
}

func send[P any](b *cdp, method string, params P) (reply, error) {
	if issue(b, method, params) != nil {
		return reply{}, errRender
	}
	for {
		_, data, e := b.conn.ReadMessage()
		if e != nil {
			return reply{}, errRender
		}
		var r reply
		if json.Unmarshal(data, &r) != nil {
			return reply{}, errRender
		}
		if r.ID != b.id {
			continue
		}
		if len(r.Error) > 0 {
			return reply{}, errRender
		}
		return r, nil
	}
}

var page = template.Must(template.New("letter").Parse(`<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none';style-src 'unsafe-inline'"><style>@page{size:A4;margin:25mm 24mm}body{font:11.5pt/1.53 Arial,sans-serif;color:#14251e}h1{font-size:21pt;letter-spacing:-.7pt;margin:0}header{font-size:10pt;border-bottom:1pt solid #869a90;padding-bottom:14pt;margin-bottom:26pt}p{white-space:pre-wrap;overflow-wrap:anywhere;orphans:3;widows:3}</style></head><body><header><h1>{{.Name}}</h1>{{.Contact}}</header><p>{{.Letter}}</p></body></html>`))

type Letter struct {
	Name    string `json:"name" minLength:"1" maxLength:"90"`
	Contact string `json:"contact" maxLength:"300"`
	Letter  string `json:"letter" minLength:"1" maxLength:"9000"`
}

func (b *Browser) PDF(ctx context.Context, in Letter) ([]byte, error) {
	if strings.TrimSpace(in.Letter) == "" {
		return nil, errRender
	}
	return b.print(ctx, page, in)
}

func (b *Browser) print(ctx context.Context, layout *template.Template, in any) ([]byte, error) {
	if b == nil {
		return nil, errRender
	}
	select {
	case b.slot <- struct{}{}:
		defer func() { <-b.slot }()
	default:
		return nil, errRenderBusy
	}
	var html bytes.Buffer
	if layout.Execute(&html, in) != nil {
		return nil, errRender
	}
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	var pdf []byte
	err := isolated(ctx, b.endpoint, isolationOptions{Dispose: true}, func(c *cdp) error {
		var e error
		pdf, e = renderPDF(c, html.String())
		return e
	})
	return pdf, err
}

func renderPDF(c *cdp, html string) ([]byte, error) {
	var r reply
	var e error
	if _, e = send(c, "Emulation.setScriptExecutionDisabled", map[string]bool{"value": true}); e != nil {
		return nil, errRender
	}
	r, e = send(c, "Page.getFrameTree", struct{}{})
	if e != nil {
		return nil, errRender
	}
	if _, e = send(c, "Page.setDocumentContent", map[string]string{"frameId": r.Result.Tree.Frame.ID, "html": html}); e != nil {
		return nil, errRender
	}
	r, e = send(c, "Page.printToPDF", map[string]bool{"preferCSSPageSize": true, "printBackground": true})
	if e != nil {
		return nil, errRender
	}
	pdf, e := base64.StdEncoding.DecodeString(r.Result.Data)
	if e != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, errRender
	}
	return pdf, nil
}

type isolationOptions struct {
	Dispose bool   `json:"disposeOnDetach"`
	Proxy   string `json:"proxyServer,omitempty"`
	Direct  string `json:"proxyBypassList,omitempty"`
}

// No browser pool or local user session. Closing the websocket also
// disposes the isolated context on cancellation or protocol failure.
func isolated(ctx context.Context, endpoint string, isolation isolationOptions, run func(*cdp) error) error {
	dialer := websocket.Dialer{HandshakeTimeout: renderTimeout - 10*time.Second}
	conn, resp, e := dialer.DialContext(ctx, endpoint, nil)
	if e != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return errRender
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetReadLimit(8 << 20)
	c := &cdp{conn: conn}
	r, e := send(c, "Target.createBrowserContext", isolation)
	if e != nil || r.Result.Context == "" {
		return errRender
	}
	r, e = send(c, "Target.createTarget", map[string]string{"browserContextId": r.Result.Context, "url": "about:blank"})
	if e != nil || r.Result.Target == "" {
		return errRender
	}
	r, e = send(c, "Target.attachToTarget", struct {
		Target  string `json:"targetId"`
		Flatten bool   `json:"flatten"`
	}{r.Result.Target, true})
	if e != nil || r.Result.Session == "" {
		return errRender
	}
	c.session = r.Result.Session
	return run(c)
}
