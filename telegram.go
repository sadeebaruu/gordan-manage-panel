package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- settings API (web panel)

var tokenRe = regexp.MustCompile(`^\d{5,}:[A-Za-z0-9_-]{30,}$`)

var tg = struct {
	sync.Mutex
	running   bool
	username  string
	errText   string
	bootToken string
	bootAdmin int64
}{}

func tgSet(running bool, username, errText string) {
	tg.Lock()
	tg.running, tg.errText = running, errText
	if username != "" {
		tg.username = username
	}
	tg.Unlock()
}

func tokenHint(t string) string {
	if t == "" {
		return ""
	}
	id, rest, _ := strings.Cut(t, ":")
	if len(rest) < 8 {
		return id + ":…"
	}
	return id + ":" + rest[:2] + "…" + rest[len(rest)-4:]
}

func (a *App) telegramAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var in struct {
			Token      string `json:"token"`
			Admin      string `json:"admin"`
			Lang       string `json:"lang"`
			ClearToken bool   `json:"clear_token"`
		}
		if !decodeBody(w, r, &in) {
			return
		}
		in.Token, in.Admin = strings.TrimSpace(in.Token), strings.TrimSpace(in.Admin)
		var admin int64
		if in.Admin != "" {
			v, err := strconv.ParseInt(in.Admin, 10, 64)
			if err != nil {
				writeErr(w, 400, "bad_admin")
				return
			}
			admin = v
		}
		if in.Token != "" && !tokenRe.MatchString(in.Token) {
			writeErr(w, 400, "bad_token")
			return
		}
		a.mu.Lock()
		if in.ClearToken {
			a.cfg.TgToken = ""
		} else if in.Token != "" {
			a.cfg.TgToken = in.Token
		}
		a.cfg.TgAdmin = admin
		if in.Lang == "fa" || in.Lang == "en" {
			a.cfg.TgLang = in.Lang
		}
		err := saveConfig(a.cfg)
		a.mu.Unlock()
		if err != nil {
			writeErr(w, 500, "error", err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	a.mu.RLock()
	token, admin, lang := a.cfg.TgToken, a.cfg.TgAdmin, a.cfg.TgLang
	a.mu.RUnlock()
	tg.Lock()
	out := map[string]any{
		"token_set": token != "", "token_hint": tokenHint(token), "lang": lang,
		"running": tg.running, "username": tg.username, "error": tg.errText,
		"restart_needed": token != tg.bootToken || admin != tg.bootAdmin,
	}
	tg.Unlock()
	if admin != 0 {
		out["admin"] = strconv.FormatInt(admin, 10)
	} else {
		out["admin"] = ""
	}
	writeJSON(w, 200, out)
}

// ---------------------------------------------------------------- bot

var tgText = map[string][2]string{ // {English, Persian}
	"hello":     {"👋 This is <b>Gordan Manage Panel</b>, version %s.\n\nYour chat id: <code>%d</code>", "👋 این پنل <b>Gordan Manage Panel</b> نسخه %s است.\n\nchat id شما: <code>%d</code>"},
	"setup":     {"To control the server from here, copy this chat id into the panel: Settings → Telegram bot → Admin chat ID. Then press Save and Restart panel.", "برای کنترل سرور از اینجا، این chat id رو توی پنل بذار: تنظیمات ← ربات تلگرام ← Admin chat ID. بعد ذخیره و ریستارت پنل رو بزن."},
	"notadmin":  {"You are not the admin of this panel.", "شما ادمین این پنل نیستید."},
	"denied":    {"Not allowed.", "اجازه نداری."},
	"menu":      {"🛠 <b>Gordan Manage Panel</b> v%s\n🖥 %s · up %s", "🛠 <b>Gordan Manage Panel</b> نسخه %s\n🖥 %s · روشن از %s"},
	"started":   {"✅ Panel is up — version %s", "✅ پنل بالا اومد — نسخه %s"},
	"b_srv":     {"📊 Server status", "📊 وضعیت سرور"},
	"b_svc":     {"🧩 Services", "🧩 سرویس‌ها"},
	"b_set":     {"⚙️ Panel settings", "⚙️ تنظیمات پنل"},
	"b_back":    {"🔙 Back", "🔙 بازگشت"},
	"b_refresh": {"🔄 Refresh", "🔄 تازه‌سازی"},
	"b_info":    {"ℹ️ Panel info", "ℹ️ اطلاعات پنل"},
	"b_rst":     {"🔄 Restart panel", "🔄 ریستارت پنل"},
	"b_upd":     {"⬆️ Update panel", "⬆️ آپدیت پنل"},
	"b_pw":      {"🔑 Reset username & password", "🔑 ریست نام کاربری و رمز"},
	"b_yes":     {"✅ Yes", "✅ بله"},
	"b_no":      {"❌ Cancel", "❌ انصراف"},
	"b_run":     {"🟢 Running", "🟢 در حال اجرا"},
	"b_fail":    {"❗ Failed", "❗ خراب"},
	"b_restart": {"🔄 Restart", "🔄 ریستارت"},
	"b_stop":    {"⏹ Stop", "⏹ توقف"},
	"b_start":   {"▶️ Start", "▶️ شروع"},
	"b_logs":    {"📜 Logs", "📜 لاگ‌ها"},
	"q_rst":     {"Restart the panel now?", "پنل ریستارت بشه؟"},
	"q_upd":     {"Update the panel to the latest version? It restarts when done.", "پنل به آخرین نسخه آپدیت بشه؟ بعدش خودش ریستارت می‌شه."},
	"q_pw":      {"Create a new random username and password? All web sessions are signed out.", "نام کاربری و رمز رندوم جدید ساخته بشه؟ همه‌ی نشست‌های وب خارج می‌شن."},
	"q_stop":    {"Stop %s?", "%s متوقف بشه؟"},
	"restart":   {"🔄 Restarting… I'll message you when the panel is back.", "🔄 در حال ریستارت… وقتی پنل برگشت بهت پیام می‌دم."},
	"updating":  {"⬆️ Update started. I'll message you when the new version is up.", "⬆️ آپدیت شروع شد. وقتی نسخه‌ی جدید بالا اومد بهت پیام می‌دم."},
	"newlogin":  {"🔑 New login\nUsername: <code>%s</code>\nPassword: <code>%s</code>\n\n%s", "🔑 ورود جدید\nنام کاربری: <code>%s</code>\nرمز: <code>%s</code>\n\n%s"},
	"svc_title": {"🧩 <b>Services</b> — %s (%d)", "🧩 <b>سرویس‌ها</b> — %s (%d)"},
	"svc_none":  {"Nothing to show.", "موردی نیست."},
	"svc_more":  {"Showing the first %d. Use the web panel for the rest.", "فقط %d مورد اول نشون داده شد. بقیه رو توی پنل وب ببین."},
	"nosys":     {"systemd isn't available on this server.", "systemd روی این سرور نیست."},
	"done":      {"Done ✅", "انجام شد ✅"},
	"failed":    {"Failed: %s", "ناموفق: %s"},
	"nologs":    {"(no log lines)", "(لاگی نیست)"},
	"info":      {"ℹ️ <b>Panel info</b>\nVersion: %s\nURL: %s\nPort: %d\nTLS: %v\nUser: <code>%s</code>\nTerminal: %v", "ℹ️ <b>اطلاعات پنل</b>\nنسخه: %s\nآدرس: %s\nپورت: %d\nTLS: %v\nکاربر: <code>%s</code>\nترمینال: %v"},
}

type tgBot struct {
	app   *App
	token string
	admin int64
	lang  int
	hc    *http.Client
	api   string
	mu    sync.Mutex
	units []string
	next  int // next getUpdates offset
}

type tgErr struct {
	code int
	desc string
}

func (e *tgErr) Error() string { return fmt.Sprintf("%d %s", e.code, e.desc) }

func startTelegram(app *App) {
	app.mu.RLock()
	token, admin, lang := app.cfg.TgToken, app.cfg.TgAdmin, app.cfg.TgLang
	app.mu.RUnlock()
	tg.Lock()
	tg.bootToken, tg.bootAdmin = token, admin
	tg.Unlock()
	if token == "" {
		return
	}
	b := &tgBot{app: app, token: token, admin: admin, hc: &http.Client{Timeout: 50 * time.Second}, api: "https://api.telegram.org"}
	if v := os.Getenv("GORDAN_TG_API"); v != "" { // for testing against a fake server
		b.api = v
	}
	if lang == "fa" {
		b.lang = 1
	}
	go b.run()
}

func (b *tgBot) t(key string, a ...any) string {
	s := tgText[key][b.lang]
	if len(a) > 0 {
		return fmt.Sprintf(s, a...)
	}
	return s
}

func (b *tgBot) call(method string, params map[string]any, out any) error {
	body, _ := json.Marshal(params)
	req, _ := http.NewRequest("POST", b.api+"/bot"+b.token+"/"+method, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.hc.Do(req)
	if err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), b.token, "***")) // never leak the token
	}
	defer resp.Body.Close()
	var env struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
		ErrorCode   int             `json:"error_code"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&env); err != nil {
		return fmt.Errorf("bad response (HTTP %d)", resp.StatusCode)
	}
	if !env.OK {
		return &tgErr{env.ErrorCode, env.Description}
	}
	if out != nil {
		json.Unmarshal(env.Result, out)
	}
	return nil
}

type tgUpdate struct {
	UpdateID int `json:"update_id"`
	Message  *struct {
		From *struct{ ID int64 } `json:"from"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
	} `json:"message"`
	Callback *struct {
		ID   string              `json:"id"`
		From *struct{ ID int64 } `json:"from"`
		Data string              `json:"data"`
		Msg  *struct {
			MessageID int `json:"message_id"`
			Chat      struct {
				ID   int64  `json:"id"`
				Type string `json:"type"`
			} `json:"chat"`
		} `json:"message"`
	} `json:"callback_query"`
}

