package admin

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxChunkSize = 32 * 1024 * 1024 // 32MB

type carSpecs struct {
	BHP          string `json:"bhp,omitempty"`
	Torque       string `json:"torque,omitempty"`
	Weight       string `json:"weight,omitempty"`
	TopSpeed     string `json:"topSpeed,omitempty"`
	Acceleration string `json:"acceleration,omitempty"`
	PwRatio      string `json:"pwratio,omitempty"`
}

func (s carSpecs) isEmpty() bool {
	return strings.TrimSpace(s.BHP) == "" &&
		strings.TrimSpace(s.Torque) == "" &&
		strings.TrimSpace(s.Weight) == "" &&
		strings.TrimSpace(s.TopSpeed) == "" &&
		strings.TrimSpace(s.Acceleration) == "" &&
		strings.TrimSpace(s.PwRatio) == ""
}

type contentCar struct {
	Model      string    `json:"model"`
	Name       string    `json:"name"`
	Brand      string    `json:"brand"`
	Class      string    `json:"class,omitempty"`
	Specs      *carSpecs `json:"specs,omitempty"`
	Skins      []string  `json:"skins"`
	HasDataAcd bool      `json:"hasDataAcd"`
	HasPreview bool      `json:"hasPreview"`
	HasBadge   bool      `json:"hasBadge"`
}

type contentTrack struct {
	ID         string `json:"id"`
	Track      string `json:"track"`
	Layout     string `json:"layout"`
	Name       string `json:"name"`
	Country    string `json:"country,omitempty"`
	City       string `json:"city,omitempty"`
	LengthM    int    `json:"lengthM"`
	Pitboxes   int    `json:"pitboxes,omitempty"`
	Run        string `json:"run,omitempty"`
	HasMap     bool   `json:"hasMap"`
	HasPreview bool   `json:"hasPreview"`
	HasOutline bool   `json:"hasOutline"`
	Ready      bool   `json:"ready"`
}

type contentResponse struct {
	Cars   []contentCar   `json:"cars"`
	Tracks []contentTrack `json:"tracks"`
}

type uiCarJSON struct {
	Name  any             `json:"name"`
	Brand any             `json:"brand"`
	Class any             `json:"class"`
	Specs json.RawMessage `json:"specs"`
}

func flexJSONString(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case json.Number:
		return strings.TrimSpace(val.String())
	case float64:
		return strings.TrimSpace(strconv.FormatFloat(val, 'f', -1, 64))
	case int:
		return strconv.Itoa(val)
	default:
		return ""
	}
}

func parseCarSpecs(raw json.RawMessage) *carSpecs {
	if len(raw) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || len(obj) == 0 {
		return nil
	}
	var sp carSpecs
	for k, v := range obj {
		s := flexJSONString(v)
		if s == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "bhp":
			sp.BHP = s
		case "torque":
			sp.Torque = s
		case "weight":
			sp.Weight = s
		case "topspeed":
			sp.TopSpeed = s
		case "acceleration":
			sp.Acceleration = s
		case "pwratio":
			sp.PwRatio = s
		}
	}
	if sp.isEmpty() {
		return nil
	}
	return &sp
}

type uiTrackJSON struct {
	Name     any `json:"name"`
	Country  any `json:"country"`
	City     any `json:"city"`
	Length   any `json:"length"`
	Pitboxes any `json:"pitboxes"`
	Run      any `json:"run"`
}

func (m *Manager) handleGetContent(w http.ResponseWriter, r *http.Request) {
	cars := scanCars(filepath.Join(m.cfg.ACServerDir, "content", "cars"))
	tracks := scanTracks(filepath.Join(m.cfg.ACServerDir, "content", "tracks"))
	writeJSON(w, http.StatusOK, contentResponse{
		Cars:   cars,
		Tracks: tracks,
	})
}

