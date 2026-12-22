(() => {
'use strict';
const BP = document.querySelector('meta[name=bp]').content;
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = s => String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

/* ------------------------------------------------------------ i18n */
const I = {
en: {
  login_title: 'Sign in', username: 'Username', password: 'Password', sign_in: 'Sign in', logout: 'Sign out',
  nav_files: 'Files', nav_overview: 'Overview', nav_services: 'Services', nav_links: 'Links', nav_settings: 'Settings',
  ok: 'OK', cancel: 'Cancel', close: 'Close', save: 'Save', saved: 'Saved', delete: 'Delete', rename: 'Rename',
  copy: 'Copy', cut: 'Cut', paste: 'Paste', download: 'Download', upload: 'Upload', upload_folder: 'Upload folder',
  new_folder: 'New folder', new_file: 'New file', refresh: 'Refresh', up: 'Parent folder', share: 'Share link',
  perms: 'Permissions', clear: 'Clear selection', name: 'Name', size: 'Size', modified: 'Modified',
  filter: 'Filter…', empty_dir: 'This folder is empty. Drop files here to upload them.',
  selected: '{0} selected', folder_name: 'Folder name', file_name: 'File name', new_name: 'New name',
  confirm_delete: 'Delete {0} item(s)? This can’t be undone.', perm_prompt: 'Permissions (octal, e.g. 755)',
  drop_here: 'Drop to upload to {0}', uploading: 'Uploading…', upload_done: 'Upload finished', clip_n: '{0} in clipboard',
  share_title: 'Create a download link', share_expires: 'Expires after', exp_1: '1 hour', exp_24: '24 hours', exp_168: '7 days',
  exp_0: 'Never', share_max: 'Max downloads (0 = unlimited)', create: 'Create', link_ready: 'Link ready',
  copy_link: 'Copy link', copied: 'Copied', links_empty: 'No active links. Select a file or folder in Files and choose Share link.',
  dl_count: '{0} downloads', dl_of: '{0} of {1} downloads', expires: 'Expires', never: 'Never', missing: 'File missing',
  ov_cpu: 'CPU', ov_mem: 'Memory', ov_swap: 'Swap', ov_disks: 'Disks', ov_net: 'Network', ov_sys: 'System',
  ov_procs: 'Top processes by memory', cores: '{0} cores', core1: '1 core', load: 'Load', used: 'used', free: 'free', of: 'of',
  uptime: 'Uptime', host: 'Hostname', os: 'System', kernel: 'Kernel', arch: 'Architecture', down_rate: 'Download', up_rate: 'Upload',
  total_rx: 'Received', total_tx: 'Sent', col_proc: 'Process', col_pid: 'PID', col_mem: 'Memory', version: 'Version',
  svc_search: 'Search services…', svc_running: 'Running', svc_failed: 'Failed', svc_all: 'All', svc_start: 'Start',
  svc_stop: 'Stop', svc_restart: 'Restart', svc_logs: 'Logs', svc_enable: 'Enable at boot', svc_disable: 'Disable at boot',
  svc_enabled: 'enabled', svc_disabled: 'disabled', svc_none: 'No services match.',
  svc_nosys: 'systemd isn’t available on this machine, so services can’t be listed.',
  svc_confirm: '{0} {1}?', svc_self: 'This is the panel itself. It will be unavailable for a few seconds.',
  set_appearance: 'Appearance', set_theme: 'Theme', theme_auto: 'Auto', theme_harbor: 'Harbor', theme_deep: 'Deep',
  theme_chalk: 'Chalk', theme_dusk: 'Dusk', set_accent: 'Accent color', accent_default: 'Theme default',
  set_glass: 'Glass effect', set_glass_hint: 'Translucent, blurred panels. Off by default because it uses more memory and GPU.',
  set_lang: 'Language', set_account: 'Account', cur_pass: 'Current password', new_user: 'New username (optional)',
  new_pass: 'New password (optional, min. 8)', update_account: 'Update account', account_done: 'Account updated. Please sign in again.',
  set_about: 'About', set_session: 'Session',
  edit_title: 'Edit {0}', unsaved: 'Discard unsaved changes?', preview: 'Preview',
  err_unauthorized: 'Your session expired. Sign in again.', err_not_found: 'Not found.', err_denied: 'Permission denied.',
  err_exists: 'Already exists.', err_protected: 'This path is protected and can’t be changed here.',
  err_into_self: 'A folder can’t be placed inside itself.', err_binary: 'This isn’t a text file, so it can’t be edited here.',
  err_too_large: 'File is too large to edit here (2 MB max).', err_bad_path: 'Invalid path.', err_locked: 'Too many attempts. Try again in a few minutes.',
  err_invalid: 'Wrong username or password.', err_error: 'Something went wrong.', err_bad_request: 'Invalid request.',
  err_csrf: 'Request blocked.', err_weak: 'Password must be at least 8 characters.', err_bad_user: 'Username: 3–32 letters, digits, . _ -',
  err_not_dir: 'That isn’t a folder.', err_net: 'Can’t reach the server.'
},
fa: {
  login_title: 'ورود', username: 'نام کاربری', password: 'رمز عبور', sign_in: 'ورود', logout: 'خروج',
  nav_files: 'فایل‌ها', nav_overview: 'نمای کلی', nav_services: 'سرویس‌ها', nav_links: 'لینک‌ها', nav_settings: 'تنظیمات',
  ok: 'تأیید', cancel: 'انصراف', close: 'بستن', save: 'ذخیره', saved: 'ذخیره شد', delete: 'حذف', rename: 'تغییر نام',
  copy: 'کپی', cut: 'برش', paste: 'چسباندن', download: 'دانلود', upload: 'آپلود', upload_folder: 'آپلود پوشه',
  new_folder: 'پوشه جدید', new_file: 'فایل جدید', refresh: 'بازخوانی', up: 'پوشه بالاتر', share: 'لینک دانلود',
  perms: 'دسترسی‌ها', clear: 'لغو انتخاب', name: 'نام', size: 'حجم', modified: 'تغییر',
  filter: 'فیلتر…', empty_dir: 'این پوشه خالیه. فایل‌ها رو اینجا بکش تا آپلود بشن.',
  selected: '{0} مورد انتخاب شده', folder_name: 'نام پوشه', file_name: 'نام فایل', new_name: 'نام جدید',
  confirm_delete: '{0} مورد حذف بشه؟ این کار برگشت‌پذیر نیست.', perm_prompt: 'دسترسی (مبنای ۸، مثل 755)',
  drop_here: 'رها کن تا در {0} آپلود بشه', uploading: 'در حال آپلود…', upload_done: 'آپلود تموم شد', clip_n: '{0} مورد در کلیپ‌بورد',
  share_title: 'ساخت لینک دانلود', share_expires: 'انقضا بعد از', exp_1: '۱ ساعت', exp_24: '۲۴ ساعت', exp_168: '۷ روز',
  exp_0: 'بدون انقضا', share_max: 'حداکثر تعداد دانلود (۰ = نامحدود)', create: 'ساخت', link_ready: 'لینک آماده‌ست',
  copy_link: 'کپی لینک', copied: 'کپی شد', links_empty: 'لینک فعالی نیست. توی فایل‌ها یه فایل یا پوشه رو انتخاب کن و «لینک دانلود» رو بزن.',
  dl_count: '{0} دانلود', dl_of: '{0} از {1} دانلود', expires: 'انقضا', never: 'بدون انقضا', missing: 'فایل پیدا نشد',
  ov_cpu: 'پردازنده', ov_mem: 'حافظه (RAM)', ov_swap: 'سواپ', ov_disks: 'دیسک‌ها', ov_net: 'شبکه', ov_sys: 'سیستم',
  ov_procs: 'پرمصرف‌ترین پردازه‌ها (حافظه)', cores: '{0} هسته', core1: '۱ هسته', load: 'بار', used: 'مصرف‌شده', free: 'آزاد', of: 'از',
  uptime: 'مدت روشن بودن', host: 'نام سرور', os: 'سیستم‌عامل', kernel: 'کرنل', arch: 'معماری', down_rate: 'دانلود', up_rate: 'آپلود',
  total_rx: 'دریافت‌شده', total_tx: 'ارسال‌شده', col_proc: 'پردازه', col_pid: 'PID', col_mem: 'حافظه', version: 'نسخه',
  svc_search: 'جستجوی سرویس…', svc_running: 'در حال اجرا', svc_failed: 'خراب', svc_all: 'همه', svc_start: 'شروع',
  svc_stop: 'توقف', svc_restart: 'ریستارت', svc_logs: 'لاگ‌ها', svc_enable: 'فعال در بوت', svc_disable: 'غیرفعال در بوت',
  svc_enabled: 'فعال', svc_disabled: 'غیرفعال', svc_none: 'سرویسی پیدا نشد.',
  svc_nosys: 'systemd روی این دستگاه نیست و نمی‌شه سرویس‌ها رو لیست کرد.',
  svc_confirm: '{1} {0}؟', svc_self: 'این خود پنله و چند ثانیه در دسترس نیست.',
  set_appearance: 'ظاهر', set_theme: 'تم', theme_auto: 'خودکار', theme_harbor: 'بندر', theme_deep: 'عمیق',
  theme_chalk: 'گچ', theme_dusk: 'غروب', set_accent: 'رنگ تأکیدی', accent_default: 'پیش‌فرض تم',
  set_glass: 'افکت شیشه‌ای', set_glass_hint: 'پنل‌های شفاف و تار. به‌طور پیش‌فرض خاموشه چون رم و GPU بیشتری می‌گیره.',
  set_lang: 'زبان', set_account: 'حساب کاربری', cur_pass: 'رمز فعلی', new_user: 'نام کاربری جدید (اختیاری)',
  new_pass: 'رمز جدید (اختیاری، حداقل ۸ کاراکتر)', update_account: 'به‌روزرسانی حساب', account_done: 'حساب به‌روز شد. دوباره وارد شو.',
  set_about: 'درباره', set_session: 'نشست',
  edit_title: 'ویرایش {0}', unsaved: 'تغییرات ذخیره‌نشده از بین بره؟', preview: 'پیش‌نمایش',
  err_unauthorized: 'نشستت تموم شده. دوباره وارد شو.', err_not_found: 'پیدا نشد.', err_denied: 'دسترسی نداری.',
  err_exists: 'از قبل وجود داره.', err_protected: 'این مسیر محافظت‌شده‌ست و از اینجا قابل تغییر نیست.',
  err_into_self: 'نمی‌شه پوشه رو داخل خودش گذاشت.', err_binary: 'این فایل متنی نیست و اینجا قابل ویرایش نیست.',
  err_too_large: 'فایل برای ویرایش اینجا زیادی بزرگه (حداکثر ۲ مگابایت).', err_bad_path: 'مسیر نامعتبره.', err_locked: 'تلاش‌های زیاد. چند دقیقه بعد دوباره امتحان کن.',
  err_invalid: 'نام کاربری یا رمز اشتباهه.', err_error: 'مشکلی پیش اومد.', err_bad_request: 'درخواست نامعتبر.',
  err_csrf: 'درخواست مسدود شد.', err_weak: 'رمز باید حداقل ۸ کاراکتر باشه.', err_bad_user: 'نام کاربری: ۳ تا ۳۲ حرف انگلیسی، عدد یا . _ -',
  err_not_dir: 'این یه پوشه نیست.', err_net: 'ارتباط با سرور برقرار نشد.'
}};
const PR = (() => { try { return JSON.parse(localStorage.getItem('gm_prefs') || '{}'); } catch { return {}; } })();
const savePrefs = () => { try { localStorage.setItem('gm_prefs', JSON.stringify(PR)); } catch {} };
let lang = PR.lang || ((navigator.language || '').toLowerCase().startsWith('fa') ? 'fa' : 'en');
const t = (k, ...a) => { let s = I[lang][k] ?? I.en[k] ?? k; a.forEach((v, i) => { s = s.replace('{' + i + '}', v); }); return s; };
const RTL = () => lang === 'fa';
function setLangAttrs() { document.documentElement.lang = lang; document.documentElement.dir = RTL() ? 'rtl' : 'ltr'; }

/* ------------------------------------------------------------ icons */
const ICONS = {
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  file: '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4"/>',
  image: '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="1.6"/><path d="m21 16-5-5-8 8"/>',
  archive: '<rect x="3" y="4" width="18" height="5" rx="1"/><path d="M5 9v10h14V9M10 13h4"/>',
  code: '<path d="m8 8-4 4 4 4M16 8l4 4-4 4M13.5 6l-3 12"/>',
  link: '<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>',
  upload: '<path d="M12 16V4M7 9l5-5 5 5M4 20h16"/>',
  download: '<path d="M12 4v12M7 11l5 5 5-5M4 20h16"/>',
  folderup: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M12 16v-6M9.5 12.5 12 10l2.5 2.5"/>',
  folderplus: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M12 10v6M9 13h6"/>',
  fileplus: '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M12 11v6M9 14h6"/>',
  refresh: '<path d="M20 11a8 8 0 1 0-2.3 5.7M20 5v6h-6"/>',
  trash: '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"/>',
  copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V6a2 2 0 0 1 2-2h8"/>',
  cut: '<circle cx="6" cy="6" r="2.5"/><circle cx="6" cy="18" r="2.5"/><path d="m8 7.5 12 9M8 16.5l12-9"/>',
  paste: '<rect x="6" y="5" width="12" height="16" rx="2"/><path d="M9 5V4h6v1M9 11h6M9 15h6"/>',
  edit: '<path d="M4 20h4L19 9l-4-4L4 16z"/>',
  key: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  search: '<circle cx="11" cy="11" r="6"/><path d="m20 20-4-4"/>',
  gauge: '<path d="M4 18a8 8 0 1 1 16 0"/><path d="m12 18 4-6"/>',
  server: '<rect x="3" y="4" width="18" height="6" rx="1.5"/><rect x="3" y="14" width="18" height="6" rx="1.5"/><path d="M7 7h.01M7 17h.01"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M18.4 5.6l-2.1 2.1M7.7 16.3l-2.1 2.1"/>',
  logout: '<path d="M10 4H5v16h5M15 8l4 4-4 4M19 12H9"/>',
  play: '<path d="M8 5v14l11-7z"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="1.5"/>',
  logs: '<path d="M5 4h14v16H5zM9 9h6M9 13h6M9 17h3"/>',
  x: '<path d="M6 6l12 12M18 6 6 18"/>',
  up: '<path d="M12 19V6M6 11l6-6 6 6"/>',
  sortdown: '<path d="m7 10 5 5 5-5"/>',
  check: '<path d="m5 12 5 5 9-10"/>',
  logo: '<path d="M17 8.5A6.5 6.5 0 1 0 18.5 13H12"/>'
};
const ic = (n, cls = '') => `<svg class="ic ${cls}" aria-hidden="true" viewBox="0 0 24 24">${ICONS[n] || ''}</svg>`;

/* ------------------------------------------------------------ helpers */
const S = { view: 'files', path: '/', parent: '', entries: [], sel: new Set(), clip: null, sort: { key: 'name', dir: 1 }, filter: '', svc: { filter: 'running', q: '', list: null }, timer: null };
const fmtBytes = n => { n = Number(n) || 0; const u = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0; while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; } return (i ? n.toFixed(n >= 100 ? 0 : 1) : n) + ' ' + u[i]; };
const fmtDate = s => { try { return new Date(s * 1000).toLocaleString(lang === 'fa' ? 'fa-IR-u-nu-latn' : undefined, { dateStyle: 'short', timeStyle: 'short' }); } catch { return ''; } };
const fmtUp = s => { const d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60); return (d ? d + (lang === 'fa' ? ' روز ' : 'd ') : '') + h + (lang === 'fa' ? ' ساعت ' : 'h ') + m + (lang === 'fa' ? ' دقیقه' : 'm'); };
const join = (a, b) => (a === '/' ? '' : a) + '/' + b;
const base = p => p.replace(/\/+$/, '').split('/').pop() || '/';
const ext = n => (n.includes('.') ? n.split('.').pop().toLowerCase() : '');
const IMG = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'ico']);
const ARC = new Set(['zip', 'gz', 'tgz', 'tar', 'xz', 'bz2', '7z', 'rar', 'deb', 'rpm']);
const CODE = new Set(['js', 'ts', 'py', 'go', 'rs', 'c', 'h', 'cpp', 'java', 'sh', 'json', 'yml', 'yaml', 'toml', 'html', 'css', 'conf', 'service', 'xml', 'sql', 'md', 'php', 'rb', 'ini', 'env']);
const fileIcon = e => e.is_dir ? 'folder' : IMG.has(ext(e.name)) ? 'image' : ARC.has(ext(e.name)) ? 'archive' : CODE.has(ext(e.name)) ? 'code' : 'file';
const pctCls = p => p >= 90 ? 'bad' : p >= 75 ? 'warn' : '';
const meter = p => `<div class="meter ${pctCls(p)}" role="progressbar" aria-valuenow="${Math.round(p)}" aria-valuemin="0" aria-valuemax="100"><i style="width:${Math.min(100, Math.max(0, p)).toFixed(1)}%"></i></div>`;

