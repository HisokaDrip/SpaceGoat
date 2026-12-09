// Command devserver runs the SpaceGoat UI in a normal browser, with the
// same Go API exposed over HTTP. It is only used for development and
// testing; the real app is the Windows build in the repository root.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	"github.com/HisokaDrip/SpaceGoat/internal/core"
)

const shim = `<script>
(() => {
  const call = (name) => (...args) => fetch('/api/' + name, {method: 'POST', body: JSON.stringify(args)})
    .then(async r => { const t = await r.text(); if (!r.ok) throw t; return t ? JSON.parse(t) : null; });
  window.go = { core: { App: new Proxy({}, { get: (_, name) => call(name) }) } };
  const handlers = {};
  const es = new EventSource('/events');
  es.onmessage = (e) => { const m = JSON.parse(e.data); (handlers[m.name] || []).slice().forEach(f => f(m.data)); };
  window.runtime = {
    EventsOn(name, cb) { (handlers[name] ||= []).push(cb); return () => { handlers[name] = (handlers[name]||[]).filter(f => f !== cb); }; },
    EventsOff(name) { delete handlers[name]; },
    BrowserOpenURL(u) { window.open(u, '_blank'); },
  };
})();
</script>`

type hub struct {
	mu   sync.Mutex
	subs map[chan []byte]bool
}

func (h *hub) publish(name string, data any) {
	b, _ := json.Marshal(map[string]any{"name": name, "data": data})
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.subs {
		select {
		case c <- b:
		default:
		}
	}
}

func (h *hub) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	c := make(chan []byte, 256)
	h.mu.Lock()
	h.subs[c] = true
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.subs, c); h.mu.Unlock() }()
	fl, _ := w.(http.Flusher)
	fmt.Fprint(w, ": hi\n\n")
	if fl != nil {
		fl.Flush()
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-c:
			fmt.Fprintf(w, "data: %s\n\n", b)
			if fl != nil {
				fl.Flush()
			}
		}
	}
}

func main() {
	addr := flag.String("addr", "127.0.0.1:34115", "listen address")
	dist := flag.String("dist", "frontend/dist", "frontend folder")
	pick := flag.String("pick", "", "folder returned by the folder picker")
	pickFile := flag.String("pickfile", "", "file returned by the file picker")
	settings := flag.String("settings", "", "settings file (default: user config dir)")
	flag.Parse()

	h := &hub{subs: map[chan []byte]bool{}}
	host := &core.Host{
		Emit: h.publish,
		PickFolder: func(string) (string, error) {
			if *pick != "" {
				return *pick, nil
			}
			return os.UserHomeDir()
		},
		PickFile:  func(string) (string, error) { return *pickFile, nil },
		Clipboard: func(string) error { return nil },
		Quit:      func() {},
	}
	app := core.New(host)
	if *settings != "" {
		app = core.NewWithSettings(host, *settings)
	}
	av := reflect.ValueOf(app)

	http.HandleFunc("/events", h.serve)
	http.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/api/")
		m := av.MethodByName(name)
		if !m.IsValid() {
			http.Error(w, "no method "+name, 404)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var raw []json.RawMessage
		if len(body) > 0 {
			if err := json.Unmarshal(body, &raw); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
		}
		t := m.Type()
		args := make([]reflect.Value, t.NumIn())
		for i := range args {
			v := reflect.New(t.In(i))
			if i < len(raw) {
				if err := json.Unmarshal(raw[i], v.Interface()); err != nil {
					http.Error(w, err.Error(), 400)
					return
				}
			}
			args[i] = v.Elem()
		}
		out := m.Call(args)
		if n := len(out); n > 0 {
			if e, ok := out[n-1].Interface().(error); ok && e != nil {
				http.Error(w, e.Error(), 500)
				return
			}
			if out[n-1].Type() == reflect.TypeOf((*error)(nil)).Elem() {
				out = out[:n-1]
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if len(out) == 0 {
			return
		}
		_ = json.NewEncoder(w).Encode(out[0].Interface())
	})
	fs := http.FileServer(http.Dir(*dist))
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			b, err := os.ReadFile(filepath.Join(*dist, "index.html"))
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			b = bytes.Replace(b, []byte("<head>"), []byte("<head>"+shim), 1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(b)
			return
		}
		fs.ServeHTTP(w, r)
	})
	log.Printf("SpaceGoat dev server on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