func scanCars(carsDir string) []contentCar {
	result := make([]contentCar, 0)
	entries, err := os.ReadDir(carsDir)
	if err != nil {
		return result
	}

	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		model := ent.Name()
		carDir := filepath.Join(carsDir, model)

		car := contentCar{
			Model:      model,
			Name:       model,
			Brand:      "",
			Skins:      make([]string, 0),
			HasDataAcd: fileExists(filepath.Join(carDir, "data.acd")),
			HasBadge:   regularFileNoSymlink(carDir, "ui", "badge.png"),
		}

		var meta uiCarJSON
		if err := readACJSON(filepath.Join(carDir, "ui", "ui_car.json"), &meta); err == nil {
			if n := flexJSONString(meta.Name); n != "" {
				car.Name = n
			}
			car.Brand = flexJSONString(meta.Brand)
			car.Class = flexJSONString(meta.Class)
			car.Specs = parseCarSpecs(meta.Specs)
		}

		if skinEntries, err := os.ReadDir(filepath.Join(carDir, "skins")); err == nil {
			for _, s := range skinEntries {
				if s.IsDir() && !strings.HasPrefix(s.Name(), ".") {
					car.Skins = append(car.Skins, s.Name())
				}
			}
			sort.Strings(car.Skins)
		}
		car.HasPreview = hasCarPreview(carDir, car.Skins)

		result = append(result, car)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Model < result[j].Model })
	return result
}