function toast(msg, err = false) {
  const el = document.createElement('div');
  el.className = 'toast' + (err ? ' err' : '');
  el.textContent = msg;
  $('#toasts').appendChild(el);
  setTimeout(() => el.remove(), err ? 5000 : 2800);
}
const fail = e => {
  if (e && e.status === 401) return;
  const k = 'err_' + (e && e.message);
  const known = I.en[k];
  toast(known ? t(k) + (e.message === 'error' && e.detail ? ' ' + e.detail : '') : (e && e.message === 'Failed to fetch' ? t('err_net') : String((e && e.message) || e)), true);
};

class ApiError extends Error {}
async function api(path, opt = {}) {
  const o = { credentials: 'same-origin', headers: { 'X-Requested-With': 'gordan' } };
  if (opt.json !== undefined) { o.method = 'POST'; o.headers['Content-Type'] = 'application/json'; o.body = JSON.stringify(opt.json); }
  let r;
  try { r = await fetch(BP + '/api/' + path, o); } catch (e) { throw Object.assign(new ApiError('Failed to fetch'), { status: 0 }); }
  let data = null;
  try { data = await r.json(); } catch {}
  if (r.status === 401 && path !== 'login' && data && data.error === 'unauthorized') { showLogin(); throw Object.assign(new ApiError('unauthorized'), { status: 401 }); }
  if (!r.ok) throw Object.assign(new ApiError((data && data.error) || 'error'), { status: r.status, detail: data && data.detail });
  return data;
}

