const { app, BrowserWindow, shell, Menu, globalShortcut } = require('electron');
const http = require('http');
const fs = require('fs');
const path = require('path');

const PORT = 47832;
const URL = 'http://localhost:' + PORT + '/';
const html = fs.readFileSync(path.join(__dirname, 'index.html'));

if (!app.requestSingleInstanceLock()) { app.quit(); }

function serve() {
  return new Promise((resolve) => {
    const srv = http.createServer((req, res) => {
      res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store' });
      res.end(html);
    });
    srv.on('error', () => resolve());
    srv.listen(PORT, 'localhost', () => resolve());
  });
}

let win;
async function create() {
  await serve();
  Menu.setApplicationMenu(null);
  win = new BrowserWindow({
    width: 1280, height: 800, minWidth: 640, minHeight: 400,
    title: 'Claude Boss Battle', backgroundColor: '#000000',
    icon: path.join(__dirname, 'icon.png'),
    autoHideMenuBar: true,
    webPreferences: { contextIsolation: true, nodeIntegration: false, backgroundThrottling: false }
  });
  win.webContents.setWindowOpenHandler(({ url }) => { shell.openExternal(url); return { action: 'deny' }; });
  win.webContents.on('will-navigate', (e, url) => { if (!url.startsWith(URL)) { e.preventDefault(); shell.openExternal(url); } });
  win.webContents.on('before-input-event', (e, inp) => {
    if (inp.type === 'keyDown' && inp.key === 'F11') { win.setFullScreen(!win.isFullScreen()); e.preventDefault(); }
  });
  win.loadURL(URL);
}

app.on('second-instance', () => { if (win) { if (win.isMinimized()) win.restore(); win.focus(); } });
app.whenReady().then(create);
app.on('window-all-closed', () => app.quit());