var nonLayoutTrackDirs = map[string]bool{
	"data":      true,
	"ui":        true,
	"ai":        true,
	"skins":     true,
	"extension": true,
	"texture":   true,
	"textures":  true,
	"sfx":       true,
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

var previewFileNames = []string{"preview.jpg", "preview.png", "preview.webp"}

func regularFileNoSymlink(baseDir string, relParts ...string) bool {
	if info, err := os.Lstat(baseDir); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	cur := baseDir
	for i, part := range relParts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		if i < len(relParts)-1 {
			if !info.IsDir() {
				return false
			}
		} else if !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

func hasCarPreview(carDir string, sortedSkins []string) bool {
	for _, name := range previewFileNames {
		if regularFileNoSymlink(carDir, "ui", name) {
			return true
		}
	}
	for _, skin := range sortedSkins {
		for _, name := range previewFileNames {
			if regularFileNoSymlink(carDir, "skins", skin, name) {
				return true
			}
		}
	}
	return false
}

func scanTracks(tracksDir string) []contentTrack {
	result := make([]contentTrack, 0)
	entries, err := os.ReadDir(tracksDir)
	if err != nil {
		return result
	}

	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		trackName := ent.Name()
		trackDir := filepath.Join(tracksDir, trackName)

		layoutSet := make(map[string]struct{})
		if subEntries, err := os.ReadDir(trackDir); err == nil {
			for _, sub := range subEntries {
				name := sub.Name()
				if strings.HasPrefix(name, ".") {
					continue
				}
				if !sub.IsDir() {
					// 1. Scan models_<layout>.ini in track root directory.
					if strings.HasPrefix(name, "models_") && strings.HasSuffix(name, ".ini") && len(name) > len("models_.ini") {
						layout := strings.TrimSuffix(strings.TrimPrefix(name, "models_"), ".ini")
						if layout != "" && isSafePathSegment(layout) {
							layoutSet[layout] = struct{}{}
						}
					}
					continue
				}
				// 2. Scan subdirectories that contain a data/ subdirectory and are not excluded.
				if nonLayoutTrackDirs[strings.ToLower(name)] {
					continue
				}
				if dirExists(filepath.Join(trackDir, name, "data")) {
					layoutSet[name] = struct{}{}
				}
			}
		}

		// 3. Sorted union of discovered layouts.
		layouts := make([]string, 0, len(layoutSet))
		for l := range layoutSet {
			layouts = append(layouts, l)
		}
		sort.Strings(layouts)

		for _, layout := range layouts {
			uiPath := filepath.Join(trackDir, layout, "ui", "ui_track.json")
			if !fileExists(uiPath) {
				altUI := filepath.Join(trackDir, "ui", layout, "ui_track.json")
				if fileExists(altUI) {
					uiPath = altUI
				} else {
					uiPath = ""
				}
			}
			mapPath := filepath.Join(trackDir, layout, "map.png")
			if !fileExists(mapPath) {
				mapPath = filepath.Join(trackDir, "map.png")
			}
			ready := fileExists(filepath.Join(trackDir, layout, "data", "surfaces.ini"))
			result = append(result, buildTrackEntry(trackDir, trackName, layout, uiPath, mapPath, ready))
		}

		// Default (no-layout) entry if root models.ini or data/surfaces.ini exists,
		// or fallback ready=false entry if no layout and no root data exist.
		hasRootModels := fileExists(filepath.Join(trackDir, "models.ini"))
		hasRootSurfaces := fileExists(filepath.Join(trackDir, "data", "surfaces.ini"))
		if hasRootModels || hasRootSurfaces || len(layouts) == 0 {
			uiPath := filepath.Join(trackDir, "ui", "ui_track.json")
			if !fileExists(uiPath) {
				uiPath = ""
			}
			result = append(result, buildTrackEntry(trackDir, trackName, "", uiPath, filepath.Join(trackDir, "map.png"), hasRootSurfaces))
		}
	}

	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func hasTrackPreview(trackDir, layout string) bool {
	if layout != "" {
		for _, name := range previewFileNames {
			if regularFileNoSymlink(trackDir, "ui", layout, name) ||
				regularFileNoSymlink(trackDir, layout, "ui", name) {
				return true
			}
		}
	}
	for _, name := range previewFileNames {
		if regularFileNoSymlink(trackDir, "ui", name) {
			return true
		}
	}
	return false
}

func hasTrackOutline(trackDir, layout string) bool {
	if layout != "" {
		return regularFileNoSymlink(trackDir, "ui", layout, "outline.png") ||
			regularFileNoSymlink(trackDir, layout, "ui", "outline.png")
	}
	return regularFileNoSymlink(trackDir, "ui", "outline.png")
}

func buildTrackEntry(trackDir, trackName, layout, uiPath, mapPath string, ready bool) contentTrack {
	id := trackName
	displayName := trackName
	if layout != "" {
		id = trackName + "|" + layout
		displayName = trackName + " (" + layout + ")"
	}
	lengthM := 0
	pitboxes := 0
	country := ""
	city := ""
	runDir := ""
	if uiPath != "" {
		var meta uiTrackJSON
		if err := readACJSON(uiPath, &meta); err == nil {
			if n := flexJSONString(meta.Name); n != "" {
				displayName = n
			}
			country = flexJSONString(meta.Country)
			city = flexJSONString(meta.City)
			runDir = flexJSONString(meta.Run)
			lengthM = parseLengthMeters(meta.Length)
			pitboxes = parsePositiveInt(meta.Pitboxes)
		}
	}
	return contentTrack{
		ID:         id,
		Track:      trackName,
		Layout:     layout,
		Name:       displayName,
		Country:    country,
		City:       city,
		LengthM:    lengthM,
		Pitboxes:   pitboxes,
		Run:        runDir,
		HasMap:     fileExists(mapPath),
		HasPreview: hasTrackPreview(trackDir, layout),
		HasOutline: hasTrackOutline(trackDir, layout),
		Ready:      ready,
	}
}

func parseLengthMeters(v any) int {
	switch val := v.(type) {
	case float64:
		if val <= 0 {
			return 0
		}
		return int(val)
	case int:
		if val <= 0 {
			return 0
		}
		return val
	case string:
		raw := strings.TrimSpace(val)
		if raw == "" || strings.HasPrefix(raw, "-") {
			return 0
		}
		low := strings.ToLower(raw)
		isKm := strings.Contains(low, "km")
		var numBuf strings.Builder
		seenDot := false
		for _, r := range raw {
			if r >= '0' && r <= '9' {
				numBuf.WriteRune(r)
			} else if r == '.' && !seenDot && numBuf.Len() > 0 {
				seenDot = true
				numBuf.WriteRune(r)
			} else if numBuf.Len() > 0 {
				break
			}
		}
		if numBuf.Len() > 0 {
			f, err := strconv.ParseFloat(numBuf.String(), 64)
			if err != nil || f <= 0 {
				return 0
			}
			if isKm {
				return int(f*1000 + 0.5)
			}
			return int(f + 0.5)
		}
	}
	return 0
}

func parsePositiveInt(v any) int {
	switch val := v.(type) {
	case float64:
		if val <= 0 {
			return 0
		}
		return int(val)
	case int:
		if val <= 0 {
			return 0
		}
		return val
	case string:
		raw := strings.TrimSpace(val)
		if raw == "" || strings.HasPrefix(raw, "-") {
			return 0
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return 0
		}
		return n
	}
	return 0
}

func readACJSON(p string, dst any) error {
	raw, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(raw, dst); err == nil {
		return nil
	}
	// AC ui_*.json files frequently contain raw newlines/tabs inside description strings.
	var sanitized strings.Builder
	sanitized.Grow(len(raw))
	for _, b := range raw {
		if b < 0x20 && b != '\n' && b != '\r' && b != '\t' {
			continue
		}
		if b == '\n' || b == '\r' || b == '\t' {
			sanitized.WriteByte(' ')
			continue
		}
		sanitized.WriteByte(b)
	}
	return json.Unmarshal([]byte(sanitized.String()), dst)
}

type uploadSession struct {
	mu            sync.Mutex
	activeWriters int
	finalizing    bool
	id            string
	filename      string
	kind          string
	expectedSize  int64
	dir           string
	chunks        map[int]int64
	receivedBytes int64
}

type uploadManager struct {
	baseDir string
	mu      sync.Mutex
	uploads map[string]*uploadSession
}

func newUploadManager(baseDir string) *uploadManager {
	return &uploadManager{
		baseDir: baseDir,
		uploads: make(map[string]*uploadSession),
	}
}

type uploadInitRequest struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	Kind     string `json:"kind"`
}

func (m *Manager) handleUploadInit(w http.ResponseWriter, r *http.Request) {
	var req uploadInitRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.Filename = filepath.Base(strings.TrimSpace(req.Filename))
	if req.Filename == "" || req.Filename == "." || req.Filename == ".." {
		writeError(w, http.StatusBadRequest, "filename is required")
		return
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = "auto"
	}
	if kind != "auto" && kind != "car" && kind != "track" {
		writeError(w, http.StatusBadRequest, "kind must be auto, car, or track")
		return
	}

	id := uuid.NewString()
	sessDir := filepath.Join(m.uploads.baseDir, id)
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create upload directory")
		return
	}

	m.uploads.mu.Lock()
	m.uploads.uploads[id] = &uploadSession{
		id:           id,
		filename:     req.Filename,
		kind:         kind,
		expectedSize: req.Size,
		dir:          sessDir,
		chunks:       make(map[int]int64),
	}
	m.uploads.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"uploadId":  id,
		"chunkSize": maxChunkSize,
	})
}

