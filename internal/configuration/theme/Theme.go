// Package theme manages the instance appearance independently of server settings.
package theme

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const MaxUpload = 5 * 1024 * 1024
const maxPixels = 12_000_000

var ErrInvalid = errors.New("invalid theme")
var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var imagePattern = regexp.MustCompile(`^custom-[0-9a-f]{64}$`)

type Settings struct {
	Preset             string
	BackgroundColor    string
	SurfaceColor       string
	AccentColor        string
	BackgroundImage    string
	BackgroundSize     string
	BackgroundPosition string
	BackgroundOverlay  int
}

type Preset struct {
	Name string
	Settings
}

func Presets() []Preset {
	return []Preset{
		{"Default", Settings{"default", "#212529", "#212529", "#0d6efd", "default", "cover", "center", 0}},
		{"Midnight Blue", Settings{"midnight", "#101c30", "#1d304b", "#60a5fa", "midnight", "cover", "center", 20}},
		{"Forest", Settings{"forest", "#14251d", "#203b2d", "#4ade80", "forest", "cover", "center", 20}},
		{"Burgundy", Settings{"burgundy", "#29171f", "#402630", "#e879a0", "burgundy", "cover", "center", 20}},
		{"Graphite", Settings{"graphite", "#141414", "#262626", "#b0b0b0", "graphite", "cover", "center", 20}},
	}
}

func Default() Settings { return Presets()[0].Settings }

func (s Settings) Custom() bool {
	s.Preset = Default().Preset
	return s != Default()
}

func IsCustomImage(id string) bool { return imagePattern.MatchString(id) }

func IsPreset(id string) bool {
	for _, p := range Presets() {
		if p.Preset == id {
			return true
		}
	}
	return false
}

// Luminance computes WCAG relative luminance of a validated RGB color.
func Luminance(color string) float64 {
	if !colorPattern.MatchString(color) {
		return 0
	}
	n, _ := strconv.ParseUint(color[1:], 16, 32)
	linear := func(c uint64) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(n>>16) + 0.7152*linear((n>>8)&255) + 0.0722*linear(n&255)
}

func (s Settings) AccentText() string {
	l := Luminance(s.AccentColor)
	if (l+0.05)/0.05 > 1.05/(l+0.05) {
		return "#000000"
	}
	return "#ffffff"
}

// Mix hover backgrounds away from the button text color to preserve contrast.
func (s Settings) AccentHoverMix() string {
	if s.AccentText() == "#000000" {
		return "#ffffff"
	}
	return "#000000"
}

func (s Settings) AccentLink() string {
	a, b := Luminance(s.AccentColor), Luminance(s.SurfaceColor)
	if (math.Max(a,b)+0.05)/(math.Min(a,b)+0.05) >= 4.5 {
		return s.AccentColor
	}
	return "#ffffff"
}

func Normalize(s Settings) (Settings, error) {
	if !IsPreset(s.Preset) {
		return s, fmt.Errorf("%w: unknown preset", ErrInvalid)
	}
	for _, c := range []*string{&s.BackgroundColor, &s.SurfaceColor, &s.AccentColor} {
		if !colorPattern.MatchString(*c) {
			return s, fmt.Errorf("%w: colors must be #RRGGBB", ErrInvalid)
		}
		*c = strings.ToLower(*c)
	}
	if 1.05/(Luminance(s.BackgroundColor)+0.05) < 4.5 || 1.05/(Luminance(s.SurfaceColor)+0.05) < 4.5 {
		return s, fmt.Errorf("%w: background and surface must contrast with white text (4.5:1)", ErrInvalid)
	}
	if s.BackgroundImage != "none" && !IsPreset(s.BackgroundImage) && !IsCustomImage(s.BackgroundImage) {
		return s, fmt.Errorf("%w: unknown background image", ErrInvalid)
	}
	if s.BackgroundSize != "cover" && s.BackgroundSize != "contain" {
		return s, fmt.Errorf("%w: invalid background size", ErrInvalid)
	}
	if s.BackgroundPosition != "center" && s.BackgroundPosition != "top" && s.BackgroundPosition != "bottom" {
		return s, fmt.Errorf("%w: invalid background position", ErrInvalid)
	}
	if s.BackgroundOverlay < 0 || s.BackgroundOverlay > 100 {
		return s, fmt.Errorf("%w: overlay must be between 0 and 100", ErrInvalid)
	}
	return s, nil
}