/* dialogs (native <dialog>) */
function openDialog(html, { wide = false } = {}) {
  const d = $('#dlg');
  d.className = wide ? 'wide' : '';
  d.innerHTML = html;
  d.returnValue = '';
  d.onclose = null;
  d.showModal();
  return d;
}
const btns = (okLabel, danger) => `<div class="actions"><button type="button" class="btn ghost" data-close>${esc(t('cancel'))}</button><button class="btn ${danger ? 'danger' : 'primary'}" value="ok">${esc(okLabel || t('ok'))}</button></div>`;
function bindClose(d) { $$('[data-close]', d).forEach(b => b.addEventListener('click', () => d.close('cancel'))); }
function promptBox(title, label, value = '', okLabel) {
  return new Promise(res => {
    const d = openDialog(`<form method="dialog" class="dlg"><h3>${esc(title)}</h3><label class="f">${esc(label)}<input type="text" name="v" value="${esc(value)}" autocomplete="off" spellcheck="false" dir="auto"></label>${btns(okLabel)}</form>`);
    bindClose(d);
    const f = d.firstElementChild;
    d.onclose = () => res(d.returnValue === 'ok' ? f.v.value.trim() : null);
    f.v.focus(); f.v.select();
  });
}
function confirmBox(title, text, okLabel, danger = true) {
  return new Promise(res => {
    const d = openDialog(`<form method="dialog" class="dlg"><h3>${esc(title)}</h3><p style="margin:0;color:var(--muted)">${esc(text)}</p>${btns(okLabel, danger)}</form>`);
    bindClose(d);
    d.onclose = () => res(d.returnValue === 'ok');
  });
}
function infoBox(html, { wide = false } = {}) {
  const d = openDialog(`<div class="dlg">${html}<div class="actions"><button type="button" class="btn" data-close>${esc(t('close'))}</button></div></div>`, { wide });
  bindClose(d);
  return d;
}

/* ------------------------------------------------------------ prefs / theme */
const ACCENTS = ['#2f6fde', '#7a4fd6', '#d14b7a', '#e0782b', '#2e9e5b'];
function lum(hex) { const n = parseInt(hex.slice(1), 16), c = [n >> 16 & 255, n >> 8 & 255, n & 255].map(v => { v /= 255; return v <= .03928 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4; }); return .2126 * c[0] + .7152 * c[1] + .0722 * c[2]; }
function applyPrefs() {
  const th = !PR.theme || PR.theme === 'auto' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'deep' : 'harbor') : PR.theme;
  const root = document.documentElement;
  root.dataset.theme = th;
  if (PR.accent) { root.style.setProperty('--accent', PR.accent); root.style.setProperty('--accent-ink', lum(PR.accent) > .45 ? '#10151a' : '#ffffff'); }
  else { root.style.removeProperty('--accent'); root.style.removeProperty('--accent-ink'); }
  document.body.classList.toggle('glass', !!PR.glass);
}
matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => { if (!PR.theme || PR.theme === 'auto') applyPrefs(); });