func (m *Manager) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	uploadID := strings.TrimSpace(r.URL.Query().Get("uploadId"))
	indexStr := strings.TrimSpace(r.URL.Query().Get("index"))
	if uploadID == "" || indexStr == "" {
		writeError(w, http.StatusBadRequest, "uploadId and index are required")
		return
	}
	index, err := strconv.Atoi(indexStr)
	if err != nil || index < 0 {
		writeError(w, http.StatusBadRequest, "invalid chunk index")
		return
	}

	m.uploads.mu.Lock()
	sess, ok := m.uploads.uploads[uploadID]
	if ok {
		sess.mu.Lock()
		if sess.finalizing {
			sess.mu.Unlock()
			m.uploads.mu.Unlock()
			writeError(w, http.StatusConflict, "upload session is already finalizing")
			return
		}
		sess.activeWriters++
		sess.mu.Unlock()
	}
	m.uploads.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "upload session not found")
		return
	}
	defer func() {
		sess.mu.Lock()
		sess.activeWriters--
		sess.mu.Unlock()
	}()

	var src io.Reader
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxChunkSize+(2<<20))
		if err := r.ParseMultipartForm(maxChunkSize + (1 << 20)); err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart chunk")
			return
		}
		file, _, err := r.FormFile("chunk")
		if err != nil {
			writeError(w, http.StatusBadRequest, "missing chunk field")
			return
		}
		defer file.Close()
		src = file
	} else {
		src = r.Body
	}

	tmpPath := filepath.Join(sess.dir, fmt.Sprintf("chunk_%06d_%s.tmp", index, uuid.NewString()))
	out, err := os.Create(tmpPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store chunk")
		return
	}

	n, copyErr := io.Copy(out, io.LimitReader(src, maxChunkSize+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		writeError(w, http.StatusInternalServerError, "failed to write chunk")
		return
	}
	if n > maxChunkSize {
		_ = os.Remove(tmpPath)
		writeError(w, http.StatusRequestEntityTooLarge, "chunk exceeds 32MB limit")
		return
	}

	chunkPath := filepath.Join(sess.dir, fmt.Sprintf("chunk_%06d", index))
	sess.mu.Lock()
	if sess.finalizing {
		sess.mu.Unlock()
		_ = os.Remove(tmpPath)
		writeError(w, http.StatusConflict, "upload session is already finalizing")
		return
	}
	if err := os.Rename(tmpPath, chunkPath); err != nil {
		sess.mu.Unlock()
		_ = os.Remove(tmpPath)
		writeError(w, http.StatusInternalServerError, "failed to publish chunk")
		return
	}
	if prev, existed := sess.chunks[index]; existed {
		sess.receivedBytes -= prev
	}
	sess.chunks[index] = n
	sess.receivedBytes += n
	total := sess.receivedBytes
	sess.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]int64{
		"receivedBytes": total,
	})
}