type Store struct {
	mu sync.RWMutex
	dir string
	active Settings
}

// Open falls back to the original appearance if the file is absent or invalid.
// The caller should report any returned error; the default store remains usable.
func Open(dir string) (*Store, error) {
	s := &Store{dir: dir, active: Default()}
	f, err := os.Open(filepath.Join(dir, "theme.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 64*1024+1))
	if err != nil || len(data) > 64*1024 {
		return s, errors.New("cannot read theme settings")
	}
	var next Settings
	if err := json.Unmarshal(data, &next); err != nil {
		return s, err
	}
	next, err = Normalize(next)
	if err != nil {
		return s, err
	}
	if IsCustomImage(next.BackgroundImage) {
		info, err := os.Lstat(s.imagePath(next.BackgroundImage))
		if err != nil || !info.Mode().IsRegular() {
			return s, errors.New("theme background is missing")
		}
	}
	s.active = next
	return s, nil
}

func (s *Store) Current() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active
}

func (s *Store) imagePath(id string) string {
	return filepath.Join(s.dir, "theme-backgrounds", id+".jpg")
}

// PrepareImage accepts only raster JPEG/PNG, limits decoded dimensions and strips metadata.
func PrepareImage(data []byte) ([]byte, string, error) {
	if len(data) == 0 || len(data) > MaxUpload {
		return nil, "", fmt.Errorf("%w: image must be at most 5 MiB", ErrInvalid)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width <= 0 || cfg.Height <= 0 ||
		cfg.Width > maxPixels || cfg.Height > maxPixels/cfg.Width {
		return nil, "", fmt.Errorf("%w: expected JPEG or PNG, at most 12 megapixels", ErrInvalid)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return nil, "", fmt.Errorf("%w: cannot decode image", ErrInvalid)
	}
	// Flatten transparency onto black and encode a safe local JPEG.
	rgb := image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
	draw.Draw(rgb, rgb.Bounds(), image.Black, image.Point{}, draw.Src)
	draw.Draw(rgb, rgb.Bounds(), img, img.Bounds().Min, draw.Over)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, rgb, &jpeg.Options{Quality: 85}); err != nil {
		return nil, "", fmt.Errorf("%w: cannot encode image", ErrInvalid)
	}
	return out.Bytes(), fmt.Sprintf("custom-%x", sha256.Sum256(out.Bytes())), nil
}

// Save serializes changes. The active settings change only after successful atomic persistence.
func (s *Store) Save(next Settings, upload []byte) error {
	var imageData []byte
	if next.BackgroundImage == "upload" {
		var err error
		imageData, next.BackgroundImage, err = PrepareImage(upload)
		if err != nil {
			return err
		}
	} else if len(upload) > 0 {
		return fmt.Errorf("%w: select upload to replace the background", ErrInvalid)
	}
	next, err := Normalize(next)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.active.BackgroundImage
	if IsCustomImage(next.BackgroundImage) && len(imageData) == 0 {
		info, err := os.Lstat(s.imagePath(next.BackgroundImage))
		if next.BackgroundImage != old || err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%w: unknown or missing custom background", ErrInvalid)
		}
	}
	created := false
	if len(imageData) > 0 {
		path := s.imagePath(next.BackgroundImage)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err := atomicWrite(path, imageData); err != nil {
			return err
		}
		created = next.BackgroundImage != old
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = atomicWrite(filepath.Join(s.dir, "theme.json"), append(data, '\n'))
	}
	if err != nil {
		if created {
			_ = os.Remove(s.imagePath(next.BackgroundImage))
		}
		return err
	}
	s.active = next
	if IsCustomImage(old) && old != next.BackgroundImage {
		_ = os.Remove(s.imagePath(old))
	}
	return nil
}

// Background returns only the currently configured custom image, never arbitrary files.
func (s *Store) Background(id string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !IsCustomImage(id) || id != s.active.BackgroundImage {
		return nil, os.ErrNotExist
	}
	path := s.imagePath(id)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(path)
}

func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".theme-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
