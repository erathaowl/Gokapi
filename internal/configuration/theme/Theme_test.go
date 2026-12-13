package theme

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func pngSample(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0,0,2,2))
	img.Set(0,0,color.RGBA{R:100,A:255})
	var buf bytes.Buffer
	if err := png.Encode(&buf,img); err != nil { t.Fatal(err) }
	return buf.Bytes()
}

func TestThemeStore(t *testing.T) {
	dir := t.TempDir()
	store,err := Open(dir)
	if err != nil || store.Current() != Default() || store.Current().Custom() { t.Fatal("default",err) }
	for _, preset := range Presets() {
		if err := store.Save(preset.Settings,nil); err != nil { t.Fatal(err) }
		reloaded,err := Open(dir)
		if err != nil || reloaded.Current() != preset.Settings { t.Fatal("preset persistence",err) }
	}
	next := Presets()[1].Settings
	next.BackgroundImage = "upload"
	if err := store.Save(next,pngSample(t)); err != nil { t.Fatal(err) }
	id := store.Current().BackgroundImage
	if !IsCustomImage(id) { t.Fatal(id) }
	data,err := store.Background(id)
	if err != nil || !bytes.HasPrefix(data,[]byte{0xff,0xd8}) { t.Fatal("not JPEG",err) }
	reloaded,err := Open(dir)
	if err != nil || reloaded.Current() != store.Current() { t.Fatal("image persistence",err) }
	if _,err := store.Background("../config.json"); !errors.Is(err,os.ErrNotExist) { t.Fatal(err) }
	if err := store.Save(Default(),nil); err != nil { t.Fatal(err) }
	if _,err := store.Background(id); !errors.Is(err,os.ErrNotExist) { t.Fatal(err) }
	if _,err := os.Stat(store.imagePath(id)); !errors.Is(err,os.ErrNotExist) { t.Fatal("old image retained",err) }
}

func TestThemeValidation(t *testing.T) {
	store,_ := Open(t.TempDir())
	for _, mutate := range []func(*Settings){
		func(s *Settings){s.BackgroundColor = "#fff"},
		func(s *Settings){s.SurfaceColor = "#ffffff"},
		func(s *Settings){s.AccentColor = "#123456;url(evil)"},
		func(s *Settings){s.BackgroundImage = "../../config.json"},
		func(s *Settings){s.BackgroundImage = "https://example.com/image.jpg"},
		func(s *Settings){s.BackgroundOverlay = 101},
		func(s *Settings){s.BackgroundSize = "invalid"},
		func(s *Settings){s.BackgroundPosition = "invalid"},
		func(s *Settings){s.Preset = "unknown"},
	} {
		next := Default()
		mutate(&next)
		if err := store.Save(next,nil); !errors.Is(err,ErrInvalid) { t.Fatal(next,err) }
		if store.Current() != Default() { t.Fatal("invalid setting changed theme") }
	}
	for _, data := range [][]byte{nil,[]byte("<svg/>"),make([]byte,MaxUpload+1)} {
		if _,_,err := PrepareImage(data); !errors.Is(err,ErrInvalid) { t.Fatal(err) }
	}
	// Small compressed payloads must not bypass the decoded-pixel limit.
	var oversized bytes.Buffer
	if err := png.Encode(&oversized, image.NewGray(image.Rect(0,0,4000,3001))); err != nil { t.Fatal(err) }
	if _,_,err := PrepareImage(oversized.Bytes()); !errors.Is(err,ErrInvalid) { t.Fatal("decoded pixel limit",err) }
	next := Default()
	next.BackgroundImage = "custom-"+string(bytes.Repeat([]byte("a"),64))
	if err := store.Save(next,nil); !errors.Is(err,ErrInvalid) { t.Fatal(err) }
	if next := Presets()[1].Settings; next.AccentText() != "#000000" { t.Fatal("accent contrast") }
}

func TestThemeFailedWriteAndConcurrentReads(t *testing.T) {
	dir := t.TempDir()
	store,_ := Open(dir)
	if err := os.Mkdir(filepath.Join(dir,"theme.json"),0700); err != nil { t.Fatal(err) }
	next := Presets()[2].Settings
	if err := store.Save(next,nil); err == nil || store.Current() != Default() { t.Fatal("failed write changed theme") }
	if err := os.Remove(filepath.Join(dir,"theme.json")); err != nil { t.Fatal(err) }
	var wg sync.WaitGroup
	for i:=0;i<8;i++ {
		wg.Add(1)
		go func(){
			defer wg.Done()
			for j:=0;j<20;j++ { _ = store.Current().AccentText() }
		}()
	}
	if err := store.Save(next,nil); err != nil { t.Fatal(err) }
	wg.Wait()
	if err := os.WriteFile(filepath.Join(dir,"theme.json"),[]byte("{broken"),0600); err != nil { t.Fatal(err) }
	fallback,err := Open(dir)
	if err == nil || fallback.Current()!=Default() { t.Fatal("invalid config fallback",err) }
}