type uploadCompleteRequest struct {
	UploadID string `json:"uploadId"`
}

func (m *Manager) handleUploadComplete(w http.ResponseWriter, r *http.Request) {
	var req uploadCompleteRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.UploadID) == "" {
		writeError(w, http.StatusBadRequest, "uploadId is required")
		return
	}

	m.uploads.mu.Lock()
	sess, ok := m.uploads.uploads[req.UploadID]
	if !ok {
		m.uploads.mu.Unlock()
		writeError(w, http.StatusNotFound, "upload session not found")
		return
	}
	sess.mu.Lock()
	if sess.finalizing || sess.activeWriters > 0 {
		sess.mu.Unlock()
		m.uploads.mu.Unlock()
		writeError(w, http.StatusConflict, "chunks are still uploading")
		return
	}
	if len(sess.chunks) == 0 {
		sess.mu.Unlock()
		m.uploads.mu.Unlock()
		writeError(w, http.StatusBadRequest, "no chunks uploaded")
		return
	}
	indices := make([]int, 0, len(sess.chunks))
	for idx := range sess.chunks {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	for i, idx := range indices {
		if idx != i {
			sess.mu.Unlock()
			m.uploads.mu.Unlock()
			writeError(w, http.StatusBadRequest, fmt.Sprintf("missing chunk index %d", i))
			return
		}
	}
	if sess.expectedSize > 0 && sess.receivedBytes != sess.expectedSize {
		got := sess.receivedBytes
		want := sess.expectedSize
		sess.mu.Unlock()
		m.uploads.mu.Unlock()
		writeError(w, http.StatusBadRequest, fmt.Sprintf("uploaded size mismatch: got %d, expected %d", got, want))
		return
	}
	sess.finalizing = true
	delete(m.uploads.uploads, req.UploadID)
	sess.mu.Unlock()
	m.uploads.mu.Unlock()

	defer os.RemoveAll(sess.dir)

	archivePath := filepath.Join(sess.dir, "archive.zip")
	if err := mergeChunks(sess.dir, indices, archivePath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	kind, installed, err := extractContentArchive(archivePath, sess.filename, sess.kind, m.cfg.ACServerDir)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"kind":      kind,
		"installed": installed,
	})
}

