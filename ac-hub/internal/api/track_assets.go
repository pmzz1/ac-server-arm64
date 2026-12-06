package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/trackid"
)

func (s *Server) openTracksRoot() (*os.Root, bool) {
	if s.cfg == nil || strings.TrimSpace(s.cfg.ACServerDir) == "" {
		return nil, false
	}
	tracksRoot := filepath.Join(s.cfg.ACServerDir, "content", "tracks")
	root, err := os.OpenRoot(tracksRoot)
	if err != nil {
		return nil, false
	}
	return root, true
}

func extractSafeTrackAndLayout(r *http.Request) (string, string, bool) {
	id := extractTrackID(r)
	if id == "" {
		return "", "", false
	}
	track, layout := trackid.Split(id)
	if track == "" || track == "." || track == ".." || strings.ContainsRune(track, 0) || !isSafeSegment(track) {
		return "", "", false
	}
	if layout != "" {
		if layout == "." || layout == ".." || strings.ContainsRune(layout, 0) || !isSafeSegment(layout) {
			return "", "", false
		}
	}
	return track, layout, true
}

func openTrackPreviewFile(root *os.Root, track, layout string) (*os.File, os.FileInfo, string, string, bool) {
	if info, err := root.Lstat(track); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, "", "", false
	}
	if layout != "" {
		// 1. <track>/ui/<layout>/preview.{jpg,png,webp}
		for _, cand := range carPreviewCandidates {
			if f, info, rel, ok := openRegularFromRoot(root, track, "ui", layout, cand.name); ok {
				return f, info, rel, cand.contentType, true
			}
		}
		// 2. <track>/<layout>/ui/preview.{jpg,png,webp}
		for _, cand := range carPreviewCandidates {
			if f, info, rel, ok := openRegularFromRoot(root, track, layout, "ui", cand.name); ok {
				return f, info, rel, cand.contentType, true
			}
		}
	}
	// 3. Root fallback <track>/ui/preview.{jpg,png,webp}
	for _, cand := range carPreviewCandidates {
		if f, info, rel, ok := openRegularFromRoot(root, track, "ui", cand.name); ok {
			return f, info, rel, cand.contentType, true
		}
	}
	return nil, nil, "", "", false
}

func openTrackOutlineFile(root *os.Root, track, layout string) (*os.File, os.FileInfo, string, bool) {
	if info, err := root.Lstat(track); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, "", false
	}
	if layout != "" {
		// Do not fallback outline to root when layout != "" because root outline represents a different layout.
		if f, info, rel, ok := openRegularFromRoot(root, track, "ui", layout, "outline.png"); ok {
			return f, info, rel, true
		}
		if f, info, rel, ok := openRegularFromRoot(root, track, layout, "ui", "outline.png"); ok {
			return f, info, rel, true
		}
		return nil, nil, "", false
	}
	if f, info, rel, ok := openRegularFromRoot(root, track, "ui", "outline.png"); ok {
		return f, info, rel, true
	}
	return nil, nil, "", false
}

func (s *Server) handleTrackPreview(w http.ResponseWriter, r *http.Request) {
	track, layout, ok := extractSafeTrackAndLayout(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid track id")
		return
	}
	root, ok := s.openTracksRoot()
	if !ok {
		writeError(w, http.StatusNotFound, "track preview not found")
		return
	}
	defer root.Close()

	f, info, relPath, ct, found := openTrackPreviewFile(root, track, layout)
	if !found {
		writeError(w, http.StatusNotFound, "track preview not found")
		return
	}
	serveOpenImageFile(w, r, f, info, relPath, ct)
}

func (s *Server) handleTrackOutline(w http.ResponseWriter, r *http.Request) {
	track, layout, ok := extractSafeTrackAndLayout(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid track id")
		return
	}
	root, ok := s.openTracksRoot()
	if !ok {
		writeError(w, http.StatusNotFound, "track outline not found")
		return
	}
	defer root.Close()

	f, info, relPath, found := openTrackOutlineFile(root, track, layout)
	if !found {
		writeError(w, http.StatusNotFound, "track outline not found")
		return
	}
	serveOpenImageFile(w, r, f, info, relPath, "image/png")
}
