package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"vpn-tz-sync/internal/browser"
	"vpn-tz-sync/internal/cdp"
	"vpn-tz-sync/internal/geo"
	"vpn-tz-sync/internal/updater"
	"vpn-tz-sync/web"
)

var appVersion = "dev"

const (
	geoPollRunningInterval = 15 * time.Second
	geoPollIdleInterval    = 60 * time.Second
)

type appState struct {
	opMu     sync.Mutex
	uiMu     sync.Mutex
	geoMu    sync.Mutex
	updateMu sync.Mutex

	mu               sync.RWMutex
	browsers         []browser.Browser
	geo              geo.Info
	hasGeo           bool
	lastGeoAttempt   time.Time
	lastGeoSuccess   time.Time
	geoError         string
	fetchGeo         func(context.Context) (geo.Info, error)
	runningBrowserID string
	browserProc      *browser.Process
	browserDone      chan struct{}
	launchCancel     context.CancelFunc
	cdpManager       *cdp.Manager
	uiCmd            *exec.Cmd
	uiClients        int
	hadUI            bool
	lastUIDisconnect time.Time
	uiOpenedAt       time.Time
	uiExitedAt       time.Time
	lastError        string
	upd              *updater.Updater
	updateAvailable  string
	updateStatus     string
	updateError      string
}

type stateResponse struct {
	AppVersion       string            `json:"appVersion"`
	Browsers         []browser.Browser `json:"browsers"`
	Geo              *geo.Info         `json:"geo,omitempty"`
	RunningBrowserID string            `json:"runningBrowserId"`
	GeoUnavailable   bool              `json:"geoUnavailable,omitempty"`
	LastGeoSuccess   *time.Time        `json:"lastGeoSuccess,omitempty"`
	CDPConnected     bool              `json:"cdpConnected"`
	ActiveSessions   int               `json:"activeSessions"`
	LastError        string            `json:"lastError"`
	UpdateAvailable  string            `json:"updateAvailable,omitempty"`
	UpdateStatus     string            `json:"updateStatus,omitempty"`
	UpdateError      string            `json:"updateError,omitempty"`
}

func (a *appState) snapshot() stateResponse {
	a.mu.RLock()
	defer a.mu.RUnlock()

	resp := stateResponse{
		AppVersion:       appVersion,
		Browsers:         a.browsers,
		RunningBrowserID: a.runningBrowserID,
		LastError:        a.lastError,
		UpdateAvailable:  a.updateAvailable,
		UpdateStatus:     a.updateStatus,
		UpdateError:      a.updateError,
	}
	if !a.lastGeoSuccess.IsZero() {
		when := a.lastGeoSuccess
		resp.LastGeoSuccess = &when
	}
	if a.geoError != "" {
		resp.GeoUnavailable = true
		resp.LastError = a.geoError
	}
	if a.hasGeo {
		info := a.geo
		resp.Geo = &info
	}
	if a.cdpManager != nil {
		resp.CDPConnected = a.cdpManager.Connected()
		resp.ActiveSessions = a.cdpManager.ActiveSessions()
		if resp.LastError == "" {
			if cdpErr := a.cdpManager.LastError(); cdpErr != "" {
				resp.LastError = cdpErr
			}
		}
	}
	return resp
}

func (a *appState) uiConnected() {
	a.mu.Lock()
	a.uiClients++
	a.hadUI = true
	a.uiExitedAt = time.Time{}
	a.mu.Unlock()
}

func (a *appState) uiDisconnected() {
	a.mu.Lock()
	if a.uiClients > 0 {
		a.uiClients--
	}
	if a.uiClients == 0 {
		a.lastUIDisconnect = time.Now()
	}
	a.mu.Unlock()
}

func (a *appState) shouldShutdown() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if !a.hadUI || a.uiClients > 0 || a.runningBrowserID != "" {
		return false
	}
	if !a.lastUIDisconnect.IsZero() && time.Since(a.lastUIDisconnect) >= 3*time.Second {
		return true
	}
	if !a.uiExitedAt.IsZero() && time.Since(a.uiExitedAt) >= 2*time.Second {
		return true
	}
	return false
}

func (a *appState) shouldPollGeo() bool {
	a.mu.RLock()
	running := a.runningBrowserID != ""
	last := a.lastGeoAttempt
	a.mu.RUnlock()

	if last.IsZero() {
		return true
	}
	interval := geoPollIdleInterval
	if running {
		interval = geoPollRunningInterval
	}
	return time.Since(last) >= interval
}