func mergeChunks(dir string, indices []int, dstPath string) error {
	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer dst.Close()

	for _, idx := range indices {
		cp := filepath.Join(dir, fmt.Sprintf("chunk_%06d", idx))
		f, err := os.Open(cp)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(dst, f)
		_ = f.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return dst.Sync()
}

type zipValidatedEntry struct {
	file *zip.File
	norm string
}

func extractContentArchive(archivePath, origFilename, requestedKind, acServerDir string) (string, []string, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	defer zr.Close()

	entries := make([]zipValidatedEntry, 0, len(zr.File))
	for _, f := range zr.File {
		norm, err := validateZipEntryPath(f)
		if err != nil {
			return "", nil, err
		}
		if norm == "" {
			continue
		}
		entries = append(entries, zipValidatedEntry{file: f, norm: norm})
	}
	if len(entries) == 0 {
		return "", nil, errors.New("empty zip archive")
	}

	detectedKind := requestedKind
	if detectedKind == "" || detectedKind == "auto" {
		detectedKind = detectZipContentKind(entries)
		if detectedKind == "" {
			return "", nil, errors.New("unable to detect content kind (car or track) from archive")
		}
	}

	// Determine path transformation:
	// 1. content/cars/<id>/... or content/tracks/<id>/... -> strip "content/cars/" or "content/tracks/"
	// 2. Root-level ui/ui_car.json or ui/ui_track.json or data.acd or models.ini -> wrap in <baseFilename>/
	// 3. Otherwise <id>/... -> extract directly into content/<cars|tracks>/
	prefixToStrip := ""
	if detectedKind == "car" && allOrSomeHavePrefix(entries, "content/cars/") {
		prefixToStrip = "content/cars/"
	} else if detectedKind == "track" && allOrSomeHavePrefix(entries, "content/tracks/") {
		prefixToStrip = "content/tracks/"
	}

	wrapInFolder := ""
	if prefixToStrip == "" && hasRootContentFiles(entries) {
		base := strings.TrimSuffix(origFilename, filepath.Ext(origFilename))
		base = sanitizeContentID(base)
		if base == "" {
			return "", nil, errors.New("cannot infer content folder name from filename")
		}
		wrapInFolder = base
	}

	destRoot := filepath.Join(acServerDir, "content", detectedKind+"s")
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return "", nil, fmt.Errorf("create content root: %w", err)
	}
	destRootAbs, err := filepath.Abs(destRoot)
	if err != nil {
		return "", nil, err
	}

	installedSet := make(map[string]struct{})
	for _, ent := range entries {
		rel := ent.norm
		if prefixToStrip != "" {
			if !strings.HasPrefix(rel, prefixToStrip) {
				continue
			}
			rel = strings.TrimPrefix(rel, prefixToStrip)
			if rel == "" {
				continue
			}
		} else if wrapInFolder != "" {
			rel = path.Join(wrapInFolder, rel)
		}

		parts := strings.Split(rel, "/")
		if len(parts) > 0 && parts[0] != "" {
			installedSet[parts[0]] = struct{}{}
		}

		targetPath := filepath.Join(destRootAbs, filepath.FromSlash(rel))
		targetAbs, err := filepath.Abs(targetPath)
		if err != nil {
			return "", nil, err
		}
		relCheck, err := filepath.Rel(destRootAbs, targetAbs)
		if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
			return "", nil, fmt.Errorf("unsafe zip entry path: %s", ent.file.Name)
		}

		if ent.file.FileInfo().IsDir() {
			if err := os.MkdirAll(targetAbs, 0o755); err != nil {
				return "", nil, err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(targetAbs), 0o755); err != nil {
			return "", nil, err
		}
		rc, err := ent.file.Open()
		if err != nil {
			return "", nil, err
		}
		out, err := os.OpenFile(targetAbs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return "", nil, err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 2<<30))
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return "", nil, copyErr
		}
		if closeErr != nil {
			return "", nil, closeErr
		}
	}

	installed := make([]string, 0, len(installedSet))
	for k := range installedSet {
		installed = append(installed, k)
	}
	sort.Strings(installed)
	return detectedKind, installed, nil
}

