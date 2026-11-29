package main

import (
	"archive/zip"
	"bufio"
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
	"time"
)

//go:embed payload/*
var payload embed.FS

const (
	appVer   = "6.9"
	rtVer    = "33.2.0"
	rtURL    = "https://github.com/electron/electron/releases/download/v33.2.0/electron-v33.2.0-win32-x64.zip"
	rtSHA256 = "9f2cb12d87761a5e0bbd69960507172223132cbbfc32737dc4ed9803ae971288"
	exeName  = "ClaudeBossBattle.exe"
)

func say(s string) { fmt.Println(s) }

func fail(err error) {
	say("")
	say("ОШИБКА / ПОМИЛКА / ERROR: " + err.Error())
	say("Нажмите Enter / Натисніть Enter / Press Enter")
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(1)
}

type prog struct {
	r     io.Reader
	n, t  int64
	last  time.Time
}

func (p *prog) Read(b []byte) (int, error) {
	k, err := p.r.Read(b)
	p.n += int64(k)
	if time.Since(p.last) > 300*time.Millisecond || err == io.EOF {
		p.last = time.Now()
		if p.t > 0 {
			fmt.Printf("\r  %3d%%  %d / %d MB   ", p.n*100/p.t, p.n>>20, p.t>>20)
		} else {
			fmt.Printf("\r  %d MB   ", p.n>>20)
		}
	}
	return k, err
}

func download(dst string) error {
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
	_, err = io.Copy(io.MultiWriter(f, h), &prog{r: resp.Body, t: resp.ContentLength})
	f.Close()
	fmt.Println()
	if err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != rtSHA256 {
		return fmt.Errorf("checksum mismatch, download corrupted")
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

func extract(zipPath, dir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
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

func shortcut(lnk, target, icon, dir string) {
	ps := fmt.Sprintf("$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.IconLocation='%s';$s.WorkingDirectory='%s';$s.Save()",
		strings.ReplaceAll(lnk, "'", "''"), strings.ReplaceAll(target, "'", "''"), strings.ReplaceAll(icon, "'", "''"), strings.ReplaceAll(dir, "'", "''"))
	exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps).Run()
}

func main() {
	say("=== Claude Boss Battle " + appVer + " ===")
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		fail(fmt.Errorf("LOCALAPPDATA not set"))
	}
	dir := filepath.Join(base, "Programs", "ClaudeBossBattle")
	exe := filepath.Join(dir, exeName)
	marker := filepath.Join(dir, "runtime.version")

	if b, _ := os.ReadFile(marker); strings.TrimSpace(string(b)) != rtVer || !exists(exe) {
		say("Скачиваю движок (~110 МБ, один раз) / Завантажую рушій / Downloading runtime...")
		tmp := filepath.Join(os.TempDir(), "cbb-runtime.zip")
		if err := download(tmp); err != nil {
			fail(err)
		}
		say("Распаковка / Розпакування / Extracting...")
		os.RemoveAll(dir)
		os.MkdirAll(dir, 0755)
		if err := extract(tmp, dir); err != nil {
			fail(err)
		}
		os.Remove(tmp)
		os.WriteFile(marker, []byte(rtVer), 0644)
	}

	say("Установка игры / Встановлення гри / Installing game " + appVer + "...")
	app := filepath.Join(dir, "resources", "app")
	os.MkdirAll(app, 0755)
	for _, n := range []string{"index.html", "main.js", "package.json", "icon.png", "icon.ico"} {
		b, _ := payload.ReadFile("payload/" + n)
		if err := os.WriteFile(filepath.Join(app, n), b, 0644); err != nil {
			fail(err)
		}
	}
	ico := filepath.Join(app, "icon.ico")
	if home, err := os.UserHomeDir(); err == nil {
		shortcut(filepath.Join(home, "Desktop", "Claude Boss Battle.lnk"), exe, ico, dir)
	}
	if ad := os.Getenv("APPDATA"); ad != "" {
		shortcut(filepath.Join(ad, "Microsoft", "Windows", "Start Menu", "Programs", "Claude Boss Battle.lnk"), exe, ico, dir)
	}
	say("Готово! / Готово! / Done! Ярлык на рабочем столе / Ярлик на робочому столі / Desktop shortcut created.")
	exec.Command(exe).Start()
	time.Sleep(2 * time.Second)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
