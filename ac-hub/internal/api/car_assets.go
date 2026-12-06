package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

var carPreviewCandidates = []struct {
	name        string
	contentType string
}{
	{name: "preview.jpg", contentType: "image/jpeg"},
	{name: "preview.png", contentType: "image/png"},
	{name: "preview.webp", contentType: "image/webp"},
}

func extractSafeCarModel(r *http.Request) (string, bool) {
	raw := chi.URLParam(r, "model")
	if unescaped, err := url.PathUnescape(raw); err == nil && unescaped != "" {
		raw = unescaped
	}
	model := strings.TrimSpace(raw)
	if model == "" || model == "." || model == ".." || strings.ContainsRune(model, 0) {
		return "", false
	}
	if !isSafeSegment(model) {
		return "", false
	}
	return model, true
}

func (s *Server) openCarsRoot() (*os.Root, bool) {
	if s.cfg == nil || strings.TrimSpace(s.cfg.ACServerDir) == "" {
		return nil, false
	}
	carsRoot := filepath.Join(s.cfg.ACServerDir, "content", "cars")
	root, err := os.OpenRoot(carsRoot)
	if err != nil {
		return nil, false
	}
	return root, true
}

// openRegularFromRoot verifies via Lstat that every intermediate directory and the target file
// under root are non-symlinks (and target is a regular file) before opening.
func openRegularFromRoot(root *os.Root, relParts ...string) (*os.File, os.FileInfo, string, bool) {
	if len(relParts) == 0 {
		return nil, nil, "", false
	}
	cur := ""
	for i, part := range relParts {
		if cur == "" {
			cur = part
		} else {
			cur = path.Join(cur, part)
		}
		info, err := root.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return nil, nil, "", false
		}
		if i < len(relParts)-1 {
			if !info.IsDir() {
				return nil, nil, "", false
			}
		} else if !info.Mode().IsRegular() {
			return nil, nil, "", false
		}
	}

	f, err := root.Open(cur)
	if err != nil {
		return nil, nil, "", false
	}
	fInfo, err := f.Stat()
	if err != nil || !fInfo.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, "", false
	}
	return f, fInfo, cur, true
}

func openCarPreviewFile(root *os.Root, model string) (*os.File, os.FileInfo, string, string, bool) {
	// Reject symlinked car root directory explicitly.
	if info, err := root.Lstat(model); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, "", "", false
	}

	// 1. Check <model>/ui/preview.{jpg,png,webp}
	for _, cand := range carPreviewCandidates {
		if f, info, rel, ok := openRegularFromRoot(root, model, "ui", cand.name); ok {
			return f, info, rel, cand.contentType, true
		}
	}

	// 2. Fallback to first sorted non-symlink skin dir under <model>/skins/<skin>/preview.{jpg,png,webp}
	skinsRel := path.Join(model, "skins")
	if info, err := root.Lstat(skinsRel); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, "", "", false
	}
	skinsDir, err := root.Open(skinsRel)
	if err != nil {
		return nil, nil, "", "", false
	}
	entries, readErr := skinsDir.ReadDir(-1)
	_ = skinsDir.Close()
	if readErr != nil {
		return nil, nil, "", "", false
	}

	skins := make([]string, 0, len(entries))
	for _, ent := range entries {
		name := ent.Name()
		// ent.Type() is mode bits from lstat/dirent; IsDir() is false for symlinks.
		if !strings.HasPrefix(name, ".") && ent.Type().IsDir() && isSafeSegment(name) {
			skins = append(skins, name)
		}
	}
	sort.Strings(skins)
	for _, skin := range skins {
		for _, cand := range carPreviewCandidates {
			if f, info, rel, ok := openRegularFromRoot(root, model, "skins", skin, cand.name); ok {
				return f, info, rel, cand.contentType, true
			}
		}
	}
	return nil, nil, "", "", false
}

func openCarBadgeFile(root *os.Root, model string) (*os.File, os.FileInfo, string, bool) {
	return openRegularFromRoot(root, model, "ui", "badge.png")
}

func buildAssetETag(relPath string, info os.FileInfo) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", relPath, info.Size(), info.ModTime().UnixNano())))
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func serveOpenImageFile(w http.ResponseWriter, r *http.Request, f *os.File, info os.FileInfo, relPath, contentType string) {
	defer f.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("ETag", buildAssetETag(relPath, info))
	w.Header().Set("Cache-Control", "public, max-age=60, must-revalidate")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Use ETag-only revalidation (zero modtime) so fallback to an older skin file cannot trigger stale 304 on If-Modified-Since.
	http.ServeContent(w, r, info.Name(), time.Time{}, f)
}

func (s *Server) handleCarPreview(w http.ResponseWriter, r *http.Request) {
	model, ok := extractSafeCarModel(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid car model")
		return
	}
	root, ok := s.openCarsRoot()
	if !ok {
		writeError(w, http.StatusNotFound, "car preview not found")
		return
	}
	defer root.Close()

	f, info, relPath, ct, found := openCarPreviewFile(root, model)
	if !found {
		writeError(w, http.StatusNotFound, "car preview not found")
		return
	}
	serveOpenImageFile(w, r, f, info, relPath, ct)
}

func (s *Server) handleCarBadge(w http.ResponseWriter, r *http.Request) {
	model, ok := extractSafeCarModel(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid car model")
		return
	}
	root, ok := s.openCarsRoot()
	if !ok {
		writeError(w, http.StatusNotFound, "car badge not found")
		return
	}
	defer root.Close()

	f, info, relPath, found := openCarBadgeFile(root, model)
	if !found {
		writeError(w, http.StatusNotFound, "car badge not found")
		return
	}
	serveOpenImageFile(w, r, f, info, relPath, "image/png")
}