func validateZipEntryPath(f *zip.File) (string, error) {
	if f.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("symlinks are not allowed in archive: %s", f.Name)
	}
	raw := strings.ReplaceAll(f.Name, "\\", "/")
	if raw == "" {
		return "", nil
	}
	if strings.HasPrefix(raw, "/") || filepath.IsAbs(f.Name) {
		return "", fmt.Errorf("zip-slip absolute path rejected: %s", f.Name)
	}
	if len(raw) >= 2 && raw[1] == ':' {
		return "", fmt.Errorf("zip-slip drive path rejected: %s", f.Name)
	}
	if strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("invalid null byte in path: %s", f.Name)
	}

	segments := strings.Split(raw, "/")
	cleanSegs := make([]string, 0, len(segments))
	for _, seg := range segments {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", fmt.Errorf("zip-slip path traversal rejected: %s", f.Name)
		}
		cleanSegs = append(cleanSegs, seg)
	}
	return strings.Join(cleanSegs, "/"), nil
}

func detectZipContentKind(entries []zipValidatedEntry) string {
	for _, e := range entries {
		low := strings.ToLower(e.norm)
		if low == "ui/ui_car.json" || strings.HasSuffix(low, "/ui/ui_car.json") ||
			low == "data.acd" || strings.HasSuffix(low, "/data.acd") {
			return "car"
		}
		if low == "ui/ui_track.json" || strings.HasSuffix(low, "/ui/ui_track.json") ||
			low == "models.ini" || strings.HasSuffix(low, "/models.ini") {
			return "track"
		}
	}
	return ""
}

func allOrSomeHavePrefix(entries []zipValidatedEntry, prefix string) bool {
	for _, e := range entries {
		if strings.HasPrefix(e.norm, prefix) && len(e.norm) > len(prefix) {
			return true
		}
	}
	return false
}

func hasRootContentFiles(entries []zipValidatedEntry) bool {
	for _, e := range entries {
		low := strings.ToLower(e.norm)
		if low == "ui/ui_car.json" || low == "ui/ui_track.json" || low == "data.acd" || low == "models.ini" {
			return true
		}
	}
	return false
}

func sanitizeContentID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || s == "." || s == ".." {
		return ""
	}
	s = strings.ReplaceAll(s, "/", "_")
	s = strings.ReplaceAll(s, "\\", "_")
	s = strings.ReplaceAll(s, "..", "_")
	return s
}

func isSafePathSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." {
		return false
	}
	if strings.ContainsAny(seg, `/\`) || strings.ContainsRune(seg, 0) {
		return false
	}
	if strings.Contains(seg, "..") {
		return false
	}
	return true
}

func (m *Manager) handleDeleteContent(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	id := chi.URLParam(r, "id")
	if kind != "car" && kind != "track" {
		writeError(w, http.StatusBadRequest, "kind must be car or track")
		return
	}

	baseDir := filepath.Join(m.cfg.ACServerDir, "content", kind+"s")
	baseAbs, err := filepath.Abs(baseDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var targetPath string
	if kind == "track" && strings.Contains(id, "|") {
		parts := strings.Split(id, "|")
		if len(parts) != 2 || !isSafePathSegment(parts[0]) || !isSafePathSegment(parts[1]) {
			writeError(w, http.StatusBadRequest, "invalid track id")
			return
		}
		targetPath = filepath.Join(baseAbs, parts[0], parts[1])
	} else {
		if !isSafePathSegment(id) {
			writeError(w, http.StatusBadRequest, "invalid content id")
			return
		}
		targetPath = filepath.Join(baseAbs, id)
	}

	targetAbs, err := filepath.Abs(targetPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid path")
		return
	}
	rel, err := filepath.Rel(baseAbs, targetAbs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		writeError(w, http.StatusBadRequest, "path traversal rejected")
		return
	}

	if _, err := os.Stat(targetAbs); os.IsNotExist(err) {
		writeError(w, http.StatusNotFound, "content not found")
		return
	}
	if err := os.RemoveAll(targetAbs); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
