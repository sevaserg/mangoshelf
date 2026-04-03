package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sevaserg/mangoshelf/internal/filesystem"
)

type API struct {
	rootPath string
	fsOpts   filesystem.Options
}

func New(root string, fsOpts filesystem.Options) *API {
	return &API{
		rootPath: root,
		fsOpts:   fsOpts,
	}
}

func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/fs/list", a.handleList)
	mux.HandleFunc("/api/fs/file", a.handleFile)
	mux.HandleFunc("/api/fs/thumbnail", a.handleThumbnail)
}

func (a *API) resolvePath(p string) (string, error) {
	if p == "" {
		p = "."
	}

	full := filepath.Clean(filepath.Join(a.rootPath, p))
	rel, err := filepath.Rel(a.rootPath, full)
	if err != nil {
		return "", err
	}

	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", os.ErrPermission
	}

	return full, nil
}

func (a *API) getEntry(p string) (filesystem.Entry, error) {
	full, err := a.resolvePath(p)
	if err != nil {
		return filesystem.Entry{}, err
	}

	return filesystem.NewEntry(full, a.fsOpts)
}

func parseInt(v string, def int) int {
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	return n
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, os.ErrPermission):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, os.ErrNotExist):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, os.ErrInvalid):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

type listItem struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	IsDir        bool   `json:"isDir"`
	HasThumbnail bool   `json:"hasThumbnail"`
}

type listResponse struct {
	Path  string     `json:"path"`
	Total int        `json:"total"`
	Items []listItem `json:"items"`
}

func (a *API) handleList(w http.ResponseWriter, r *http.Request) {
	reqPath := r.URL.Query().Get("path")

	entry, err := a.getEntry(reqPath)
	if err != nil {
		writeError(w, err)
		return
	}

	items, err := entry.List()
	if err != nil {
		writeError(w, err)
		return
	}

	offset := parseInt(r.URL.Query().Get("offset"), 0)
	limit := parseInt(r.URL.Query().Get("limit"), 50)

	total := len(items)
	if offset > total {
		offset = total
	}

	items = items[offset:]
	if limit < len(items) {
		items = items[:limit]
	}

	resp := listResponse{
		Path:  reqPath,
		Total: total,
		Items: make([]listItem, 0, len(items)),
	}

	for _, it := range items {
		resp.Items = append(resp.Items, listItem{
			Name:         it.Name(),
			Path:         pathpkg.Join(reqPath, it.Name()),
			IsDir:        it.IsDir(),
			HasThumbnail: it.ThumbnailPath() != "",
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (a *API) handleFile(w http.ResponseWriter, r *http.Request) {
	entry, err := a.getEntry(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}

	if entry.IsDir() {
		http.Error(w, "path is a directory", http.StatusBadRequest)
		return
	}

	f, err := entry.Open()
	if err != nil {
		writeError(w, err)
		return
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	http.ServeContent(w, r, stat.Name(), stat.ModTime(), f)
}

func (a *API) handleThumbnail(w http.ResponseWriter, r *http.Request) {
	entry, err := a.getEntry(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}

	data, err := entry.Thumbnail()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(data)
}