func (b *tgBot) run() {
	var me struct {
		Username string `json:"username"`
	}
	for {
		err := b.call("getMe", nil, &me)
		if err == nil {
			break
		}
		tgSet(false, "", err.Error())
		wait := 10 * time.Second
		var te *tgErr
		if errors.As(err, &te) && te.code == 401 {
			wait = time.Minute
		}
		time.Sleep(wait)
	}
	tgSet(true, me.Username, "")
	if b.admin != 0 {
		b.sendMenu(b.admin, 0, b.t("started", Version)+"\n")
	}
	offset := 0
	for {
		var ups []tgUpdate
		err := b.call("getUpdates", map[string]any{"offset": offset, "timeout": 30, "allowed_updates": []string{"message", "callback_query"}}, &ups)
		if err != nil {
			tgSet(false, "", err.Error())
			time.Sleep(5 * time.Second)
			continue
		}
		tgSet(true, "", "")
		for _, u := range ups {
			offset = u.UpdateID + 1
			b.next = offset
			func() {
				defer func() { recover() }()
				b.handle(u)
			}()
		}
	}
}

type btn = map[string]string

func kb(rows ...[]btn) map[string]any { return map[string]any{"inline_keyboard": rows} }
func row(bs ...btn) []btn             { return bs }
func bt(text, data string) btn        { return btn{"text": text, "callback_data": data} }

