package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

type Entry struct {
	Name   string `json:"name"`
	IsDir  bool   `json:"is_dir"`
	IsLink bool   `json:"is_link"`
	Size   int64  `json:"size"`
	MTime  int64  `json:"mtime"`
	Mode   string `json:"mode"`
	Perm   string `json:"perm"`
	Owner  string `json:"owner"`
}

var (
	ownerMu    sync.Mutex
	ownerCache = map[uint32]string{}
)

func ownerName(fi os.FileInfo) string {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	ownerMu.Lock()
	defer ownerMu.Unlock()
	if n, ok := ownerCache[st.Uid]; ok {
		return n
	}
	n := strconv.Itoa(int(st.Uid))
	if u, err := user.LookupId(n); err == nil {
		n = u.Username
	}
	ownerCache[st.Uid] = n
	return n
}

func cleanPath(p string) (string, error) {
	if p == "" {
		return "/", nil
	}
	if !strings.HasPrefix(p, "/") || strings.ContainsRune(p, 0) {
		return "", errors.New("bad_path")
	}
	return filepath.Clean(p), nil
}

func badPath(w http.ResponseWriter) { writeErr(w, 400, "bad_path") }

var protectedPaths = map[string]bool{
	"/": true, "/bin": true, "/boot": true, "/dev": true, "/etc": true, "/home": true,
	"/lib": true, "/lib32": true, "/lib64": true, "/proc": true, "/root": true, "/run": true,
	"/sbin": true, "/sys": true, "/usr": true, "/var": true, "/opt": true, "/srv": true,
	"/mnt": true, "/media": true, "/tmp": true, "/usr/local/bin/gordan-manage": true,
}

func isProtected(p string) bool {
	return protectedPaths[p] || p == filepath.Clean(configDir())
}

func (a *App) fsList(w http.ResponseWriter, r *http.Request) {
	p, err := cleanPath(r.URL.Query().Get("path"))
	if err != nil {
		badPath(w)
		return
	}
	st, err := os.Stat(p)
	if err != nil {
		fsErr(w, err)
		return
	}
	if !st.IsDir() {
		writeErr(w, 400, "not_dir")
		return
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		fsErr(w, err)
		return
	}
	out := make([]Entry, 0, len(ents))
	for _, e := range ents {
		full := filepath.Join(p, e.Name())
		li, err := os.Lstat(full)
		if err != nil {
			continue
		}
		en := Entry{
			Name: e.Name(), IsLink: li.Mode()&os.ModeSymlink != 0, Size: li.Size(),
			MTime: li.ModTime().Unix(), Mode: fmt.Sprintf("%04o", li.Mode().Perm()),
			Perm: li.Mode().Perm().String()[1:], Owner: ownerName(li), IsDir: li.IsDir(),
		}
		if en.IsLink {
			if ti, err := os.Stat(full); err == nil {
				en.IsDir = ti.IsDir()
				if !en.IsDir {
					en.Size = ti.Size()
				}
			}
		}
		out = append(out, en)
	}
	parent := ""
	if p != "/" {
		parent = filepath.Dir(p)
	}
	writeJSON(w, 200, map[string]any{"path": p, "parent": parent, "entries": out})
}

