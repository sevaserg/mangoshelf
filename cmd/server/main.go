package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/sevaserg/mangoshelf/internal/api"
	"github.com/sevaserg/mangoshelf/internal/config"
	"github.com/sevaserg/mangoshelf/internal/filesystem"
)

func main() {
	configPath := flag.String("config", "config.json", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()

	a := api.New(cfg.Filesystem.RootPath, filesystem.Options{
		ThumbnailsEnabled: cfg.Thumbnails.Enabled,
		ThumbnailMaxWidth: cfg.Thumbnails.MaxSize,
		ThumbnailQuality:  75,
	})
	a.Register(mux)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("MangoShelf is alive"))
	})

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	log.Printf("MangoShelf starting on %s (root: %s)", cfg.Server.Address, cfg.Filesystem.RootPath)

	if err := http.ListenAndServe(cfg.Server.Address, mux); err != nil {
		log.Fatal(err)
	}
}