func (b *tgBot) send(chat int64, text string, markup map[string]any) {
	p := map[string]any{"chat_id": chat, "text": text, "parse_mode": "HTML", "disable_web_page_preview": true}
	if markup != nil {
		p["reply_markup"] = markup
	}
	b.call("sendMessage", p, nil)
}

// show edits the message in place when possible, otherwise sends a new one.
func (b *tgBot) show(chat int64, msgID int, text string, markup map[string]any) {
	if msgID == 0 {
		b.send(chat, text, markup)
		return
	}
	p := map[string]any{"chat_id": chat, "message_id": msgID, "text": text, "parse_mode": "HTML", "disable_web_page_preview": true}
	if markup != nil {
		p["reply_markup"] = markup
	}
	if err := b.call("editMessageText", p, nil); err != nil && !strings.Contains(err.Error(), "not modified") {
		b.send(chat, text, markup)
	}
}

func (b *tgBot) mainMenu() (string, map[string]any) {
	host, _ := os.Hostname()
	up := ""
	if si := sysInfo(); si != nil {
		up = fmtUptime(si["uptime"].(int64))
	}
	return b.t("menu", Version, html.EscapeString(host), up), kb(
		row(bt(b.t("b_srv"), "m:srv"), bt(b.t("b_svc"), "m:svc")),
		row(bt(b.t("b_set"), "m:set")),
	)
}

