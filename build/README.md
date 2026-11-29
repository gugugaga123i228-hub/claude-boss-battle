# Сборка десктоп/мобильных версий

## Windows (build/windows)
Установщик на Go (только stdlib). Внутри: index.html игры + Electron-приложение (main.js, package.json, иконки).
При запуске качает официальный Electron 33.2.0 с GitHub (проверка SHA256), ставит в %LOCALAPPDATA%\Programs\ClaudeBossBattle,
создаёт ярлыки и запускает игру в собственном окне. Повторный запуск только обновляет файлы игры.
Сборка:
  cp ../../index.html payload/index.html; cp ../../icon-512.png payload/icon.png
  поменять appVer в install.go и "version" в payload/package.json
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w -H=windowsgui" -o ClaudeBossBattle-Setup.exe .
  (ui_windows.go — нативное окно Win32 с прогресс-баром; ui_other.go — консоль для теста под Linux: go build && LOCALAPPDATA=/tmp/x APPDATA=/tmp/x ./cbbsetup)

## Android (build/android)
WebView-обёртка без Gradle: aapt2 compile/link (-A assets с index.html, иконка icon-192.png -> res/mipmap-xxhdpi/ic_launcher.png),
javac --release 8 против android.jar, d8 --min-api 23, zip -j classes.dex, zipalign -p 4, apksigner.
AppClient — отдельный класс (d8 падает на анонимном WebViewClient). Обновить versionCode/versionName в AndroidManifest.xml.