func (a *App) fsMkdir(w http.ResponseWriter, r *http.Request) {
	var in struct{ Path string }
	if !decodeBody(w, r, &in) {
		return
	}
	p, err := cleanPath(in.Path)
	if err != nil || p == "/" {
		badPath(w)
		return
	}
	if _, err := os.Lstat(p); err == nil {
		writeErr(w, 409, "exists")
		return
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		fsErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) fsNewFile(w http.ResponseWriter, r *http.Request) {
	var in struct{ Path string }
	if !decodeBody(w, r, &in) {
		return
	}
	p, err := cleanPath(in.Path)
	if err != nil || p == "/" {
		badPath(w)
		return
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		fsErr(w, err)
		return
	}
	f.Close()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) fsRename(w http.ResponseWriter, r *http.Request) {
	var in struct{ From, To string }
	if !decodeBody(w, r, &in) {
		return
	}
	from, e1 := cleanPath(in.From)
	to, e2 := cleanPath(in.To)
	if e1 != nil || e2 != nil || from == "/" || to == "/" {
		badPath(w)
		return
	}
	if isProtected(from) {
		writeErr(w, 403, "protected")
		return
	}
	if from == to {
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if strings.HasPrefix(to+"/", from+"/") {
		writeErr(w, 400, "into_self")
		return
	}
	if _, err := os.Lstat(to); err == nil {
		writeErr(w, 409, "exists")
		return
	}
	if err := movePath(from, to); err != nil {
		fsErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func uniquePath(p string) string {
	if _, err := os.Lstat(p); err != nil {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	if st, err := os.Lstat(p); err == nil && st.IsDir() {
		base, ext = p, ""
	}
	for i := 1; i < 10000; i++ {
		c := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Lstat(c); err != nil {
			return c
		}
	}
	return p + "." + randHex(3)
}

func (a *App) fsCopyMove(w http.ResponseWriter, r *http.Request, move bool) {
	var in struct {
		From []string
		To   string
	}
	if !decodeBody(w, r, &in) {
		return
	}
	to, err := cleanPath(in.To)
	if err != nil {
		badPath(w)
		return
	}
	if st, err := os.Stat(to); err != nil || !st.IsDir() {
		writeErr(w, 400, "not_dir")
		return
	}
	for _, f := range in.From {
		src, err := cleanPath(f)
		if err != nil || src == "/" {
			badPath(w)
			return
		}
		if strings.HasPrefix(to+"/", src+"/") {
			writeErr(w, 400, "into_self")
			return
		}
		if move && isProtected(src) {
			writeErr(w, 403, "protected")
			return
		}
		dst := uniquePath(filepath.Join(to, filepath.Base(src)))
		if move && filepath.Dir(src) == to {
			continue
		}
		if move {
			err = movePath(src, dst)
		} else {
			err = copyTree(src, dst)
		}
		if err != nil {
			fsErr(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func movePath(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil || !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if err := copyTree(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	chown := func() {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			os.Lchown(dst, int(st.Uid), int(st.Gid))
		}
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		t, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(t, dst); err != nil {
			return err
		}
		chown()
	case info.IsDir():
		if err := os.Mkdir(dst, info.Mode().Perm()|0o700); err != nil {
			return err
		}
		ents, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		os.Chmod(dst, info.Mode().Perm())
		chown()
	case info.Mode().IsRegular():
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		os.Chtimes(dst, time.Now(), info.ModTime())
		chown()
	}
	return nil
}

func (a *App) fsDelete(w http.ResponseWriter, r *http.Request) {
	var in struct{ Paths []string }
	if !decodeBody(w, r, &in) {
		return
	}
	for _, f := range in.Paths {
		p, err := cleanPath(f)
		if err != nil {
			badPath(w)
			return
		}
		if isProtected(p) {
			writeErr(w, 403, "protected")
			return
		}
		if err := os.RemoveAll(p); err != nil {
			fsErr(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) fsChmod(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path      string
		Mode      string
		Recursive bool
	}
	if !decodeBody(w, r, &in) {
		return
	}
	p, err := cleanPath(in.Path)
	m, merr := strconv.ParseUint(in.Mode, 8, 32)
	if err != nil || merr != nil || m > 0o7777 {
		badPath(w)
		return
	}
	if !in.Recursive {
		if err := os.Chmod(p, fs.FileMode(m)); err != nil {
			fsErr(w, err)
			return
		}
	} else {
		err := filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
			if err != nil || d.Type()&fs.ModeSymlink != 0 {
				return nil
			}
			return os.Chmod(q, fs.FileMode(m))
		})
		if err != nil {
			fsErr(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

const maxEdit = 2 << 20

func (a *App) fsRead(w http.ResponseWriter, r *http.Request) {
	p, err := cleanPath(r.URL.Query().Get("path"))
	if err != nil {
		badPath(w)
		return
	}
	st, err := os.Stat(p)
	if err != nil {
		fsErr(w, err)
		return
	}
	if !st.Mode().IsRegular() {
		writeErr(w, 400, "binary")
		return
	}
	if st.Size() > maxEdit {
		writeErr(w, 413, "too_large")
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		fsErr(w, err)
		return
	}
	if bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		writeErr(w, 415, "binary")
		return
	}
	writeJSON(w, 200, map[string]any{"content": string(b), "size": st.Size()})
}

func (a *App) fsWrite(w http.ResponseWriter, r *http.Request) {
	var in struct{ Path, Content string }
	if !decodeBody(w, r, &in) {
		return
	}
	p, err := cleanPath(in.Path)
	if err != nil || p == "/" {
		badPath(w)
		return
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		fsErr(w, err)
		return
	}
	_, werr := f.WriteString(in.Content)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		fsErr(w, errors.Join(werr, cerr))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) fsSize(w http.ResponseWriter, r *http.Request) {
	p, err := cleanPath(r.URL.Query().Get("path"))
	if err != nil {
		badPath(w)
		return
	}
	deadline := time.Now().Add(8 * time.Second)
	var total, files int64
	partial := false
	filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if time.Now().After(deadline) {
			partial = true
			return fs.SkipAll
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
				files++
			}
		}
		return nil
	})
	writeJSON(w, 200, map[string]any{"size": total, "files": files, "partial": partial})
}

// ---------------------------------------------------------------- download

var inlineOK = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true, ".ico": true,
	".mp4": true, ".webm": true, ".mp3": true, ".ogg": true, ".wav": true,
}

func (a *App) download(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query()["path"]
	if len(raw) == 0 {
		badPath(w)
		return
	}
	paths := make([]string, 0, len(raw))
	for _, x := range raw {
		p, err := cleanPath(x)
		if err != nil {
			badPath(w)
			return
		}
		paths = append(paths, p)
	}
	inline := r.URL.Query().Get("inline") == "1"
	if len(paths) == 1 {
		st, err := os.Stat(paths[0])
		if err != nil {
			fsErr(w, err)
			return
		}
		if !st.IsDir() {
			serveFile(w, r, paths[0], inline)
			return
		}
	}
	streamZip(w, zipName(paths), paths)
}

func zipName(paths []string) string {
	if len(paths) == 1 {
		n := filepath.Base(paths[0])
		if n == "/" || n == "." {
			n = "root"
		}
		return n + ".zip"
	}
	return "gordan-download.zip"
}

func serveFile(w http.ResponseWriter, r *http.Request, p string, inline bool) {
	f, err := os.Open(p)
	if err != nil {
		fsErr(w, err)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		writeErr(w, 400, "binary")
		return
	}
	ext := strings.ToLower(filepath.Ext(p))
	inline = inline && inlineOK[ext]
	if ct := mime.TypeByExtension(ext); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Content-Security-Policy", "sandbox")
	setDisposition(w, filepath.Base(p), inline)
	http.ServeContent(w, r, filepath.Base(p), st.ModTime(), f)
}

var virtualDirs = map[string]bool{"/proc": true, "/sys": true, "/dev": true, "/run": true}

func streamZip(w http.ResponseWriter, name string, paths []string) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Security-Policy", "sandbox")
	setDisposition(w, name, false)
	zw := zip.NewWriter(w)
	defer zw.Close()
	for _, root := range paths {
		parent := filepath.Dir(root)
		stop := false
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || stop {
				return nil
			}
			if d.IsDir() && virtualDirs[p] {
				return fs.SkipDir
			}
			if d.Type()&fs.ModeSymlink != 0 {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(parent, p)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if hdr, err := zip.FileInfoHeader(info); err == nil {
					hdr.Name = rel + "/"
					hdr.Method = zip.Store
					if _, err := zw.CreateHeader(hdr); err != nil {
						stop = true
					}
				}
				return nil
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			f, err := os.Open(p)
			if err != nil {
				return nil
			}
			defer f.Close()
			hdr, err := zip.FileInfoHeader(info)
			if err != nil {
				return nil
			}
			hdr.Name = rel
			hdr.Method = zip.Deflate
			wr, err := zw.CreateHeader(hdr)
			if err != nil {
				stop = true
				return nil
			}
			if _, err := io.Copy(wr, f); err != nil {
				stop = true
			}
			return nil
		})
	}
}

// ---------------------------------------------------------------- upload

func (a *App) upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "bad_request")
		return
	}
	dir, err := cleanPath(r.URL.Query().Get("dir"))
	if err != nil {
		badPath(w)
		return
	}
	overwrite := r.URL.Query().Get("overwrite") == "1"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fsErr(w, err)
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, 400, "bad_request")
		return
	}
	var saved []string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, 400, "bad_request", err.Error())
			return
		}
		name := part.FileName() // already reduced to a base name by net/http
		if name == "" || name == "." || name == ".." {
			continue
		}
		dst := filepath.Join(dir, name)
		if !overwrite {
			dst = uniquePath(dst)
		}
		// A random, exclusively created temp file: a planted symlink cannot redirect the write.
		out, err := os.CreateTemp(dir, ".gordan-part-*")
		if err != nil {
			fsErr(w, err)
			return
		}
		tmp := out.Name()
		_, cerr := io.Copy(out, part)
		mode := os.FileMode(0o644)
		if old, err := os.Lstat(dst); err == nil && old.Mode().IsRegular() {
			mode = old.Mode().Perm() // do not make a private file readable by others
			if st, ok := old.Sys().(*syscall.Stat_t); ok {
				out.Chown(int(st.Uid), int(st.Gid))
			}
		}
		if e := out.Chmod(mode); cerr == nil {
			cerr = e
		}
		if e := out.Close(); cerr == nil {
			cerr = e
		}
		if cerr != nil {
			os.Remove(tmp)
			writeErr(w, 500, "error", cerr.Error())
			return
		}
		if err := os.Rename(tmp, dst); err != nil {
			os.Remove(tmp)
			fsErr(w, err)
			return
		}
		saved = append(saved, filepath.Base(dst))
	}
	writeJSON(w, 200, map[string]any{"ok": true, "saved": saved})
}

var _ = sort.Strings