func (b *tgBot) sendMenu(chat int64, msgID int, prefix string) {
	text, markup := b.mainMenu()
	b.show(chat, msgID, prefix+text, markup)
}

func (b *tgBot) handle(u tgUpdate) {
	if m := u.Message; m != nil && m.From != nil {
		admin := b.admin != 0 && m.From.ID == b.admin && m.Chat.Type == "private"
		if admin {
			b.sendMenu(m.Chat.ID, 0, "")
			return
		}
		text := b.t("hello", Version, m.Chat.ID)
		if b.admin == 0 {
			text += "\n\n" + b.t("setup")
		} else {
			text += "\n\n" + b.t("notadmin")
		}
		b.send(m.Chat.ID, text, nil)
		return
	}
	cb := u.Callback
	if cb == nil || cb.Msg == nil || cb.From == nil {
		return
	}
	chat, mid := cb.Msg.Chat.ID, cb.Msg.MessageID
	if b.admin == 0 || cb.From.ID != b.admin || cb.Msg.Chat.Type != "private" {
		b.call("answerCallbackQuery", map[string]any{"callback_query_id": cb.ID, "text": b.t("denied"), "show_alert": true}, nil)
		return
	}
	b.call("answerCallbackQuery", map[string]any{"callback_query_id": cb.ID}, nil)
	b.callback(chat, mid, cb.Data)
}

func (b *tgBot) callback(chat int64, mid int, data string) {
	back := func(to string) []btn { return row(bt(b.t("b_back"), to)) }
	parts := strings.Split(data, ":")
	switch parts[0] + ":" + parts[1] {
	case "m:main":
		b.sendMenu(chat, mid, "")
	case "m:srv":
		b.show(chat, mid, b.statusText(), kb(row(bt(b.t("b_refresh"), "m:srv")), back("m:main")))
	case "m:svc":
		b.showServices(chat, mid, "running")
	case "m:svcf":
		b.showServices(chat, mid, "failed")
	case "m:set":
		b.show(chat, mid, "⚙️ <b>"+strings.TrimPrefix(b.t("b_set"), "⚙️ ")+"</b>", kb(
			row(bt(b.t("b_info"), "p:info")),
			row(bt(b.t("b_rst"), "p:rst"), bt(b.t("b_upd"), "p:upd")),
			row(bt(b.t("b_pw"), "p:pw")),
			back("m:main")))
	case "p:info":
		b.app.mu.RLock()
		c := *b.app.cfg
		b.app.mu.RUnlock()
		b.show(chat, mid, b.t("info", Version, html.EscapeString(accessURL(&c)), c.Port, c.TLS, html.EscapeString(c.Username), !c.NoTerminal), kb(back("m:set")))
	case "p:rst":
		b.confirm(chat, mid, b.t("q_rst"), "p:rstok")
	case "p:rstok":
		b.ack()
		b.show(chat, mid, b.t("restart"), nil)
		go func() { time.Sleep(800 * time.Millisecond); restartSelf() }()
	case "p:upd":
		b.confirm(chat, mid, b.t("q_upd"), "p:updok")
	case "p:updok":
		b.ack()
		b.show(chat, mid, b.t("updating"), nil)
		if err := runUpdateDetached(); err != nil {
			b.send(chat, b.t("failed", html.EscapeString(err.Error())), nil)
		}
	case "p:pw":
		b.confirm(chat, mid, b.t("q_pw"), "p:pwok")
	case "p:pwok":
		b.ack()
		user, pass := randStr(10), randStr(14)
		if err := b.app.resetCredentials(user, pass); err != nil {
			b.send(chat, b.t("failed", html.EscapeString(err.Error())), nil)
			return
		}
		b.app.mu.RLock()
		c := *b.app.cfg
		b.app.mu.RUnlock()
		b.show(chat, mid, b.t("newlogin", user, pass, html.EscapeString(accessURL(&c))), kb(back("m:main")))
	case "s:i": // s:i:<idx>
		b.showService(chat, mid, parts[2])
	case "a:r", "a:t", "a:S", "a:s", "a:l":
		b.serviceAction(chat, mid, parts[1], parts[2])
	}
}