/* ------------------------------------------------------------ login + shell */
const NAV = [['files', 'folder'], ['overview', 'gauge'], ['services', 'server'], ['links', 'link'], ['settings', 'gear']];
function stopTimer() { if (S.timer) { clearInterval(S.timer); S.timer = null; } }

function showLogin(msg = '') {
  stopTimer();
  $('#app').innerHTML = `<div class="login"><button class="btn sm corner" id="lg">${lang === 'fa' ? 'English' : 'فارسی'}</button>
  <div class="card"><div class="brand"><span class="logo">${ic('logo')}</span><span>Gordan Manage Panel</span></div>
  <form id="lf" autocomplete="on"><label class="f">${esc(t('username'))}<input type="text" name="u" autocomplete="username" autocapitalize="none" spellcheck="false" required></label>
  <label class="f">${esc(t('password'))}<input type="password" name="p" autocomplete="current-password" required></label>
  <button class="btn primary">${esc(t('sign_in'))}</button><p class="err-line" id="le" role="alert">${esc(msg)}</p></form></div></div>`;
  $('#lg').onclick = () => { lang = lang === 'fa' ? 'en' : 'fa'; PR.lang = lang; savePrefs(); setLangAttrs(); showLogin(); };
  $('#lf').onsubmit = async ev => {
    ev.preventDefault();
    const f = ev.target, b = $('button.primary', f);
    b.disabled = true;
    try { await api('login', { json: { username: f.u.value.trim(), password: f.p.value } }); await boot(); }
    catch (e) { $('#le').textContent = I.en['err_' + e.message] ? t('err_' + e.message) : t('err_error'); b.disabled = false; }
  };
  $('#lf').u.focus();
}

function renderShell() {
  const items = NAV.map(([k, i]) => `<button class="navbtn" data-v="${k}">${ic(i)}<span>${esc(t('nav_' + k))}</span></button>`).join('');
  const tabs = NAV.map(([k, i]) => `<button data-v="${k}">${ic(i)}<span>${esc(t('nav_' + k))}</span></button>`).join('');
  $('#app').innerHTML = `<div class="shell"><aside class="rail"><div class="brand"><span class="logo">${ic('logo')}</span><span>Gordan</span></div>${items}
  <div class="rail-foot"><b>${esc(S.user || '')}</b><button class="btn ghost sm" id="lo" title="${esc(t('logout'))}">${ic('logout')}</button></div></aside>
  <main id="main"></main></div><nav class="tabbar" aria-label="Main">${tabs}</nav><div class="uploads" id="uploads"></div>`;
  $$('[data-v]').forEach(b => b.addEventListener('click', () => setView(b.dataset.v)));
  $('#lo').onclick = logout;
}
async function logout() { try { await api('logout', { json: {} }); } catch {} showLogin(); }

function setView(v) {
  stopTimer();
  S.view = v; PR.view = v; savePrefs();
  $$('[data-v]').forEach(b => b.setAttribute('aria-current', b.dataset.v === v ? 'page' : 'false'));
  ({ files: viewFiles, overview: viewOverview, services: viewServices, links: viewLinks, settings: viewSettings })[v]();
  window.scrollTo(0, 0);
}
const head = (title, extra = '') => `<div class="pagehead"><h1>${esc(title)}</h1>${extra}</div>`;

/* ------------------------------------------------------------ files */
function viewFiles() {
  $('#main').innerHTML = `<section id="fv">${head(t('nav_files'))}
  <div class="bar"><button class="btn" id="b-up" title="${esc(t('up'))}">${ic('up')}</button>
  <div class="pathbox" id="pbox"><div class="crumbs" id="crumbs"></div><input type="text" id="pathin" hidden spellcheck="false" autocomplete="off"></div>
  <button class="btn" id="b-ref" title="${esc(t('refresh'))}">${ic('refresh')}</button></div>
  <div class="tools"><button class="btn primary" id="b-up-f">${ic('upload')}<span class="lbl">${esc(t('upload'))}</span></button>
  <button class="btn" id="b-up-d" title="${esc(t('upload_folder'))}">${ic('folderup')}<span class="lbl">${esc(t('upload_folder'))}</span></button>
  <button class="btn" id="b-mkdir" title="${esc(t('new_folder'))}">${ic('folderplus')}<span class="lbl">${esc(t('new_folder'))}</span></button>
  <button class="btn" id="b-newf" title="${esc(t('new_file'))}">${ic('fileplus')}<span class="lbl">${esc(t('new_file'))}</span></button>
  <button class="btn" id="b-paste" hidden>${ic('paste')}<span class="lbl" id="pl"></span></button>
  <label class="grow" style="position:relative;display:block"><input type="text" id="flt" placeholder="${esc(t('filter'))}" value="${esc(S.filter)}" style="padding-inline-start:34px" aria-label="${esc(t('filter'))}"><span style="position:absolute;inset-inline-start:10px;top:50%;transform:translateY(-50%);color:var(--muted);display:flex">${ic('search')}</span></label></div>
  <div class="selbar" id="selbar" hidden></div>
  <div class="list panel" id="list"></div>
  <input type="file" id="fin" multiple hidden><input type="file" id="din" webkitdirectory hidden></section>`;
  $('#b-up').onclick = () => S.parent && loadDir(S.parent);
  $('#b-ref').onclick = () => loadDir(S.path, true);
  $('#b-up-f').onclick = () => $('#fin').click();
  $('#b-up-d').onclick = () => $('#din').click();
  $('#fin').onchange = e => { uploadItems([...e.target.files].map(f => ({ file: f, rel: f.name }))); e.target.value = ''; };
  $('#din').onchange = e => { uploadItems([...e.target.files].map(f => ({ file: f, rel: f.webkitRelativePath || f.name }))); e.target.value = ''; };
  $('#b-mkdir').onclick = async () => { const n = await promptBox(t('new_folder'), t('folder_name')); if (n) act(() => api('fs/mkdir', { json: { path: join(S.path, n) } })); };
  $('#b-newf').onclick = async () => { const n = await promptBox(t('new_file'), t('file_name')); if (n) act(() => api('fs/newfile', { json: { path: join(S.path, n) } })); };
  $('#b-paste').onclick = doPaste;
  $('#flt').oninput = e => { S.filter = e.target.value; renderList(); };
  const pb = $('#pbox'), pin = $('#pathin');
  pb.onclick = e => { if (e.target === pb || e.target.id === 'crumbs') { $('#crumbs').hidden = true; pin.hidden = false; pin.value = S.path; pin.focus(); pin.select(); } };
  const closePin = () => { pin.hidden = true; $('#crumbs').hidden = false; };
  pin.onkeydown = e => { if (e.key === 'Enter') { const v = pin.value.trim(); closePin(); loadDir(v || '/'); } else if (e.key === 'Escape') closePin(); };
  pin.onblur = closePin;
  const L = $('#list');
  L.addEventListener('click', onListClick);
  L.addEventListener('change', e => { if (e.target.matches('.chk input')) toggleSel(e.target.closest('.row').dataset.n, e.target.checked); });
  setupDrop(L);
  loadDir(PR.path || S.path || '/');
}
const act = async (fn, after) => { try { await fn(); await loadDir(S.path, true); if (after) after(); } catch (e) { fail(e); } };

