package webserver

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/theme"
	"github.com/forceu/gokapi/internal/helper"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/authentication"
	"github.com/forceu/gokapi/internal/webserver/authentication/csrftoken"
)

var themeStore atomic.Pointer[theme.Store]

func loadTheme() {
	store, err := theme.Open(filepath.Dir(configuration.GetEnvironment().ConfigPath))
	if err != nil {
		log.Printf("Unable to load appearance settings; using default: %v", err)
	}
	themeStore.Store(store)
}

func currentTheme() theme.Settings {
	if store := themeStore.Load(); store != nil {
		return store.Current()
	}
	return theme.Default()
}

func registerThemeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/theme.css", serveThemeCSS)
	mux.HandleFunc("/theme/background/{id}", serveThemeBackground)
}

func serveThemeCSS(w http.ResponseWriter, r *http.Request) {
	addNoCacheHeader(w)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s := currentTheme()
	background := "none"
	if s.BackgroundImage == "none" {
		s.BackgroundOverlay = 0
	} else {
		background = fmt.Sprintf("url(\"./theme/background/%s\")", s.BackgroundImage)
	}
	// All interpolated values are either strict RGB colors, fixed enum values or a validated content hash.
	rules, err := staticFolderEmbedded.ReadFile("web/static/assets/themes/rules.css")
	if err != nil {
		http.Error(w, "Unable to load theme", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodHead {
		return
	}
	fmt.Fprintf(w, ":root { --gokapi-background: %s; --gokapi-surface: %s; --gokapi-accent: %s; --gokapi-accent-text: %s; --gokapi-accent-hover-mix: %s; --gokapi-accent-link: %s; --gokapi-background-image: %s; --gokapi-background-size: %s; --gokapi-background-position: %s; --gokapi-overlay: %d%%; }\n",
		s.BackgroundColor, s.SurfaceColor, s.AccentColor, s.AccentText(), s.AccentHoverMix(), s.AccentLink(), background, s.BackgroundSize, s.BackgroundPosition, s.BackgroundOverlay)
	_, _ = w.Write(rules)
}

func serveThemeBackground(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := r.PathValue("id")
	var data []byte
	var err error
	contentType := "image/jpeg"
	cache := "public, max-age=3600"
	switch {
	case id == "default":
		data, err = staticFolderEmbedded.ReadFile("web/static/assets/background.jpg")
	case theme.IsPreset(id):
		data, err = staticFolderEmbedded.ReadFile("web/static/assets/themes/"+id+".svg")
		contentType = "image/svg+xml"
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	case theme.IsCustomImage(id):
		store := themeStore.Load()
		if store == nil {
			http.NotFound(w,r)
			return
		}
		data, err = store.Background(id)
		cache = "public, max-age=31536000, immutable"
	default:
		err = os.ErrNotExist
	}
	if err != nil {
		addNoCacheHeader(w)
		http.NotFound(w,r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

type appearanceView struct {
	*AdminView
	Theme theme.Settings
	Presets []theme.Preset
	CustomImage bool
	CsrfToken string
	Error string
	Saved bool
}

func renderAppearance(w http.ResponseWriter, r *http.Request, user models.User, message string, status int) {
	s := currentTheme()
	view := appearanceView{
		AdminView: (&AdminView{}).convertGlobalConfig(ViewAppearance,user),
		Theme: s, Presets: theme.Presets(),
		CustomImage: theme.IsCustomImage(s.BackgroundImage),
		CsrfToken: csrftoken.Generate(w,csrftoken.TypeAppearance),
		Error: message, Saved: message == "" && r.URL.Query().Get("saved") == "1",
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	helper.CheckIgnoreTimeout(templateFolder.ExecuteTemplate(w,"appearance",view))
}

func showAppearance(w http.ResponseWriter,r *http.Request) {
	user,err := authentication.GetUserFromRequest(r)
	if err != nil || !user.IsSuperAdmin() || configuration.Get().Authentication.Method == models.AuthenticationDisabled {
		http.Error(w,"Forbidden",http.StatusForbidden)
		return
	}
	switch r.Method {
	case http.MethodGet:
		renderAppearance(w,r,user,"",http.StatusOK)
	case http.MethodPost:
		saveAppearance(w,r,user)
	default:
		w.Header().Set("Allow","GET, POST")
		http.Error(w,"Method not allowed",http.StatusMethodNotAllowed)
	}
}

func saveAppearance(w http.ResponseWriter,r *http.Request,user models.User) {
	r.Body = http.MaxBytesReader(w,r.Body,theme.MaxUpload+64*1024)
	if err := r.ParseMultipartForm(256*1024); err != nil {
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		renderAppearance(w,r,user,"Invalid form or image exceeds 5 MiB.",http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()
	if !csrftoken.IsValid(r,csrftoken.TypeAppearance,r.PostForm.Get("csrf-token")) {
		renderAppearance(w,r,user,"Expired or invalid form. Try again.",http.StatusBadRequest)
		return
	}
	var next theme.Settings
	var upload []byte
	switch r.PostForm.Get("action") {
	case "reset":
		next = theme.Default()
	case "save":
		overlay,err := strconv.Atoi(r.PostForm.Get("overlay"))
		if err != nil {
			renderAppearance(w,r,user,"Invalid overlay.",http.StatusBadRequest)
			return
		}
		next = theme.Settings{
			Preset:r.PostForm.Get("preset"), BackgroundColor:r.PostForm.Get("background"),
			SurfaceColor:r.PostForm.Get("surface"), AccentColor:r.PostForm.Get("accent"),
			BackgroundImage:r.PostForm.Get("background-image"), BackgroundSize:r.PostForm.Get("size"),
			BackgroundPosition:r.PostForm.Get("position"), BackgroundOverlay:overlay,
		}
		if next.BackgroundImage == "upload" {
			f,_,err := r.FormFile("image")
			if err != nil {
				renderAppearance(w,r,user,"Select a JPEG or PNG background.",http.StatusBadRequest)
				return
			}
			upload,err = io.ReadAll(io.LimitReader(f,theme.MaxUpload+1))
			_ = f.Close()
			if err != nil || len(upload) > theme.MaxUpload {
				renderAppearance(w,r,user,"Unable to read image or image exceeds 5 MiB.",http.StatusBadRequest)
				return
			}
		}
	default:
		renderAppearance(w,r,user,"Unknown action.",http.StatusBadRequest)
		return
	}
	store := themeStore.Load()
	if store == nil {
		renderAppearance(w,r,user,"Theme storage unavailable.",http.StatusServiceUnavailable)
		return
	}
	if err := store.Save(next,upload); err != nil {
		if errors.Is(err,theme.ErrInvalid) {
			renderAppearance(w,r,user,err.Error(),http.StatusBadRequest)
		} else {
			log.Printf("Unable to save appearance: %v",err)
			renderAppearance(w,r,user,"Unable to save appearance. Check configuration directory permissions.",http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Location", "./appearance?saved=1")
	w.WriteHeader(http.StatusSeeOther)
}
