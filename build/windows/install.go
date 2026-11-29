package main

import (
	"archive/zip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed payload/*
var payload embed.FS

const (
	appVer   = "7.0.1"
	rtVer    = "33.2.0"
	rtURL    = "https://github.com/electron/electron/releases/download/v33.2.0/electron-v33.2.0-win32-x64.zip"
	rtSHA256 = "9f2cb12d87761a5e0bbd69960507172223132cbbfc32737dc4ed9803ae971288"
	exeName  = "ClaudeBossBattle.exe"
)

// UI is implemented by a native window on Windows and by the console elsewhere.
type UI interface {
	Status(s string)
	Progress(frac float64, detail string) // frac < 0 = indeterminate
	Done()
	Fail(err error)
}

type texts struct{ sub, prep, dl, ex, inst, lnk, done, mb, err string }

var T texts

func setLang(primary uint16) {
	switch primary {
	case 0x19:
		T = texts{"Установка версии " + appVer, "Подготовка…", "Скачиваю движок игры (один раз)…", "Распаковка…", "Устанавливаю игру…", "Создаю ярлыки…", "Готово! Запускаю игру…", "МБ", "Ошибка установки"}
	case 0x22:
		T = texts{"Встановлення версії " + appVer, "Підготовка…", "Завантажую рушій гри (один раз)…", "Розпакування…", "Встановлюю гру…", "Створюю ярлики…", "Готово! Запускаю гру…", "МБ", "Помилка встановлення"}
	default:
		T = texts{"Installing version " + appVer, "Preparing…", "Downloading game engine (one time)…", "Extracting…", "Installing game…", "Creating shortcuts…", "Done! Launching the game…", "MB", "Installation error"}
	}
}

type prog struct {
	r    io.Reader
	n, t int64
	ui   UI
	last int64
}

func (p *prog) Read(b []byte) (int, error) {
	k, err := p.r.Read(b)
	p.n += int64(k)
	if p.n-p.last > 256<<10 || err == io.EOF {
		p.last = p.n
		if p.t > 0 {
			p.ui.Progress(float64(p.n)/float64(p.t), fmt.Sprintf("%d / %d %s", p.n>>20, p.t>>20, T.mb))
		} else {
			p.ui.Progress(-1, fmt.Sprintf("%d %s", p.n>>20, T.mb))
		}
	}
	return k, err
}

func download(dst string, ui UI) error {
	resp, err := http.Get(rtURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), &prog{r: resp.Body, t: resp.ContentLength, ui: ui})
	f.Close()
	if err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != rtSHA256 {
		return fmt.Errorf("checksum mismatch (download corrupted), try again")
	}
	return nil
}

func keep(name string) bool {
	if strings.HasPrefix(name, "locales/") {
		b := filepath.Base(name)
		return b == "en-US.pak" || b == "ru.pak" || b == "uk.pak"
	}
	return name != "resources/default_app.asar"
}

func extract(zipPath, dir string, ui UI) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	total := len(zr.File)
	for i, f := range zr.File {
		ui.Progress(float64(i+1)/float64(total), "")
		if f.FileInfo().IsDir() || !keep(f.Name) {
			continue
		}
		name := f.Name
		if name == "electron.exe" {
			name = exeName
		}
		p := filepath.Join(dir, filepath.FromSlash(name))
		if !strings.HasPrefix(p, filepath.Clean(dir)+string(os.PathSeparator)) {
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(p)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func q(s string) string { return strings.ReplaceAll(s, "'", "''") }

func shortcut(lnk, target, icon, dir string) {
	ps := fmt.Sprintf("$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.IconLocation='%s';$s.WorkingDirectory='%s';$s.Save()", q(lnk), q(target), q(icon), q(dir))
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps)
	hide(c)
	c.Run()
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func install(ui UI) {
	ui.Status(T.prep)
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		ui.Fail(fmt.Errorf("LOCALAPPDATA not set"))
		return
	}
	dir := filepath.Join(base, "Programs", "ClaudeBossBattle")
	exe := filepath.Join(dir, exeName)
	marker := filepath.Join(dir, "runtime.version")

	if b, _ := os.ReadFile(marker); strings.TrimSpace(string(b)) != rtVer || !exists(exe) {
		ui.Status(T.dl)
		tmp := filepath.Join(os.TempDir(), "cbb-runtime.zip")
		if err := download(tmp, ui); err != nil {
			ui.Fail(err)
			return
		}
		ui.Status(T.ex)
		os.RemoveAll(dir)
		os.MkdirAll(dir, 0755)
		if err := extract(tmp, dir, ui); err != nil {
			ui.Fail(err)
			return
		}
		os.Remove(tmp)
		os.WriteFile(marker, []byte(rtVer), 0644)
	}

	ui.Status(T.inst)
	app := filepath.Join(dir, "resources", "app")
	os.MkdirAll(app, 0755)
	names := []string{"index.html", "main.js", "package.json", "icon.png", "icon.ico"}
	for i, n := range names {
		ui.Progress(float64(i+1)/float64(len(names)), "")
		b, _ := payload.ReadFile("payload/" + n)
		if err := os.WriteFile(filepath.Join(app, n), b, 0644); err != nil {
			ui.Fail(err)
			return
		}
	}
	ui.Status(T.lnk)
	ico := filepath.Join(app, "icon.ico")
	if home, err := os.UserHomeDir(); err == nil {
		shortcut(filepath.Join(home, "Desktop", "Claude Boss Battle.lnk"), exe, ico, dir)
	}
	if ad := os.Getenv("APPDATA"); ad != "" {
		shortcut(filepath.Join(ad, "Microsoft", "Windows", "Start Menu", "Programs", "Claude Boss Battle.lnk"), exe, ico, dir)
	}
	ui.Progress(1, "")
	ui.Status(T.done)
	exec.Command(exe).Start()
	ui.Done()
}