async function loadDir(p, keep = false) {
  try {
    const d = await api('fs/list?path=' + encodeURIComponent(p));
    S.path = d.path; S.parent = d.parent; S.entries = d.entries;
    if (keep) { const names = new Set(d.entries.map(e => e.name)); S.sel = new Set([...S.sel].filter(n => names.has(n))); } else S.sel.clear();
    PR.path = S.path; savePrefs();
    if (S.view !== 'files' || !$('#list')) return;
    renderCrumbs(); renderList(); renderSelbar();
  } catch (e) {
    fail(e);
    if (!S.entries.length && S.path !== '/' && p !== '/') loadDir('/');
  }
}
function renderCrumbs() {
  const parts = S.path.split('/').filter(Boolean);
  let acc = '', h = `<button data-p="/">/</button>`;
  parts.forEach((x, i) => { acc += '/' + x; h += `${i ? '<i>/</i>' : ''}<button data-p="${esc(acc)}">${esc(x)}</button>`; });
  const c = $('#crumbs'); c.innerHTML = h;
  $$('button', c).forEach(b => b.onclick = ev => { ev.stopPropagation(); loadDir(b.dataset.p); });
  c.scrollLeft = c.scrollWidth;
  $('#b-up').disabled = !S.parent;
}
function visibleEntries() {
  const q = S.filter.trim().toLowerCase();
  const { key, dir } = S.sort;
  return S.entries.filter(e => !q || e.name.toLowerCase().includes(q)).sort((a, b) => {
    if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1;
    const v = key === 'size' ? a.size - b.size : key === 'mtime' ? a.mtime - b.mtime : a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' });
    return v * dir;
  });
}
function renderList() {
  const L = $('#list'); if (!L) return;
  const es = visibleEntries();
  const arrow = k => S.sort.key === k ? `<span style="display:inline-flex;transform:${S.sort.dir > 0 ? 'none' : 'rotate(180deg)'}">${ic('sortdown')}</span>` : '';
  let h = `<div class="row head"><span></span><button data-s="name">${esc(t('name'))}${arrow('name')}</button><button data-s="size">${esc(t('size'))}${arrow('size')}</button><button class="h-time" data-s="mtime">${esc(t('modified'))}${arrow('mtime')}</button><span class="c-perm"></span></div>`;
  if (!es.length) h += `<div class="empty">${esc(t('empty_dir'))}</div>`;
  for (const e of es) {
    const on = S.sel.has(e.name);
    h += `<div class="row${on ? ' sel' : ''}" data-n="${esc(e.name)}"><label class="chk"><input type="checkbox" ${on ? 'checked' : ''} aria-label="${esc(e.name)}"></label>
    <button class="nm" data-open><span class="ic-wrap">${ic(fileIcon(e), e.is_dir ? 'dir' : 'fl')}</span><span class="txt"><span class="name"><bdi>${esc(e.name)}</bdi>${e.is_link ? ' ↗' : ''}</span><span class="meta"><bdi>${fmtDate(e.mtime)}</bdi></span></span></button>
    <span class="c-size">${e.is_dir ? '' : fmtBytes(e.size)}</span><span class="c-time">${fmtDate(e.mtime)}</span><span class="c-perm mono" title="${esc(e.owner + ' ' + e.perm)}">${esc(e.mode.slice(1))}</span></div>`;
  }
  L.innerHTML = h;
  $$('[data-s]', L).forEach(b => b.onclick = () => { const k = b.dataset.s; S.sort = { key: k, dir: S.sort.key === k ? -S.sort.dir : 1 }; renderList(); });
  const pb = $('#b-paste');
  if (S.clip) { pb.hidden = false; $('#pl').textContent = t('paste') + ' (' + S.clip.paths.length + ')'; } else pb.hidden = true;
}
function onListClick(e) {
  const row = e.target.closest('.row'); if (!row || row.classList.contains('head')) return;
  const name = row.dataset.n;
  if (e.target.closest('[data-open]')) { openEntry(name); return; }
  if (e.target.closest('.chk')) return;
  toggleSel(name, !S.sel.has(name));
}
function toggleSel(name, on) {
  if (on) S.sel.add(name); else S.sel.delete(name);
  const row = $$('.row', $('#list')).find(r => r.dataset.n === name);
  if (row) { row.classList.toggle('sel', on); $('input', row).checked = on; }
  renderSelbar();
}
function renderSelbar() {
  const bar = $('#selbar'); if (!bar) return;
  const n = S.sel.size;
  bar.hidden = n === 0;
  if (!n) return;
  const one = n === 1, b = (id, i, l, cls = '') => `<button class="btn sm ${cls}" data-a="${id}" title="${esc(l)}">${ic(i)}<span class="lbl">${esc(l)}</span></button>`;
  bar.innerHTML = `<span class="cnt">${esc(t('selected', n))}</span>${b('dl', 'download', t('download'))}${one ? b('share', 'link', t('share')) : ''}${b('copy', 'copy', t('copy'))}${b('cut', 'cut', t('cut'))}${one ? b('ren', 'edit', t('rename')) : ''}${one ? b('perm', 'key', t('perms')) : ''}${b('del', 'trash', t('delete'), 'danger')}<button class="btn sm ghost" data-a="clr" title="${esc(t('clear'))}">${ic('x')}</button>`;
  $$('[data-a]', bar).forEach(x => x.onclick = () => selAction(x.dataset.a));
}
const selPaths = () => [...S.sel].map(n => join(S.path, n));
async function selAction(a) {
  const names = [...S.sel], paths = selPaths();
  if (a === 'clr') { S.sel.clear(); renderList(); renderSelbar(); }
  else if (a === 'dl') dl(paths);
  else if (a === 'copy' || a === 'cut') { S.clip = { mode: a, paths }; S.sel.clear(); renderList(); renderSelbar(); toast(t('clip_n', paths.length)); }
  else if (a === 'del') { if (await confirmBox(t('delete'), t('confirm_delete', names.length), t('delete'))) act(() => api('fs/delete', { json: { paths } }), () => { S.sel.clear(); renderSelbar(); }); }
  else if (a === 'ren') { const v = await promptBox(t('rename'), t('new_name'), names[0]); if (v && v !== names[0]) act(() => api('fs/rename', { json: { from: paths[0], to: join(S.path, v) } })); }
  else if (a === 'perm') { const cur = S.entries.find(e => e.name === names[0]); const v = await promptBox(t('perms'), t('perm_prompt'), cur ? cur.mode.slice(1) : '644'); if (v) act(() => api('fs/chmod', { json: { path: paths[0], mode: v } })); }
  else if (a === 'share') shareDialog(paths[0]);
}
async function doPaste() {
  if (!S.clip) return;
  const c = S.clip;
  try { await api(c.mode === 'cut' ? 'fs/move' : 'fs/copy', { json: { from: c.paths, to: S.path } }); if (c.mode === 'cut') S.clip = null; await loadDir(S.path, true); } catch (e) { fail(e); }
}
function dl(paths) {
  const a = document.createElement('a');
  a.href = BP + '/api/download?' + paths.map(p => 'path=' + encodeURIComponent(p)).join('&');
  a.download = ''; document.body.appendChild(a); a.click(); a.remove();
}
function openEntry(name) {
  const e = S.entries.find(x => x.name === name); if (!e) return;
  const full = join(S.path, name);
  if (e.is_dir) return loadDir(full);
  if (IMG.has(ext(name)) && ext(name) !== 'svg') {
    const d = infoBox(`<h3>${esc(name)}</h3><img class="pv" src="${BP}/api/download?inline=1&path=${encodeURIComponent(full)}" alt="${esc(name)}">`, { wide: true });
    const dlb = document.createElement('button'); dlb.className = 'btn'; dlb.innerHTML = ic('download') + esc(t('download')); dlb.onclick = () => dl([full]);
    $('.actions', d).prepend(dlb); return;
  }
  openEditor(full, name);
}
async function openEditor(full, name) {
  let data;
  try { data = await api('fs/read?path=' + encodeURIComponent(full)); }
  catch (e) { if (['binary', 'too_large'].includes(e.message)) { toast(t('err_' + e.message), true); dl([full]); } else fail(e); return; }
  const d = openDialog(`<div class="dlg"><h3 dir="auto">${esc(t('edit_title', name))}</h3><textarea class="ed" id="edt" spellcheck="false" dir="ltr"></textarea>
  <div class="actions"><button type="button" class="btn" id="e-dl">${ic('download')}${esc(t('download'))}</button><button type="button" class="btn ghost" id="e-x">${esc(t('close'))}</button><button type="button" class="btn primary" id="e-s">${ic('check')}${esc(t('save'))}</button></div></div>`, { wide: true });
  const ta = $('#edt', d); ta.value = data.content;
  let orig = data.content;
  const save = async () => { try { await api('fs/write', { json: { path: full, content: ta.value } }); orig = ta.value; toast(t('saved')); loadDir(S.path, true); } catch (e) { fail(e); } };
  $('#e-s', d).onclick = save;
  $('#e-dl', d).onclick = () => dl([full]);
  $('#e-x', d).onclick = () => d.close();
  d.addEventListener('cancel', ev => { if (ta.value !== orig && !confirm(t('unsaved'))) ev.preventDefault(); });
  ta.addEventListener('keydown', e => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') { e.preventDefault(); save(); }
    if (e.key === 'Tab') { e.preventDefault(); const s = ta.selectionStart; ta.setRangeText('\t', s, ta.selectionEnd, 'end'); }
  });
  ta.focus();
}

