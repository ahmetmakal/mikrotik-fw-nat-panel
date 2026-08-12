package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/joho/godotenv"

	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/api"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/auth"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/config"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/crypto"
	"github.com/ahmetmakal/mikrotik-fw-nat-panel/internal/store"
)

//go:embed all:webdist
var webEmbed embed.FS

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	box, err := crypto.NewBox(cfg.PanelSecret)
	if err != nil {
		log.Fatalf("crypto: %v", err)
	}

	am := auth.New(cfg.PanelUser, cfg.PanelPass, cfg.PanelSecret)

	webFS, err := loadWebFS()
	if err != nil {
		log.Fatalf("web: %v", err)
	}

	srv := api.New(st, box, am, webFS)
	log.Printf("listening on %s (data=%s)", cfg.HTTPAddr, cfg.DataDir)
	if err := http.ListenAndServe(cfg.HTTPAddr, srv.Router()); err != nil {
		log.Fatal(err)
	}
}

func loadWebFS() (fs.FS, error) {
	sub, err := fs.Sub(webEmbed, "webdist")
	if err != nil {
		return nil, err
	}
	// Allow empty placeholder during first build
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		if os.IsNotExist(err) {
			log.Printf("warning: webdist/index.html missing — API only mode")
			return nil, nil
		}
		return nil, err
	}
	return sub, nil
}
