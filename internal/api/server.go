package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/auth"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/bootstrap"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/crypto"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/mikrotik"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/nat"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/store"
)

type Server struct {
	store     *store.Store
	box       *crypto.Box
	auth      *auth.Manager
	bootstrap *bootstrap.Service
	webFS     fs.FS
}

func New(st *store.Store, box *crypto.Box, am *auth.Manager, webFS fs.FS) *Server {
	return &Server{
		store:     st,
		box:       box,
		auth:      am,
		bootstrap: bootstrap.New(),
		webFS:     webFS,
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(s.auth.Middleware)

	r.Get("/api/health", s.handleHealth)
	r.Post("/api/login", s.handleLogin)
	r.Post("/api/logout", s.handleLogout)
	r.Get("/api/me", s.handleMe)

	r.Route("/api/routers", func(r chi.Router) {
		r.Get("/", s.handleListRouters)
		r.Post("/", s.handleCreateRouter)
		r.Route("/{routerID}", func(r chi.Router) {
			r.Get("/", s.handleGetRouter)
			r.Patch("/", s.handleUpdateRouter)
			r.Delete("/", s.handleDeleteRouter)
			r.Post("/test", s.handleTestRouter)
			r.Post("/sync", s.handleSyncRouter)
			r.Post("/move", s.handleMoveRouter)
			r.Get("/status", s.handleRouterStatus)
			r.Post("/bootstrap", s.handleBootstrap)

			r.Get("/hosts", s.handleListHosts)
			r.Post("/hosts/sync", s.handleSyncHosts)
			r.Post("/hosts", s.handleCreateHost)
			r.Get("/hosts/{name}", s.handleGetHost)
			r.Patch("/hosts/{name}", s.handlePatchHost)
			r.Delete("/hosts/{name}", s.handleDeleteHost)
			r.Post("/hosts/{name}/move", s.handleMoveHost)
			r.Post("/hosts/{name}/mappings", s.handleAddMapping)
			r.Patch("/hosts/{name}/mappings/{service}", s.handlePatchMapping)
			r.Delete("/hosts/{name}/mappings/{service}", s.handleDeleteMapping)
			r.Post("/hosts/{name}/mappings/{service}/move", s.handleMoveMapping)
		})
	})

	if s.webFS != nil {
		fileServer := http.FileServer(http.FS(s.webFS))
		r.Get("/*", func(w http.ResponseWriter, req *http.Request) {
			path := strings.TrimPrefix(req.URL.Path, "/")
			if path == "" {
				path = "index.html"
			}
			if _, err := fs.Stat(s.webFS, path); err != nil {
				data, readErr := fs.ReadFile(s.webFS, "index.html")
				if readErr != nil {
					http.Error(w, "index not found", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write(data)
				return
			}
			fileServer.ServeHTTP(w, req)
		})
	}

	return r
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sess, err := s.auth.Login(body.Username, body.Password)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err)
		return
	}
	auth.SetSessionCookie(w, sess.Token, 24*time.Hour)
	writeJSON(w, http.StatusOK, map[string]string{"user": sess.User})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.CookieName); err == nil {
		s.auth.Logout(c.Value)
	}
	auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(auth.CookieName)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	sess, ok := s.auth.Validate(c.Value)
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"user": sess.User})
}