/* share dialog */
function shareDialog(full) {
  const d = openDialog(`<form method="dialog" class="dlg"><h3>${esc(t('share_title'))}</h3><p class="sub mono" dir="ltr" style="margin:0 0 12px;overflow-wrap:anywhere">${esc(full)}</p>
  <label class="f">${esc(t('share_expires'))}<select name="h"><option value="1">${esc(t('exp_1'))}</option><option value="24" selected>${esc(t('exp_24'))}</option><option value="168">${esc(t('exp_168'))}</option><option value="0">${esc(t('exp_0'))}</option></select></label>
  <label class="f">${esc(t('share_max'))}<input type="number" name="m" min="0" value="0"></label>${btns(t('create'))}</form>`);
  bindClose(d);
  const f = d.firstElementChild;
  f.onsubmit = async ev => {
    ev.preventDefault();
    try {
      const r = await api('share/create', { json: { path: full, hours: +f.h.value, max: +f.m.value || 0 } });
      d.close('cancel');
      showLink(shareUrl(r.token, r.name));
    } catch (e) { fail(e); }
  };
}
const shareUrl = (tok, name) => location.origin + BP + '/s/' + tok + '/' + encodeURIComponent(name);
async function copyText(s) { try { await navigator.clipboard.writeText(s); toast(t('copied')); } catch { const i = $('#lnk'); if (i) { i.select(); document.execCommand('copy'); toast(t('copied')); } } }
function showLink(url) {
  const d = infoBox(`<h3>${esc(t('link_ready'))}</h3><div class="linkbox"><input type="text" id="lnk" readonly dir="ltr" value="${esc(url)}"><button class="btn primary" id="lcp">${ic('copy')}${esc(t('copy_link'))}</button></div>`);
  $('#lnk', d).select(); $('#lcp', d).onclick = () => copyText(url);
}

/* upload + drag and drop */
function setupDrop(L) {
  let depth = 0, veil = null;
  const show = () => { if (veil) return; veil = document.createElement('div'); veil.className = 'dropveil'; veil.textContent = t('drop_here', S.path); L.appendChild(veil); };
  const hide = () => { depth = 0; if (veil) { veil.remove(); veil = null; } };
  L.addEventListener('dragenter', e => { if ([...e.dataTransfer.types].includes('Files')) { e.preventDefault(); depth++; show(); } });
  L.addEventListener('dragover', e => { if ([...e.dataTransfer.types].includes('Files')) e.preventDefault(); });
  L.addEventListener('dragleave', () => { if (--depth <= 0) hide(); });
  L.addEventListener('drop', async e => {
    e.preventDefault(); hide();
    const items = [...e.dataTransfer.items || []].map(i => i.webkitGetAsEntry && i.webkitGetAsEntry()).filter(Boolean);
    const out = [];
    const walk = async (en, pre) => {
      if (en.isFile) { const f = await new Promise(r => en.file(r, () => r(null))); if (f) out.push({ file: f, rel: pre + en.name }); }
      else if (en.isDirectory) {
        const rd = en.createReader(); let batch;
        do { batch = await new Promise(r => rd.readEntries(r, () => r([]))); for (const c of batch) await walk(c, pre + en.name + '/'); } while (batch.length);
      }
    };
    if (items.length) for (const en of items) await walk(en, ''); else for (const f of e.dataTransfer.files) out.push({ file: f, rel: f.name });
    uploadItems(out);
  });
}
let uploading = false;
const upQueue = [];
function uploadItems(list) { upQueue.push(...list); if (!uploading) runUploads(); }
async function runUploads() {
  uploading = true;
  const box = $('#uploads'); let okCount = 0;
  while (upQueue.length) {
    const { file, rel } = upQueue.shift();
    const parts = rel.split('/'); const fname = parts.pop();
    const dir = parts.length ? join(S.path, parts.join('/')) : S.path;
    const el = document.createElement('div'); el.className = 'up panel';
    el.innerHTML = `<div class="t"><span dir="auto">${esc(rel)}</span><span class="pc">0%</span></div>${meter(0)}`;
    box.appendChild(el);
    try {
      await new Promise((res, rej) => {
        const x = new XMLHttpRequest();
        x.open('POST', BP + '/api/upload?dir=' + encodeURIComponent(dir));
        x.setRequestHeader('X-Requested-With', 'gordan');
        x.upload.onprogress = ev => { if (ev.lengthComputable) { const p = ev.loaded / ev.total * 100; $('.pc', el).textContent = Math.round(p) + '%'; $('.meter i', el).style.width = p + '%'; } };
        x.onload = () => { if (x.status === 401) { showLogin(); rej(Object.assign(new Error('unauthorized'), { status: 401 })); } else if (x.status >= 200 && x.status < 300) res(); else { let m = 'error'; try { m = JSON.parse(x.responseText).error; } catch {} rej(new Error(m)); } };
        x.onerror = () => rej(new Error('Failed to fetch'));
        const fd = new FormData(); fd.append('f', file, fname); x.send(fd);
      });
      okCount++;
    } catch (e) { fail(e); }
    el.remove();
  }
  uploading = false;
  if (okCount) { toast(t('upload_done')); if (S.view === 'files') loadDir(S.path, true); }
}

