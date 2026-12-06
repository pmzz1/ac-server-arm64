package api

import (
	"image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"gopkg.in/ini.v1"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/trackid"
)

type MapIniData struct {
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	XOffset     float64 `json:"xOffset"`
	ZOffset     float64 `json:"zOffset"`
	ScaleFactor float64 `json:"scaleFactor"`
	Margin      float64 `json:"margin"`
}

type TrackMapResponse struct {
	TrackID  string               `json:"trackId"`
	Mode     string               `json:"mode"`
	ImageURL string               `json:"imageUrl,omitempty"`
	MapIni   *MapIniData          `json:"mapIni,omitempty"`
	Outline  []store.OutlinePoint `json:"outline"`
}

func extractTrackID(r *http.Request) string {
	if q := strings.TrimSpace(r.URL.Query().Get("id")); q != "" {
		return trackid.NormalizeID(q)
	}
	raw := chi.URLParam(r, "id")
	if unescaped, err := url.PathUnescape(raw); err == nil && unescaped != "" {
		return trackid.NormalizeID(unescaped)
	}
	return trackid.NormalizeID(raw)
}

func isSafeSegment(seg string) bool {
	if seg == "" {
		return true
	}
	if strings.Contains(seg, "..") || strings.ContainsAny(seg, `/\`) {
		return false
	}
	return true
}

func (s *Server) resolveTrackMapFiles(trackID string) (pngPath, iniPath string, ok bool) {
	if s.cfg == nil || s.cfg.ACServerDir == "" || trackID == "" {
		return "", "", false
	}
	track, layout := trackid.Split(trackID)
	if track == "" || !isSafeSegment(track) || !isSafeSegment(layout) {
		return "", "", false
	}
	base := filepath.Join(s.cfg.ACServerDir, "content", "tracks", track)
	if layout != "" {
		pngPath = filepath.Join(base, layout, "map.png")
		iniPath = filepath.Join(base, layout, "data", "map.ini")
	} else {
		pngPath = filepath.Join(base, "map.png")
		iniPath = filepath.Join(base, "data", "map.ini")
	}
	if _, err := os.Stat(pngPath); err != nil {
		return "", "", false
	}
	if _, err := os.Stat(iniPath); err != nil {
		return "", "", false
	}
	return pngPath, iniPath, true
}

func parseMapIni(iniPath, pngPath string) (*MapIniData, error) {
	f, err := ini.LoadSources(ini.LoadOptions{IgnoreInlineComment: true}, iniPath)
	if err != nil {
		return nil, err
	}
	sec := f.Section("PARAMETERS")
	data := &MapIniData{
		Width:       sec.Key("WIDTH").MustInt(0),
		Height:      sec.Key("HEIGHT").MustInt(0),
		XOffset:     sec.Key("X_OFFSET").MustFloat64(0),
		ZOffset:     sec.Key("Z_OFFSET").MustFloat64(0),
		ScaleFactor: sec.Key("SCALE_FACTOR").MustFloat64(1),
		Margin:      sec.Key("MARGIN").MustFloat64(20),
	}
	if data.Width == 0 || data.Height == 0 {
		if pf, err := os.Open(pngPath); err == nil {
			defer pf.Close()
			if cfg, err := png.DecodeConfig(pf); err == nil {
				if data.Width == 0 {
					data.Width = cfg.Width
				}
				if data.Height == 0 {
					data.Height = cfg.Height
				}
			}
		}
	}
	return data, nil
}

func (s *Server) handleTrackMap(w http.ResponseWriter, r *http.Request) {
	trackID := extractTrackID(r)
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "missing track id")
		return
	}

	if pngPath, iniPath, ok := s.resolveTrackMapFiles(trackID); ok {
		mapIni, err := parseMapIni(iniPath, pngPath)
		if err == nil {
			writeJSON(w, http.StatusOK, TrackMapResponse{
				TrackID:  trackID,
				Mode:     "image",
				ImageURL: "/api/tracks/" + url.PathEscape(trackID) + "/map.png",
				MapIni:   mapIni,
				Outline:  []store.OutlinePoint{},
			})
			return
		}
	}

	outline, err := s.store.GetTrackOutline(r.Context(), trackID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(outline) > 0 {
		writeJSON(w, http.StatusOK, TrackMapResponse{
			TrackID: trackID,
			Mode:    "outline",
			Outline: outline,
		})
		return
	}

	writeJSON(w, http.StatusOK, TrackMapResponse{
		TrackID: trackID,
		Mode:    "none",
		Outline: []store.OutlinePoint{},
	})
}

func (s *Server) handleTrackMapPNG(w http.ResponseWriter, r *http.Request) {
	trackID := extractTrackID(r)
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "missing track id")
		return
	}
	pngPath, _, ok := s.resolveTrackMapFiles(trackID)
	if !ok {
		writeError(w, http.StatusNotFound, "map.png not found")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, pngPath)
}