// ack tells Telegram the current update is done, so a restart can never replay a destructive action.
func (b *tgBot) ack() {
	b.call("getUpdates", map[string]any{"offset": b.next, "timeout": 0, "limit": 1}, nil)
}

func (b *tgBot) confirm(chat int64, mid int, q, yes string) {
	b.show(chat, mid, "❓ "+html.EscapeString(q), kb(row(bt(b.t("b_yes"), yes), bt(b.t("b_no"), "m:set"))))
}

func (b *tgBot) statusText() string {
	d := sysInfo()
	mem := d["mem"].(map[string]any)
	cpu := d["cpu"].(map[string]any)
	net := d["net"].(map[string]any)
	pct := func(u, t uint64) float64 {
		if t == 0 {
			return 0
		}
		return float64(u) / float64(t) * 100
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "📊 <b>%s</b> · %s\n", html.EscapeString(d["hostname"].(string)), html.EscapeString(d["os"].(string)))
	fmt.Fprintf(&sb, "⏱ %s\n", fmtUptime(d["uptime"].(int64)))
	fmt.Fprintf(&sb, "🧠 CPU: %.0f%% · load %s\n", cpu["usage"].(float64), strings.Join(d["load"].([]string), " "))
	fmt.Fprintf(&sb, "💾 RAM: %s / %s (%.0f%%)\n", humanBytes(mem["used"].(uint64)), humanBytes(mem["total"].(uint64)), pct(mem["used"].(uint64), mem["total"].(uint64)))
	if st := mem["swap_total"].(uint64); st > 0 {
		fmt.Fprintf(&sb, "🔁 Swap: %s / %s\n", humanBytes(mem["swap_used"].(uint64)), humanBytes(st))
	}
	for _, k := range d["disks"].([]map[string]any) {
		fmt.Fprintf(&sb, "🗄 <code>%s</code> %s / %s (%.0f%%)\n", html.EscapeString(k["mount"].(string)), humanBytes(k["used"].(uint64)), humanBytes(k["total"].(uint64)), pct(k["used"].(uint64), k["total"].(uint64)))
	}
	fmt.Fprintf(&sb, "🌐 ↓ %s/s  ↑ %s/s", humanBytes(uint64(net["rx_rate"].(float64))), humanBytes(uint64(net["tx_rate"].(float64))))
	return sb.String()
}

func (b *tgBot) showServices(chat int64, mid int, which string) {
	if !hasSystemd() {
		b.show(chat, mid, b.t("nosys"), kb(row(bt(b.t("b_back"), "m:main"))))
		return
	}
	all, err := listServices()
	if err != nil {
		b.show(chat, mid, b.t("failed", html.EscapeString(err.Error())), kb(row(bt(b.t("b_back"), "m:main"))))
		return
	}
	var units []string
	for _, s := range all {
		if (which == "running" && s.Sub == "running") || (which == "failed" && s.Active == "failed") {
			units = append(units, s.Unit)
		}
	}
	const maxShown = 40
	more := len(units) > maxShown
	if more {
		units = units[:maxShown]
	}
	b.mu.Lock()
	b.units = units
	b.mu.Unlock()
	var rows [][]btn
	for i := 0; i < len(units); i += 2 {
		r := []btn{bt(strings.TrimSuffix(units[i], ".service"), "s:i:"+strconv.Itoa(i))}
		if i+1 < len(units) {
			r = append(r, bt(strings.TrimSuffix(units[i+1], ".service"), "s:i:"+strconv.Itoa(i+1)))
		}
		rows = append(rows, r)
	}
	label := b.t("b_run")
	if which == "failed" {
		label = b.t("b_fail")
	}
	rows = append(rows, row(bt(b.t("b_run"), "m:svc"), bt(b.t("b_fail"), "m:svcf")), row(bt(b.t("b_back"), "m:main")))
	text := b.t("svc_title", label, len(units))
	if len(units) == 0 {
		text += "\n" + b.t("svc_none")
	}
	if more {
		text += "\n" + b.t("svc_more", maxShown)
	}
	b.show(chat, mid, text, map[string]any{"inline_keyboard": rows})
}

