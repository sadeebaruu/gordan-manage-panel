# Gordan Manage Panel

A small, fast server-management panel with a web UI, written in Go. One static binary, no database, no external dependencies, about 10 MB of RAM while idle.

- **File manager** for the whole filesystem: browse, upload (files and folders, drag and drop), download files or whole folders as zip, rename, copy, cut, paste, delete, permissions, built-in text editor, image preview
- **Temporary download links** with expiry and a download limit, usable without logging in
- **Overview**: public IPv4 and IPv6 address with country flag, CPU, RAM, swap, disks, network speed, uptime, top processes by memory
- **Services** (systemd): see what is running (for example your Telegram bot), start, stop, restart, enable or disable at boot, read logs
- **Themes**: Harbor, Deep, Chalk, Dusk, automatic dark mode, accent colors, and an optional **glass effect (off by default)**
- **Responsive**: phone bottom navigation, desktop sidebar. English and Persian (RTL)
- **Web terminal**: a real bash shell in the browser (xterm.js, bundled, no CDN), multiple tabs, Ctrl+Shift+C / Ctrl+Shift+V copy and paste, on-screen keys for phones, sessions survive page reloads. Falls back to long-polling when a proxy blocks WebSockets
- **Telegram bot**: add a bot token and your chat ID in Settings. Then `/start` in Telegram opens an admin menu: server status, services (restart, stop, logs), panel restart, update and password reset
- **Terminal menu**: type `gordan-manage` to reset the username and password, change port, base path, SSL, view logs, update or uninstall

## Install

On a fresh Debian, Ubuntu or similar systemd server, as root:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/sadeebaruu/gordan-manage-panel/main/install.sh)
```

At the end you get a random **username, password, port and secret URL path**, like this:

```
Username:    aB3xK9mQzP
Password:    ******************
Port:        41873
Base path:   7hq2m5x8kd3rw9ne
Access URL:  https://YOUR-IP:41873/7hq2m5x8kd3rw9ne/
```

Run the same command again later to update. Your settings and password are kept.

> The installer downloads a temporary Go toolchain only if the server has none, builds the panel from source and then deletes the toolchain. If you fork the repository under another name, run it with `GORDAN_REPO=youruser/yourrepo`.

## Managing the panel

```
gordan-manage            # interactive menu (web terminal on/off, Telegram, SSL, port ...)
gordan-manage info       # address and port
gordan-manage reset      # new random username and password
gordan-manage restart    # start | stop | restart | status | log
gordan-manage update
gordan-manage uninstall
```

## Telegram bot

1. Create a bot with [@BotFather](https://t.me/BotFather) and copy its token (use a bot that is not used by anything else).
2. In the panel: **Settings → Telegram bot**, paste the token, press **Save**, then **Restart panel**.
3. Send `/start` to your bot. It answers with the panel version and **your chat ID**.
4. Paste the chat ID into **Admin chat ID**, **Save**, **Restart panel** again.
5. From now on `/start` shows the admin menu to you only. Anyone else only gets their own chat ID.

Only the admin's private chat can use the buttons. Passwords are never shown in the panel, but the bot can generate a new login and send it to you.

## Public IP lookup

The Overview page shows the server's public IPv4 and IPv6 address with the country flag (flags are bundled in one file, so they also work on Windows). To find them the server contacts **ipify.org** (address) and **ipwho.is**, with **ipapi.co** as fallback (country). Results are cached for 10 minutes. If you don't want these requests, switch off **Settings → Show public IP and country**.

## Security notes (please read)

The panel runs as **root** so it can show and change every file, and the **web terminal is a root shell**. Treat the panel login like SSH access. If you don't want the terminal, turn it off in the menu (option 6).

- It listens on a random port and a random secret URL path; every other path returns 404.
- Passwords are stored as salted PBKDF2-SHA256. Five wrong logins from one IP lock that IP for 10 minutes (behind a reverse proxy all visitors share one IP). Changing or resetting the login signs out every session and closes web terminals. Sessions use HttpOnly, SameSite=Strict cookies.
- HTTPS is on by default with a **self-signed certificate**, so the browser shows a warning the first time. For a trusted certificate use menu option 5 (SSL) and point it at your own certificate files, or put the panel behind a reverse proxy.
- **Behind a reverse proxy or a hosting panel that already gives you an HTTPS domain** (Instabox, nginx, Cloudflare, ...): run `gordan-manage`, choose **5 (SSL)** and then **3 (Plain HTTP)**, and open the panel through the provider's HTTPS domain. Otherwise the proxy and the panel keep redirecting each other.
- Plain HTTP can be enabled from the menu but sends your password in clear text. Do not use it on the internet.
- Download links are public to anyone who has the link until they expire. Delete them under **Links** when you are done.
- Critical paths (`/`, `/etc`, `/usr`, the panel's own files and so on) are protected from delete and rename in the UI.
- If you can, also restrict the port in your firewall to your own IP.

## Build from source

```bash
go build -o gordan-manage .
GORDAN_DIR=./data ./gordan-manage init     # creates ./data/config.json
GORDAN_DIR=./data ./gordan-manage serve
```
Needs Go 1.21 or newer. There are no third-party Go modules. The web terminal uses [xterm.js](https://xtermjs.org) (MIT), bundled in `web/vendor/`.

## Project layout

```
main.go      commands          config.go   settings, PBKDF2        tlsgen.go  self-signed certificate
server.go    HTTP, auth        api_fs.go   file manager API        share.go   download links
api_sys.go   system + systemd  menu.go     terminal menu           term.go ws.go  web terminal (PTY + WebSocket)
telegram.go  Telegram bot      web/        the UI (embedded in the binary)
```

MIT license.

---

## راهنمای فارسی

**Gordan Manage Panel** یک پنل مدیریت سرور سبک با رابط وبه: فایل‌منیجر کامل روی کل سیستم‌فایل (آپلود، دانلود فایل و پوشه، تغییر نام، کپی، حذف، ویرایشگر متن)، لینک دانلود موقت، نمایش رم/دیسک/سی‌پی‌یو/شبکه، لیست سرویس‌های در حال اجرا با امکان ریستارت و دیدن لاگ، و تم‌های مختلف با افکت شیشه‌ای اختیاری (به‌طور پیش‌فرض خاموش).

**نصب** (با کاربر root):

```bash
bash <(curl -Ls https://raw.githubusercontent.com/sadeebaruu/gordan-manage-panel/main/install.sh)
```

بعد از نصب، نام کاربری، رمز، پورت و آدرس ورود رندوم نمایش داده می‌شه. برای باز کردن منوی مدیریت توی ترمینال بنویس `gordan-manage`.

نکته‌ها: پنل با دسترسی root اجرا می‌شه، پس مثل دسترسی SSH باهاش رفتار کن. گواهی HTTPS پیش‌فرض خودامضاست و مرورگر یه بار هشدار می‌ده. پورت پنل رو اگه پنل هاستینگت فایروال جدا داره اونجا هم باز کن.