func (a *appState) openUI(url string) {
	a.uiMu.Lock()
	defer a.uiMu.Unlock()

	a.mu.RLock()
	browsers := a.browsers
	current := a.uiCmd
	clients := a.uiClients
	opening := !a.uiOpenedAt.IsZero() && a.lastUIDisconnect.IsZero() && time.Since(a.uiOpenedAt) < 4*time.Second
	a.mu.RUnlock()

	if restoreUI(current, clients, opening) {
		return
	}
	cmd, err := browser.LaunchUIWindow(browsers, url)
	if err != nil {
		log.Printf("open UI window: %v", err)
		return
	}
	if cmd == nil {
		return
	}

	a.mu.Lock()
	a.uiCmd = cmd
	a.uiOpenedAt = time.Now()
	a.lastUIDisconnect = time.Time{}
	a.uiExitedAt = time.Time{}
	a.mu.Unlock()

	go func(started *exec.Cmd) {
		_ = started.Wait()
		a.mu.Lock()
		if a.uiCmd == started {
			a.uiCmd = nil
			if a.uiClients == 0 {
				a.uiExitedAt = time.Now()
			}
		}
		a.mu.Unlock()
	}(cmd)
}

func (a *appState) closeUI() {
	a.uiMu.Lock()
	defer a.uiMu.Unlock()

	a.mu.Lock()
	cmd := a.uiCmd
	a.uiCmd = nil
	a.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// Serialise every provider request with delivery of its result to the browser.
// The Start path must always get its own reading, even after a focus refresh.
func (a *appState) refreshGeo(ctx context.Context, force bool) error {
	a.geoMu.Lock()
	defer a.geoMu.Unlock()

	a.mu.Lock()
	if !force && a.hasGeo && time.Since(a.geo.UpdatedAt) < 2*time.Second {
		a.mu.Unlock()
		return nil
	}
	a.lastGeoAttempt = time.Now()
	a.mu.Unlock()

	fetch := a.fetchGeo
	if fetch == nil {
		fetch = geo.Fetch
	}
	info, err := fetch(ctx)
	a.mu.Lock()
	mgr := a.cdpManager
	if err != nil {
		// Invalidate the cached location even if the previous reading was recent.
		// Leave an existing browser open, but do not serve the old coordinates.
		a.geoError = err.Error()
		a.geo = geo.Info{}
		a.hasGeo = false
		a.mu.Unlock()
		if mgr != nil {
			mgr.UpdateGeo(geo.Info{})
		}
		return err
	}

	changed := !a.hasGeo ||
		a.geo.IP != info.IP ||
		a.geo.Timezone != info.Timezone ||
		a.geo.Locale != info.Locale ||
		a.geo.HasCoordinates != info.HasCoordinates ||
		a.geo.Lat != info.Lat ||
		a.geo.Lon != info.Lon
	a.geo = info
	a.hasGeo = true
	a.geoError = ""
	a.lastGeoSuccess = info.UpdatedAt
	a.mu.Unlock()

	if changed && mgr != nil {
		mgr.UpdateGeo(info)
	}
	return nil
}

func (a *appState) findBrowser(id string) (browser.Browser, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, b := range a.browsers {
		if b.ID == id {
			return b, true
		}
	}
	if id == "" && len(a.browsers) > 0 {
		return a.browsers[0], true
	}
	return browser.Browser{}, false
}

func (a *appState) setError(msg string) {
	a.mu.Lock()
	a.lastError = msg
	a.mu.Unlock()
}

func (a *appState) checkUpdate(ctx context.Context) {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()

	a.mu.RLock()
	upd := a.upd
	status := a.updateStatus
	a.mu.RUnlock()
	if upd == nil || status != "" {
		return
	}

	checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	tag, available, err := upd.CheckLatest(checkCtx, appVersion)
	if err != nil {
		return
	}

	a.mu.Lock()
	if a.updateStatus == "" {
		if available {
			a.updateAvailable = tag
		} else {
			a.updateAvailable = ""
		}
	}
	a.mu.Unlock()
}

func (a *appState) startUpdate(ctx context.Context, shutdown context.CancelFunc) error {
	a.mu.Lock()
	upd := a.upd
	if upd == nil {
		a.mu.Unlock()
		return errors.New("обновление недоступно")
	}
	if a.updateStatus != "" {
		a.mu.Unlock()
		return nil
	}
	tag := a.updateAvailable
	if tag == "" {
		a.mu.Unlock()
		return errors.New("нет доступного обновления")
	}
	a.updateStatus = "updating"
	a.updateError = ""
	a.mu.Unlock()

	go func() {
		updateCtx, cancel := context.WithTimeout(ctx, 6*time.Minute)
		defer cancel()

		err := upd.Apply(updateCtx, tag, func() {
			a.stop()
		})
		if err != nil {
			a.mu.Lock()
			a.updateStatus = ""
			a.updateError = err.Error()
			a.mu.Unlock()
			return
		}

		a.mu.Lock()
		a.updateStatus = "restarting"
		a.mu.Unlock()

		time.Sleep(250 * time.Millisecond)
		shutdown()
	}()

	return nil
}

func (a *appState) launch(ctx context.Context, browserID string) error {
	a.opMu.Lock()
	defer a.opMu.Unlock()

	b, ok := a.findBrowser(browserID)
	if !ok {
		err := errors.New("выбранный браузер не найден")
		a.setError(err.Error())
		return err
	}

	// A duplicate Start must not close the first browser or discard its tabs.
	a.mu.RLock()
	running := a.runningBrowserID
	a.mu.RUnlock()
	if running != "" {
		if running == b.ID {
			return nil
		}
		err := errors.New("Stop the current browser before switching.")
		a.setError(err.Error())
		return err
	}

	if err := a.refreshGeo(ctx, true); err != nil {
		return err
	}
	a.mu.RLock()
	info := a.geo
	a.mu.RUnlock()
	if info.Timezone == "" {
		return errors.New("location unavailable")
	}

	cdpPort, err := findFreePort()
	if err != nil {
		err = fmt.Errorf("free port: %w", err)
		a.setError(err.Error())
		return err
	}

	originToken, err := generateSecretHex(16)
	if err != nil {
		err = fmt.Errorf("cdp origin: %w", err)
		a.setError(err.Error())
		return err
	}
	allowedOrigin := fmt.Sprintf("http://%s.invalid", originToken)

	proc, err := browser.LaunchVPN(b, cdpPort, allowedOrigin, info.Timezone, info.Locale)
	if err != nil {
		a.setError(err.Error())
		return err
	}

	launchCtx, launchCancel := context.WithCancel(ctx)
	doneCh := make(chan struct{})

	a.mu.Lock()
	a.browserProc = proc
	a.browserDone = doneCh
	a.launchCancel = launchCancel
	a.runningBrowserID = b.ID
	a.lastError = ""
	a.mu.Unlock()

	go func(started *browser.Process, id string, done chan struct{}, cancelFn context.CancelFunc) {
		_ = started.Wait()
		close(done)
		cancelFn()

		a.mu.Lock()
		if a.browserProc == started {
			if a.cdpManager != nil {
				a.cdpManager.Close()
				a.cdpManager = nil
			}
			a.browserProc = nil
			a.browserDone = nil
			a.launchCancel = nil
			if a.runningBrowserID == id {
				a.runningBrowserID = ""
			}
		}
		a.mu.Unlock()
	}(proc, b.ID, doneCh, launchCancel)

	go func(lctx context.Context, port int, origin string, started *browser.Process, initial geo.Info) {
		mgr, err := cdp.Connect(lctx, port, origin, initial)
		if err != nil {
			if lctx.Err() != nil {
				return
			}
			a.mu.Lock()
			if a.browserProc == started {
				a.lastError = fmt.Sprintf("CDP: %v", err)
			}
			a.mu.Unlock()
			return
		}

		// A refresh can finish while the connection is opening. Publish the
		// manager and catch up to that result before the next refresh.
		a.geoMu.Lock()
		defer a.geoMu.Unlock()
		a.mu.Lock()
		if a.browserProc != started {
			a.mu.Unlock()
			mgr.Close()
			return
		}
		a.cdpManager = mgr
		latest := a.geo
		a.mu.Unlock()

		if latest != initial {
			mgr.UpdateGeo(latest)
		}
	}(launchCtx, cdpPort, allowedOrigin, proc, info)

	return nil
}

func (a *appState) stop() {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	a.stopLocked()
}

func (a *appState) stopLocked() {
	a.mu.Lock()
	mgr := a.cdpManager
	proc := a.browserProc
	doneCh := a.browserDone
	cancelFn := a.launchCancel
	a.cdpManager = nil
	a.browserProc = nil
	a.browserDone = nil
	a.launchCancel = nil
	a.runningBrowserID = ""
	a.mu.Unlock()

	if cancelFn != nil {
		cancelFn()
	}
	if mgr != nil {
		mgr.CloseBrowser()
	}

	if doneCh != nil {
		select {
		case <-doneCh:
			return
		case <-time.After(1500 * time.Millisecond):
		}
	}

	if proc != nil {
		if proc.Terminate() && doneCh != nil {
			select {
			case <-doneCh:
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
		_ = proc.Kill()
	}
}

func findFreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func generateSecretHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func tokenMatches(provided, expected string) bool {
	if len(provided) != len(expected) || expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func withSecurityMiddleware(next http.Handler, expectedHost, expectedOrigin, apiToken string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != expectedHost {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}

		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'")

		if strings.HasPrefix(r.URL.Path, "/api/") {
			if origin := r.Header.Get("Origin"); origin != "" && origin != expectedOrigin {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
			tok := r.Header.Get("X-App-Token")
			if tok == "" && r.URL.Path == "/api/events" {
				tok = r.URL.Query().Get("token")
			}
			if !tokenMatches(tok, apiToken) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func main() {
	runtime.LockOSThread()

	noUI := flag.Bool("no-ui", false, "run HTTP API without opening the app window")
	port := flag.Int("port", 0, "local HTTP port (0 for random free port)")
	flag.Parse()

	updater.CleanupOldBinary()

	if !*noUI {
		release, err := claimUI()
		if err != nil {
			log.Fatal(err)
		}
		if release == nil {
			return
		}
		defer release()
	}

	apiToken, err := generateSecretHex(32)
	if err != nil {
		log.Fatalf("generate api token: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	upd, err := updater.Default()
	if err != nil {
		log.Printf("updater disabled: %v", err)
	}

	state := &appState{
		browsers: browser.Detect(),
		upd:      upd,
	}

	go state.refreshGeo(ctx, true)

	if upd != nil {
		go func() {
			initial := time.NewTimer(2 * time.Second)
			defer initial.Stop()
			select {
			case <-ctx.Done():
				return
			case <-initial.C:
				state.checkUpdate(ctx)
			}

			ticker := time.NewTicker(updater.CheckInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					state.checkUpdate(ctx)
				}
			}
		}()
	}

	go func() {
		// A forced Start can land between ticks. Keep the 15 s / 60 s network
		// intervals while bounding extra scheduling latency to one second.
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if state.shouldPollGeo() {
					state.refreshGeo(ctx, false)
				}
			}
		}
	}()

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen %s: %v", addr, err)
	}
	expectedHost := ln.Addr().String()
	actualURL := fmt.Sprintf("http://%s", expectedHost)

	rawIndex, err := fs.ReadFile(web.Assets, "index.html")
	if err != nil {
		log.Fatalf("read embedded index.html: %v", err)
	}
	renderedIndex := bytes.ReplaceAll(rawIndex, []byte("__APP_TOKEN__"), []byte(apiToken))

	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, http.StatusOK, state.snapshot())
	})

	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		state.uiConnected()
		defer state.uiDisconnected()

		if _, err := fmt.Fprint(w, ": ok\n\n"); err != nil {
			return
		}
		flusher.Flush()

		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/api/open-ui", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !*noUI {
			state.openUI(actualURL)
		}
		writeJSON(w, http.StatusOK, state.snapshot())
	})

	mux.HandleFunc("/api/refresh", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		state.refreshGeo(ctx, false)
		writeJSON(w, http.StatusOK, state.snapshot())
	})

	mux.HandleFunc("/api/launch", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var req struct {
			BrowserID string `json:"browserId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			state.setError("некорректный запрос запуска")
			writeJSON(w, http.StatusBadRequest, state.snapshot())
			return
		}
		if err := state.launch(ctx, req.BrowserID); err != nil {
			writeJSON(w, http.StatusBadRequest, state.snapshot())
			return
		}
		writeJSON(w, http.StatusOK, state.snapshot())
	})

	mux.HandleFunc("/api/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		state.stop()
		writeJSON(w, http.StatusOK, state.snapshot())
	})

	mux.HandleFunc("/api/update", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := state.startUpdate(ctx, cancel); err != nil {
			state.mu.Lock()
			state.updateError = err.Error()
			state.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, state.snapshot())
			return
		}
		writeJSON(w, http.StatusOK, state.snapshot())
	})

	staticFS, err := fs.Sub(web.Assets, ".")
	if err != nil {
		log.Fatalf("embedded assets: %v", err)
	}
	fileServer := http.FileServer(http.FS(staticFS))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(renderedIndex)
			return
		}
		fileServer.ServeHTTP(w, r)
	})

	log.Printf("VPN Time Sync listening on %s", actualURL)

	srv := &http.Server{
		Handler:           withSecurityMiddleware(mux, expectedHost, actualURL, apiToken),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http serve: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	go func() {
		select {
		case <-sigCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	if !*noUI {
		runUI(ctx, cancel, state, actualURL, apiToken)
	} else {
		<-ctx.Done()
	}

	state.closeUI()
	state.stop()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}