/* ------------------------------------------------------------ overview */
function viewOverview() {
  $('#main').innerHTML = `${head(t('nav_overview'))}<div class="grid" id="ov"></div>`;
  const tick = async () => {
    if (document.hidden || S.view !== 'overview') return;
    try { paintOverview(await api('sys')); } catch (e) { if (e.status !== 401) {} }
  };
  tick(); S.timer = setInterval(tick, 3000);
}
function paintOverview(d) {
  const ov = $('#ov'); if (!ov) return;
  const mem = d.mem, mp = mem.total ? mem.used / mem.total * 100 : 0, sp = mem.swap_total ? mem.swap_used / mem.swap_total * 100 : 0, cp = d.cpu.usage || 0;
  const disks = d.disks.map(k => { const p = k.total ? k.used / k.total * 100 : 0; return `<div class="disk"><div class="rowline"><b class="mono" dir="ltr">${esc(k.mount)}</b><bdi class="sub">${fmtBytes(k.used)} / ${fmtBytes(k.total)} · ${p.toFixed(0)}%</bdi></div>${meter(p)}</div>`; }).join('');
  const procs = d.procs.map(p => `<tr><td dir="auto">${esc(p.name)}</td><td class="num mono">${p.pid}</td><td class="num"><bdi>${fmtBytes(p.rss)}</bdi></td></tr>`).join('');
  ov.innerHTML = `
  <div class="card"><h2>${esc(t('ov_cpu'))}</h2><div class="rowline"><span class="big">${cp.toFixed(0)}%</span><span class="sub">${esc(d.cpu.cores === 1 ? t('core1') : t('cores', d.cpu.cores))} · ${esc(t('load'))} ${esc(d.load.join(' '))}</span></div>${meter(cp)}<p class="sub" style="margin:10px 0 0" dir="ltr">${esc(d.cpu.model || '')}</p></div>
  <div class="card"><h2>${esc(t('ov_mem'))}</h2><div class="rowline"><span class="big">${mp.toFixed(0)}%</span><span class="sub"><bdi>${fmtBytes(mem.used)}</bdi> ${esc(t('of'))} <bdi>${fmtBytes(mem.total)}</bdi></span></div>${meter(mp)}
  ${mem.swap_total ? `<div class="rowline" style="margin-top:14px"><span>${esc(t('ov_swap'))}</span><span class="sub"><bdi>${fmtBytes(mem.swap_used)}</bdi> ${esc(t('of'))} <bdi>${fmtBytes(mem.swap_total)}</bdi></span></div>${meter(sp)}` : ''}</div>
  <div class="card"><h2>${esc(t('ov_net'))}</h2><dl class="kv"><dt>${esc(t('down_rate'))}</dt><dd><bdi>${fmtBytes(d.net.rx_rate)}/s</bdi></dd><dt>${esc(t('up_rate'))}</dt><dd><bdi>${fmtBytes(d.net.tx_rate)}/s</bdi></dd><dt>${esc(t('total_rx'))}</dt><dd><bdi>${fmtBytes(d.net.rx)}</bdi></dd><dt>${esc(t('total_tx'))}</dt><dd><bdi>${fmtBytes(d.net.tx)}</bdi></dd></dl></div>
  <div class="card"><h2>${esc(t('ov_disks'))}</h2>${disks || '—'}</div>
  <div class="card"><h2>${esc(t('ov_sys'))}</h2><dl class="kv"><dt>${esc(t('host'))}</dt><dd>${esc(d.hostname)}</dd><dt>${esc(t('os'))}</dt><dd>${esc(d.os)}</dd><dt>${esc(t('kernel'))}</dt><dd dir="ltr">${esc(d.kernel)}</dd><dt>${esc(t('arch'))}</dt><dd>${esc(d.arch)}</dd><dt>${esc(t('uptime'))}</dt><dd>${esc(fmtUp(d.uptime))}</dd></dl></div>
  <div class="card wide"><h2>${esc(t('ov_procs'))}</h2><div style="overflow-x:auto"><table class="t"><thead><tr><th>${esc(t('col_proc'))}</th><th>${esc(t('col_pid'))}</th><th>${esc(t('col_mem'))}</th></tr></thead><tbody>${procs}</tbody></table></div></div>`;
}

/* ------------------------------------------------------------ services */
function viewServices() {
  $('#main').innerHTML = `${head(t('nav_services'), `<button class="btn" id="sr" title="${esc(t('refresh'))}">${ic('refresh')}</button>`)}
  <div class="tools"><div class="chips" id="chips"></div><label class="grow" style="display:block"><input type="text" id="sq" placeholder="${esc(t('svc_search'))}" value="${esc(S.svc.q)}" aria-label="${esc(t('svc_search'))}"></label></div>
  <div class="panel" style="border-radius:var(--radius);overflow:hidden" id="sl"></div>`;
  $('#sr').onclick = loadServices;
  $('#sq').oninput = e => { S.svc.q = e.target.value; paintServices(); };
  loadServices();
}
async function loadServices() {
  try { const d = await api('services'); S.svc.list = d.available ? d.services : null; S.svc.none = !d.available; paintServices(); } catch (e) { fail(e); }
}
function paintServices() {
  const sl = $('#sl'); if (!sl) return;
  if (S.svc.none) { sl.innerHTML = `<div class="empty">${esc(t('svc_nosys'))}</div>`; $('#chips').innerHTML = ''; return; }
  const all = S.svc.list || [];
  const cnt = { running: all.filter(s => s.sub === 'running').length, failed: all.filter(s => s.active === 'failed').length, all: all.length };
  $('#chips').innerHTML = ['running', 'failed', 'all'].map(k => `<button class="chip" data-f="${k}" aria-pressed="${S.svc.filter === k}">${esc(t('svc_' + k))} · ${cnt[k]}</button>`).join('');
  $$('#chips [data-f]').forEach(b => b.onclick = () => { S.svc.filter = b.dataset.f; paintServices(); });
  const q = S.svc.q.trim().toLowerCase();
  const rows = all.filter(s => (S.svc.filter === 'all' || (S.svc.filter === 'running' ? s.sub === 'running' : s.active === 'failed')) && (!q || (s.unit + ' ' + s.desc).toLowerCase().includes(q)));
  if (!rows.length) { sl.innerHTML = `<div class="empty">${esc(t('svc_none'))}</div>`; return; }
  sl.innerHTML = rows.map(s => {
    const run = s.sub === 'running', bad = s.active === 'failed';
    const en = s.enabled === 'enabled', canEn = ['enabled', 'disabled'].includes(s.enabled);
    const b = (a, i, l) => `<button class="btn sm" data-u="${esc(s.unit)}" data-a="${a}">${ic(i)}<span>${esc(l)}</span></button>`;
    return `<div class="item"><div class="main"><div class="ttl"><span class="dot ${run ? 'ok' : bad ? 'bad' : ''}"></span><span dir="ltr">${esc(s.unit)}</span>${s.enabled ? `<span class="badge">${esc(en ? t('svc_enabled') : t('svc_disabled'))}</span>` : ''}</div><div class="desc" dir="auto">${esc(s.desc)}</div></div>
    <div class="acts">${run ? b('restart', 'refresh', t('svc_restart')) + b('stop', 'stop', t('svc_stop')) : b('start', 'play', t('svc_start'))}${b('logs', 'logs', t('svc_logs'))}${canEn ? b(en ? 'disable' : 'enable', 'check', en ? t('svc_disable') : t('svc_enable')) : ''}</div></div>`;
  }).join('');
  $$('[data-u]', sl).forEach(x => x.onclick = () => svcAction(x.dataset.u, x.dataset.a));
}
async function svcAction(unit, a) {
  if (a === 'logs') {
    try { const r = await api('service/logs?unit=' + encodeURIComponent(unit)); infoBox(`<h3 dir="ltr">${esc(unit)}</h3><pre class="log">${esc(r.log || '—')}</pre>`, { wide: true }); } catch (e) { fail(e); }
    return;
  }
  const self = unit === 'gordan-manage.service';
  if (['stop', 'disable', 'restart'].includes(a) || self) {
    const label = t('svc_' + (a === 'enable' || a === 'disable' ? a : a));
    if (!await confirmBox(label, t('svc_confirm', unit, label) + (self && ['stop', 'restart'].includes(a) ? '\n' + t('svc_self') : ''), label, a !== 'restart')) return;
  }
  try { await api('service/action', { json: { unit, action: a } }); await new Promise(r => setTimeout(r, self ? 1800 : 400)); loadServices(); } catch (e) { fail(e); }
}