type routerRequest struct {
	Name         string `json:"name"`
	URL          string `json:"url"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	WANIP        string `json:"wanIp"`
	LANIP        string `json:"lanIp"`
	WANInterface string `json:"wanInterface"`
	LANInterface string `json:"lanInterface"`
	MgmtCIDR     string `json:"mgmtCidr"`
	InsecureTLS  *bool  `json:"insecureTls"`
}

func (s *Server) handleListRouters(w http.ResponseWriter, _ *http.Request) {
	list, err := s.store.ListRouters()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []store.Router{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateRouter(w http.ResponseWriter, r *http.Request) {
	var body routerRequest
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := validateRouterReq(body, true); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	enc, err := s.box.Encrypt(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	now := time.Now().UTC()
	insecure := true
	if body.InsecureTLS != nil {
		insecure = *body.InsecureTLS
	}
	rt := store.Router{
		ID:           uuid.NewString(),
		Name:         strings.TrimSpace(body.Name),
		URL:          strings.TrimSpace(body.URL),
		Username:     strings.TrimSpace(body.Username),
		PasswordEnc:  enc,
		WANIP:        strings.TrimSpace(body.WANIP),
		LANIP:        strings.TrimSpace(body.LANIP),
		WANInterface: defaultStr(body.WANInterface, "ether1"),
		LANInterface: defaultStr(body.LANInterface, "ether2"),
		MgmtCIDR:     strings.TrimSpace(body.MgmtCIDR),
		InsecureTLS:  insecure,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.CreateRouter(rt); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, rt)
}

func (s *Server) handleGetRouter(w http.ResponseWriter, r *http.Request) {
	rt, err := s.store.GetRouter(chi.URLParam(r, "routerID"))
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("router not found"))
		return
	}
	writeJSON(w, http.StatusOK, rt)
}

func (s *Server) handleUpdateRouter(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "routerID")
	rt, err := s.store.GetRouter(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("router not found"))
		return
	}
	var body routerRequest
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Name != "" {
		rt.Name = strings.TrimSpace(body.Name)
	}
	if body.URL != "" {
		rt.URL = strings.TrimSpace(body.URL)
	}
	if body.Username != "" {
		rt.Username = strings.TrimSpace(body.Username)
	}
	if body.Password != "" {
		enc, err := s.box.Encrypt(body.Password)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		rt.PasswordEnc = enc
	}
	if body.WANIP != "" {
		rt.WANIP = strings.TrimSpace(body.WANIP)
	}
	if body.LANIP != "" {
		rt.LANIP = strings.TrimSpace(body.LANIP)
	}
	if body.WANInterface != "" {
		rt.WANInterface = strings.TrimSpace(body.WANInterface)
	}
	if body.LANInterface != "" {
		rt.LANInterface = strings.TrimSpace(body.LANInterface)
	}
	if body.MgmtCIDR != "" {
		rt.MgmtCIDR = strings.TrimSpace(body.MgmtCIDR)
	}
	if body.InsecureTLS != nil {
		rt.InsecureTLS = *body.InsecureTLS
	}
	rt.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateRouter(rt); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rt)
}

func (s *Server) handleDeleteRouter(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteRouter(chi.URLParam(r, "routerID")); err != nil {
		writeErr(w, http.StatusNotFound, errors.New("router not found"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) handleMoveRouter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index int `json:"index"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.MoveRouter(chi.URLParam(r, "routerID"), body.Index); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.store.ListRouters()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []store.Router{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleTestRouter(w http.ResponseWriter, r *http.Request) {
	client, rt, err := s.clientFor(chi.URLParam(r, "routerID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	id, err := client.Identity()
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	res, _ := client.Resource()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"identity": id.Name,
		"version":  res.Version,
		"router":   rt.Name,
	})
}

func (s *Server) handleRouterStatus(w http.ResponseWriter, r *http.Request) {
	client, rt, err := s.clientFor(chi.URLParam(r, "routerID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	st := s.bootstrap.Assess(client, rt)
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	client, rt, err := s.clientFor(chi.URLParam(r, "routerID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		DryRun        bool `json:"dryRun"`
		DisableTelnet bool `json:"disableTelnet"`
	}
	_ = readJSON(r, &body)
	if body.DryRun || r.URL.Query().Get("dryRun") == "true" {
		st, err := s.bootstrap.Plan(client, rt)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
		return
	}
	st, err := s.bootstrap.Apply(client, rt, body.DisableTelnet)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleListHosts(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	inv, err := s.inventoryForRouter(routerID)
	if err != nil {
		writeRouterErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleSyncHosts(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	inv, reconciled, err := s.syncHostsForRouter(routerID)
	if err != nil {
		writeRouterErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"inventory":         inv,
		"reconciledPending": reconciled,
	})
}

func (s *Server) handleSyncRouter(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	client, rt, err := s.clientFor(routerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	addresses, err := client.ListAddresses()
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("fetch addresses: %w", err))
		return
	}
	var updated []string
	if ip := mikrotik.InterfaceIP(addresses, rt.WANInterface); ip != "" && ip != rt.WANIP {
		rt.WANIP = ip
		updated = append(updated, "wanIp")
	}
	if ip := mikrotik.InterfaceIP(addresses, rt.LANInterface); ip != "" && ip != rt.LANIP {
		rt.LANIP = ip
		updated = append(updated, "lanIp")
	}
	if len(updated) > 0 {
		rt.UpdatedAt = time.Now().UTC()
		if err := s.store.UpdateRouter(rt); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	st := s.bootstrap.Assess(client, rt)
	writeJSON(w, http.StatusOK, map[string]any{
		"router":  rt,
		"status":  st,
		"updated": updated,
	})
}

func (s *Server) inventoryForRouter(routerID string) (nat.Inventory, error) {
	inv, _, err := s.syncHostsForRouter(routerID)
	return inv, err
}

func (s *Server) syncHostsForRouter(routerID string) (nat.Inventory, int, error) {
	svc, _, err := s.natService(routerID)
	if err != nil {
		return nat.Inventory{}, 0, err
	}
	inv, err := svc.Inventory()
	if err != nil {
		return nat.Inventory{}, 0, err
	}
	inv, reconciled, err := s.mergePendingHosts(routerID, inv)
	return inv, reconciled, err
}

func (s *Server) mergePendingHosts(routerID string, inv nat.Inventory) (nat.Inventory, int, error) {
	pending, err := s.store.ListPendingHosts(routerID)
	if err != nil {
		return nat.Inventory{}, 0, err
	}
	known := map[string]bool{}
	for _, h := range inv.Hosts {
		known[h.Name] = true
	}
	reconciled := 0
	for _, p := range pending {
		if known[p.Name] {
			_ = s.store.DeletePendingHost(routerID, p.Name)
			reconciled++
			continue
		}
		inv.Hosts = append(inv.Hosts, nat.Host{
			Name:      p.Name,
			PrivateIP: p.PrivateIP,
			Mappings:  []nat.Mapping{},
		})
	}
	return inv, reconciled, nil
}

func writeRouterErr(w http.ResponseWriter, err error) {
	if strings.Contains(err.Error(), "router not found") {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeErr(w, http.StatusBadGateway, err)
}

func (s *Server) handleCreateHost(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	svc, _, err := s.natService(routerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body nat.CreateHostRequest
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	name := strings.TrimSpace(body.Name)
	ip := strings.TrimSpace(body.PrivateIP)
	if name == "" || strings.Contains(name, " ") {
		writeErr(w, http.StatusBadRequest, errors.New("host name required and must not contain spaces"))
		return
	}
	if ip == "" {
		writeErr(w, http.StatusBadRequest, errors.New("privateIp required"))
		return
	}

	inv, err := svc.Inventory()
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	for _, h := range inv.Hosts {
		if h.Name == name {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("host already exists: %s", name))
			return
		}
	}
	if _, err := s.store.GetPendingHost(routerID, name); err == nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("host already exists: %s", name))
		return
	}

	if len(body.Mappings) == 0 {
		if err := s.store.CreatePendingHost(store.PendingHost{
			RouterID:  routerID,
			Name:      name,
			PrivateIP: ip,
			CreatedAt: time.Now().UTC(),
		}); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, nat.Host{Name: name, PrivateIP: ip, Mappings: []nat.Mapping{}})
		return
	}

	host, err := svc.CreateHost(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	_ = s.store.DeletePendingHost(routerID, name)
	writeJSON(w, http.StatusCreated, host)
}

func (s *Server) handleGetHost(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	name := chi.URLParam(r, "name")
	svc, _, err := s.natService(routerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	host, err := svc.GetHost(name)
	if err == nil {
		writeJSON(w, http.StatusOK, host)
		return
	}
	p, perr := s.store.GetPendingHost(routerID, name)
	if perr != nil {
		writeErr(w, http.StatusNotFound, errors.New("host not found"))
		return
	}
	writeJSON(w, http.StatusOK, nat.Host{Name: p.Name, PrivateIP: p.PrivateIP, Mappings: []nat.Mapping{}})
}

func (s *Server) handlePatchHost(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	svc, _, err := s.natService(routerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Name      string `json:"name"`
		PrivateIP string `json:"privateIp"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	current := chi.URLParam(r, "name")
	host, err := svc.UpdateHost(current, body.Name, body.PrivateIP)
	if err == nil {
		newName := strings.TrimSpace(body.Name)
		if newName == "" {
			newName = current
		}
		_ = s.store.DeletePendingHost(routerID, current)
		if newName != current {
			_ = s.store.DeletePendingHost(routerID, newName)
		}
		writeJSON(w, http.StatusOK, host)
		return
	}

	p, perr := s.store.GetPendingHost(routerID, current)
	if perr != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	newName := strings.TrimSpace(body.Name)
	if newName == "" {
		newName = current
	}
	if strings.Contains(newName, " ") {
		writeErr(w, http.StatusBadRequest, errors.New("name must not contain spaces"))
		return
	}
	ip := strings.TrimSpace(body.PrivateIP)
	if ip == "" {
		ip = p.PrivateIP
	}
	if newName != current {
		if _, e := svc.GetHost(newName); e == nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("name already exists: %s", newName))
			return
		}
		if _, e := s.store.GetPendingHost(routerID, newName); e == nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("name already exists: %s", newName))
			return
		}
	}
	if err := s.store.UpdatePendingHost(routerID, current, newName, ip); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, nat.Host{Name: newName, PrivateIP: ip, Mappings: []nat.Mapping{}})
}

func (s *Server) handleDeleteHost(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	name := chi.URLParam(r, "name")
	svc, _, err := s.natService(routerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	_, pendingErr := s.store.GetPendingHost(routerID, name)
	hadPending := pendingErr == nil
	natErr := svc.DeleteHost(name)
	_ = s.store.DeletePendingHost(routerID, name)

	if natErr == nil {
		writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
		return
	}
	if strings.Contains(natErr.Error(), "not found") {
		if hadPending {
			writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
			return
		}
		writeErr(w, http.StatusNotFound, natErr)
		return
	}
	writeErr(w, http.StatusBadGateway, natErr)
}

func (s *Server) handleMoveHost(w http.ResponseWriter, r *http.Request) {
	svc, _, err := s.natService(chi.URLParam(r, "routerID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Index int `json:"index"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	inv, err := svc.MoveHost(chi.URLParam(r, "name"), body.Index)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleAddMapping(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	name := chi.URLParam(r, "name")
	svc, _, err := s.natService(routerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body nat.MappingRequest
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ip := ""
	if p, err := s.store.GetPendingHost(routerID, name); err == nil {
		ip = p.PrivateIP
	}
	host, err := svc.AddMappingWithIP(name, ip, body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	_ = s.store.DeletePendingHost(routerID, name)
	writeJSON(w, http.StatusCreated, host)
}

func (s *Server) handlePatchMapping(w http.ResponseWriter, r *http.Request) {
	svc, _, err := s.natService(chi.URLParam(r, "routerID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body nat.MappingRequest
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	host, err := svc.UpdateMapping(chi.URLParam(r, "name"), chi.URLParam(r, "service"), body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, host)
}

func (s *Server) handleDeleteMapping(w http.ResponseWriter, r *http.Request) {
	routerID := chi.URLParam(r, "routerID")
	name := chi.URLParam(r, "name")
	svc, _, err := s.natService(routerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	host, err := svc.DeleteMapping(name, chi.URLParam(r, "service"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if len(host.Mappings) == 0 {
		_ = s.store.DeletePendingHost(routerID, host.Name)
		_ = s.store.CreatePendingHost(store.PendingHost{
			RouterID:  routerID,
			Name:      host.Name,
			PrivateIP: host.PrivateIP,
			CreatedAt: time.Now().UTC(),
		})
	}
	writeJSON(w, http.StatusOK, host)
}

func (s *Server) handleMoveMapping(w http.ResponseWriter, r *http.Request) {
	svc, _, err := s.natService(chi.URLParam(r, "routerID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Index int `json:"index"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	host, err := svc.MoveMapping(chi.URLParam(r, "name"), chi.URLParam(r, "service"), body.Index)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, host)
}

func (s *Server) clientFor(id string) (*mikrotik.Client, store.Router, error) {
	rt, err := s.store.GetRouter(id)
	if err != nil {
		return nil, store.Router{}, fmt.Errorf("router not found")
	}
	pass, err := s.box.Decrypt(rt.PasswordEnc)
	if err != nil {
		return nil, store.Router{}, fmt.Errorf("decrypt password: %w", err)
	}
	client, err := mikrotik.New(mikrotik.Config{
		URL:         rt.URL,
		Username:    rt.Username,
		Password:    pass,
		InsecureTLS: rt.InsecureTLS,
	})
	return client, rt, err
}

func (s *Server) natService(id string) (*nat.Service, store.Router, error) {
	client, rt, err := s.clientFor(id)
	if err != nil {
		return nil, store.Router{}, err
	}
	return nat.NewService(client, rt.WANIP), rt, nil
}

func validateRouterReq(body routerRequest, requirePass bool) error {
	if strings.TrimSpace(body.Name) == "" {
		return errors.New("name required")
	}
	if strings.TrimSpace(body.URL) == "" {
		return errors.New("url required")
	}
	if strings.TrimSpace(body.Username) == "" {
		return errors.New("username required")
	}
	if requirePass && body.Password == "" {
		return errors.New("password required")
	}
	if strings.TrimSpace(body.WANIP) == "" {
		return errors.New("wanIp required")
	}
	return nil
}

func defaultStr(v, d string) string {
	if strings.TrimSpace(v) == "" {
		return d
	}
	return strings.TrimSpace(v)
}

func readJSON(r *http.Request, dest any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dest)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