func (b *tgBot) unitAt(idx string) string {
	i, err := strconv.Atoi(idx)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil || i < 0 || i >= len(b.units) {
		return ""
	}
	return b.units[i]
}

func (b *tgBot) showService(chat int64, mid int, idx string) {
	unit := b.unitAt(idx)
	if unit == "" {
		b.showServices(chat, mid, "running")
		return
	}
	props := map[string]string{}
	if out, _ := runCmd(8*time.Second, "systemctl", "show", unit, "-p", "ActiveState", "-p", "SubState", "-p", "UnitFileState", "-p", "Description"); out != "" {
		for _, l := range strings.Split(out, "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				props[k] = v
			}
		}
	}
	text := fmt.Sprintf("🧩 <b>%s</b>\n%s\n%s/%s · boot: %s", html.EscapeString(unit), html.EscapeString(props["Description"]), props["ActiveState"], props["SubState"], props["UnitFileState"])
	var r1 []btn
	if props["ActiveState"] == "active" {
		r1 = row(bt(b.t("b_restart"), "a:r:"+idx), bt(b.t("b_stop"), "a:s:"+idx))
	} else {
		r1 = row(bt(b.t("b_start"), "a:t:"+idx))
	}
	b.show(chat, mid, text, kb(r1, row(bt(b.t("b_logs"), "a:l:"+idx)), row(bt(b.t("b_back"), "m:svc"))))
}

func (b *tgBot) serviceAction(chat int64, mid int, act, idx string) {
	unit := b.unitAt(idx)
	if unit == "" {
		b.showServices(chat, mid, "running")
		return
	}
	switch act {
	case "s": // ask first
		b.show(chat, mid, "❓ "+html.EscapeString(b.t("q_stop", unit)), kb(row(bt(b.t("b_yes"), "a:S:"+idx), bt(b.t("b_no"), "s:i:"+idx))))
		return
	case "l":
		out, _ := runCmd(10*time.Second, "journalctl", "-u", unit, "-n", "40", "--no-pager", "-o", "short")
		out = strings.TrimSpace(out)
		if out == "" {
			out = b.t("nologs")
		}
		if len(out) > 3400 {
			out = "…" + out[len(out)-3400:]
		}
		b.send(chat, "<pre>"+html.EscapeString(out)+"</pre>", nil)
		return
	}
	verb := map[string]string{"r": "restart", "t": "start", "S": "stop"}[act]
	if err := serviceDo(unit, verb); err != nil {
		b.send(chat, b.t("failed", html.EscapeString(err.Error())), nil)
	} else {
		time.Sleep(900 * time.Millisecond)
	}
	b.showService(chat, mid, idx)
}

func fmtUptime(s int64) string {
	d, h, m := s/86400, s%86400/3600, s%3600/60
	if d > 0 {
		return fmt.Sprintf("%dd %dh %dm", d, h, m)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}

func humanBytes(n uint64) string {
	u := []string{"B", "KB", "MB", "GB", "TB"}
	f, i := float64(n), 0
	for f >= 1024 && i < len(u)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, u[i])
}

// updateScript downloads the installer completely before running it.
func updateScript() string {
	return fmt.Sprintf(`f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl --proto '=https' -fsSL -o "$f" https://raw.githubusercontent.com/%s/main/install.sh && bash "$f"`, repoSlug)
}

// runUpdateDetached runs the installer outside the panel's own service cgroup, because the installer restarts the panel.
func runUpdateDetached() error {
	script := updateScript()
	if hasSystemd() {
		if _, err := exec.LookPath("systemd-run"); err == nil {
			return exec.Command("systemd-run", "--collect", "--quiet", "--unit=gordan-update-"+strconv.FormatInt(time.Now().Unix(), 10), "bash", "-c", script).Run()
		}
	}
	c := exec.Command("bash", "-c", script)
	return c.Start()
}