/* ------------------------------------------------------------ links */
async function viewLinks() {
  $('#main').innerHTML = `${head(t('nav_links'))}<div class="panel" style="border-radius:var(--radius);overflow:hidden" id="ll"></div>`;
  try {
    const d = await api('share/list'); const ll = $('#ll'); if (!ll) return;
    if (!d.shares.length) { ll.innerHTML = `<div class="empty">${esc(t('links_empty'))}</div>`; return; }
    ll.innerHTML = d.shares.map(s => `<div class="item"><div class="main"><div class="ttl"><span dir="auto">${esc(s.name)}</span>${s.exists ? '' : `<span class="badge">${esc(t('missing'))}</span>`}</div>
      <div class="desc" dir="ltr">${esc(s.path)}</div><div class="desc">${esc(s.max_dl ? t('dl_of', s.count, s.max_dl) : t('dl_count', s.count))} · ${esc(t('expires'))}: ${esc(s.expires ? fmtDate(s.expires) : t('never'))}</div></div>
      <div class="acts"><button class="btn sm" data-c="${esc(s.token)}" data-n="${esc(s.name)}">${ic('copy')}<span>${esc(t('copy_link'))}</span></button><button class="btn sm danger" data-d="${esc(s.token)}">${ic('trash')}<span>${esc(t('delete'))}</span></button></div></div>`).join('');
    $$('[data-c]', ll).forEach(b => b.onclick = () => copyText(shareUrl(b.dataset.c, b.dataset.n)));
    $$('[data-d]', ll).forEach(b => b.onclick = async () => { try { await api('share/delete', { json: { token: b.dataset.d } }); viewLinks(); } catch (e) { fail(e); } });
  } catch (e) { fail(e); }
}

/* ------------------------------------------------------------ settings */
function viewSettings() {
  const themes = [['auto', null], ['harbor', ['#e8edf1', '#fff', '#0b7a85']], ['deep', ['#0d151c', '#15202a', '#43b8c2']], ['chalk', ['#f2f3f6', '#fff', '#4c54d6']], ['dusk', ['#14132a', '#1c1a34', '#9d8df5']]];
  const cur = PR.theme || 'auto';
  const tcards = themes.map(([k, c]) => `<button class="theme" data-t="${k}" aria-pressed="${cur === k}"><div class="pv" style="background:${c ? c[0] : 'linear-gradient(90deg,#e8edf1 50%,#0d151c 50%)'}">${c ? `<i style="background:${c[1]}"></i><i style="background:${c[2]}"></i>` : ''}</div>${esc(t('theme_' + k))}</button>`).join('');
  const sw = `<button class="sw" data-a="" aria-pressed="${!PR.accent}" title="${esc(t('accent_default'))}" style="background:conic-gradient(#0b7a85,#4c54d6,#9d8df5,#43b8c2,#0b7a85)"></button>` + ACCENTS.map(a => `<button class="sw" data-a="${a}" aria-pressed="${PR.accent === a}" style="background:${a}" aria-label="${a}"></button>`).join('');
  $('#main').innerHTML = `${head(t('nav_settings'))}<div class="grid"><div class="card stack"><h2>${esc(t('set_appearance'))}</h2>
  <div><div class="sub" style="margin-bottom:8px">${esc(t('set_theme'))}</div><div class="themes">${tcards}</div></div>
  <div><div class="sub" style="margin-bottom:8px">${esc(t('set_accent'))}</div><div class="swatches">${sw}</div></div>
  <label class="switch"><span><b>${esc(t('set_glass'))}</b><br><span class="sub">${esc(t('set_glass_hint'))}</span></span><input type="checkbox" id="glass" role="switch" ${PR.glass ? 'checked' : ''}></label>
  <label class="f" style="margin:0">${esc(t('set_lang'))}<select id="lang"><option value="fa" ${lang === 'fa' ? 'selected' : ''}>فارسی</option><option value="en" ${lang === 'en' ? 'selected' : ''}>English</option></select></label></div>
  <div class="card"><h2>${esc(t('set_account'))}</h2><form id="acc"><label class="f">${esc(t('cur_pass'))}<input type="password" name="c" autocomplete="current-password" required></label>
  <label class="f">${esc(t('new_user'))}<input type="text" name="u" autocomplete="off" autocapitalize="none" spellcheck="false"></label>
  <label class="f">${esc(t('new_pass'))}<input type="password" name="p" autocomplete="new-password"></label>
  <button class="btn primary">${esc(t('update_account'))}</button></form>
  <hr style="border:0;border-top:1px solid var(--line);margin:18px 0"><button class="btn" id="lo2">${ic('logout')}${esc(t('logout'))}</button></div>
  <div class="card"><h2>${esc(t('set_about'))}</h2><dl class="kv"><dt>Gordan Manage Panel</dt><dd>v${esc(S.version || '')}</dd></dl></div></div>`;
  $$('.theme').forEach(b => b.onclick = () => { PR.theme = b.dataset.t; savePrefs(); applyPrefs(); viewSettings(); });
  $$('.sw').forEach(b => b.onclick = () => { PR.accent = b.dataset.a || ''; savePrefs(); applyPrefs(); viewSettings(); });
  $('#glass').onchange = e => { PR.glass = e.target.checked; savePrefs(); applyPrefs(); };
  $('#lang').onchange = e => { lang = e.target.value; PR.lang = lang; savePrefs(); setLangAttrs(); renderShell(); setView('settings'); };
  $('#lo2').onclick = logout;
  $('#acc').onsubmit = async ev => {
    ev.preventDefault(); const f = ev.target;
    try { await api('account', { json: { current: f.c.value, username: f.u.value.trim(), password: f.p.value } }); toast(t('account_done')); showLogin(); } catch (e) { fail(e); }
  };
}

/* ------------------------------------------------------------ boot */
async function boot() {
  applyPrefs(); setLangAttrs();
  try {
    const s = await api('session'); S.user = s.user; S.version = s.version;
  } catch (e) { if (e.status !== 401) showLogin(t('err_net')); return; }
  renderShell();
  setView(['files', 'overview', 'services', 'links', 'settings'].includes(PR.view) ? PR.view : 'files');
}
document.addEventListener('visibilitychange', () => {});
boot();
})();
