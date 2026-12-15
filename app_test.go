//go:build !nosqlite

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	// newApp points TMPDIR into its data folder; restore it after the test
	t.Setenv("TMPDIR", os.TempDir())
	a, err := newApp(Config{DataDir: filepath.Join(dir, "data"), Archive: filepath.Join(dir, "archive")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.db.Close() })
	s := a.settings()
	s.Languages = testLang()
	a.saveSettings(s)
	return a
}

// famDir is the folder of the first (family) library: archive/family.
func famDir(a *App) string {
	p, _ := a.libPath(1)
	return p
}

func waitJob(t *testing.T, a *App, job *Job) Job {
	t.Helper()
	ctx := context.Background()
	a.jobs.run(ctx, <-a.jobs.queue)
	for _, j := range a.jobs.snapshot() {
		if j.ID == job.ID {
			return j
		}
	}
	t.Fatal("job vanished")
	return Job{}
}

// scanJob queues the test letter as a scan; variant changes a pixel so two
// scans of "the same letter" aren't byte-identical.
func scanJob(t *testing.T, a *App, variant int) *Job {
	dir, _ := os.MkdirTemp("", "scan")
	p := filepath.Join(dir, "in-000.png")
	f, _ := os.Open("testdata/letter.png")
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	rgba := image.NewGray(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			rgba.Set(x, y, img.At(x, y))
		}
	}
	rgba.Set(variant, 0, color.Gray{200})
	out, _ := os.Create(p)
	png.Encode(out, rgba)
	out.Close()
	return a.jobs.add(&Job{Kind: "scan", Name: "test", files: []string{p}, dir: dir})
}

// imagePDF writes a PDF that is just a JPEG, without any text: like a cheap scanner makes.
func imagePDF(t *testing.T, jpg []byte, path string) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	var offs []int
	obj := func(s string) {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), s)
	}
	b.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /XObject << /Im0 4 0 R >> >> /Contents 5 0 R >>")
	offs = append(offs, b.Len())
	fmt.Fprintf(&b, "4 0 obj\n<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", cfg.Width, cfg.Height, len(jpg))
	b.Write(jpg)
	b.WriteString("\nendstream\nendobj\n")
	content := "q 595 0 0 842 0 0 cm /Im0 Do Q"
	obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanReviewFileSearch(t *testing.T) {
	needTools(t, "tesseract", "qpdf", "pdftotext", "pdfinfo")
	a := testApp(t)

	// no rule yet: the scan waits in the review inbox
	j := waitJob(t, a, scanJob(t, a, 1))
	if j.State != "done" {
		t.Fatalf("job %s: %s", j.State, j.Error)
	}
	d, err := a.getDoc(j.DocID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "inbox" || d.Date != "2026-10-24" || d.AmountCents == nil || *d.AmountCents != 8420 || d.Title != "Rechnung" {
		t.Fatalf("unexpected doc %+v", d)
	}
	if _, err := os.Stat(filepath.Join(a.cfg.DataDir, "inbox", d.Path)); err != nil {
		t.Fatal("inbox file missing")
	}

	// review: set sender and title, then file it
	title, sender := "Stromrechnung Oktober", "Stadtwerke Musterstadt"
	tags := []string{"Strom", "Rechnung"}
	if err := a.patchDoc(d.ID, DocPatch{Title: &title, Sender: &sender, Tags: &tags}); err != nil {
		t.Fatal(err)
	}
	if err := a.fileDoc(context.Background(), d.ID); err != nil {
		t.Fatal(err)
	}
	d, _ = a.getDoc(d.ID)
	want := "2026/10/2026-10-24_Stadtwerke-Musterstadt_Stromrechnung-Oktober.pdf"
	if d.Status != "filed" || d.Path != want {
		t.Fatalf("filed as %s %q", d.Status, d.Path)
	}
	if _, err := os.Stat(filepath.Join(famDir(a), want)); err != nil {
		t.Fatal("archive file missing")
	}

	// search: words in the text, prefixes, the sender, the tags
	for _, q := range []string{"gesamtbetrag", "strom", "musterst", "Stromrechnung oktober"} {
		docs, total, err := a.listDocs(DocQuery{Library: 1, Q: q})
		if err != nil || total != 1 || docs[0].ID != d.ID {
			t.Errorf("search %q: %d results, %v", q, total, err)
		}
	}
	if _, total, _ := a.listDocs(DocQuery{Library: 1, Q: "wasserrechnung"}); total != 0 {
		t.Error("search found something that isn't there")
	}
	if _, total, _ := a.listDocs(DocQuery{Library: 1, Year: "2026", Month: "10"}); total != 1 {
		t.Error("month filter")
	}
	if _, total, _ := a.listDocs(DocQuery{Library: 1, Tags: []string{"Strom"}}); total != 1 {
		t.Error("tag filter")
	}
	if _, total, _ := a.listDocs(DocQuery{Library: 1, Tags: splitTags([]string{"Strom,Gibts-nicht"})}); total != 0 {
		t.Error("two tags: a document needs both")
	}

	// renaming moves the file and keeps it findable
	newTitle := "Strom Oktober"
	a.patchDoc(d.ID, DocPatch{Title: &newTitle})
	if err := a.fileDoc(context.Background(), d.ID); err != nil {
		t.Fatal(err)
	}
	d, _ = a.getDoc(d.ID)
	if !strings.HasSuffix(d.Path, "_Strom-Oktober.pdf") {
		t.Errorf("not renamed: %s", d.Path)
	}
	if _, err := os.Stat(filepath.Join(famDir(a), want)); err == nil {
		t.Error("old file still there")
	}

	// a second scan of the same letter with a rule: sorted, but still waits in Review
	a.db.Exec(`INSERT INTO rules(name, kind, pattern, nocase, sender, tags, title, position, enabled)
		VALUES('Stadtwerke', 'any', 'stadtwerke', 1, 'Stadtwerke Musterstadt', '["Strom"]', 'Stromrechnung', 0, 1)`)
	j2 := waitJob(t, a, scanJob(t, a, 2))
	d2, _ := a.getDoc(j2.DocID)
	if d2 == nil || d2.Status != "inbox" || d2.Sender != "Stadtwerke Musterstadt" || d2.Rule != "Stadtwerke" {
		t.Fatalf("rule match: %+v (%s)", d2, j2.Error)
	}
}

func TestFolderWatcher(t *testing.T) {
	needTools(t, "tesseract", "qpdf", "pdftotext", "pdfinfo", "pdftoppm")
	a := testApp(t)
	ctx := context.Background()

	// a scanned PDF without text, copied by hand into archive/2026/01
	f, _ := os.Open("testdata/letter.png")
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	gray := image.NewGray(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			gray.Set(x, y, img.At(x, y))
		}
	}
	var jb bytes.Buffer
	jpeg.Encode(&jb, gray, &jpeg.Options{Quality: 90})
	noText := filepath.Join(famDir(a), "2026", "01", "Scan_0001.pdf")
	os.MkdirAll(filepath.Dir(noText), 0o755)
	imagePDF(t, jb.Bytes(), noText)
	if hasText(pdfText(ctx, noText)) {
		t.Fatal("test PDF should have no text")
	}
	old := time.Now().Add(-time.Minute)
	os.Chtimes(noText, old, old)

	a.watcher.scan()
	select {
	case job := <-a.jobs.queue:
		a.jobs.run(ctx, job)
	default:
		t.Fatal("watcher queued nothing")
	}
	docs, total, _ := a.listDocs(DocQuery{Library: 1, Q: "stadtwerke"})
	if total != 1 {
		t.Fatalf("folder file not in the library (%d)", total)
	}
	d := docs[0]
	if d.Source != "folder" || d.Path != "2026/01/Scan_0001.pdf" {
		t.Errorf("doc %+v", d)
	}
	if !strings.HasPrefix(d.Date, "2026-01") {
		t.Errorf("date %s should come from the 2026/01 folder", d.Date)
	}

	// moved by hand: followed, not duplicated
	moved := filepath.Join(famDir(a), "2026", "02", "Strom.pdf")
	os.MkdirAll(filepath.Dir(moved), 0o755)
	os.Rename(noText, moved)
	os.Chtimes(moved, old, old)
	a.watcher.scan()
	for len(a.jobs.queue) > 0 {
		a.jobs.run(ctx, <-a.jobs.queue)
	}
	if _, total, _ := a.listDocs(DocQuery{Library: 1, Q: "stadtwerke"}); total != 1 {
		t.Errorf("after move: %d documents", total)
	}
	d, _ = a.getDoc(d.ID)
	if d.Path != "2026/02/Strom.pdf" || d.Status != "filed" {
		t.Errorf("after move: %s %s", d.Status, d.Path)
	}

	// deleted by hand: gone from the list
	os.Remove(moved)
	a.watcher.scan()
	if _, total, _ := a.listDocs(DocQuery{Library: 1}); total != 0 {
		t.Error("deleted file still listed")
	}
}

func TestHTTPAuth(t *testing.T) {
	a := testApp(t)
	srv := httptest.NewServer(a.routes())
	defer srv.Close()
	c := srv.Client()
	post := func(path string, body any, cookie *http.Cookie) *http.Response {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res, _ := c.Get(srv.URL + "/api/docs")
	if res.StatusCode != 401 {
		t.Fatalf("docs without session: %d", res.StatusCode)
	}
	if res := post("/api/setup", map[string]string{"code": "WRONG", "username": "anna", "password": "long-password-1"}, nil); res.StatusCode != 403 {
		t.Fatalf("wrong setup code: %d", res.StatusCode)
	}
	res = post("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"}, nil)
	if res.StatusCode != 200 {
		t.Fatalf("setup: %d", res.StatusCode)
	}
	var cookie *http.Cookie
	for _, ck := range res.Cookies() {
		if ck.Name == sessionCookie {
			cookie = ck
		}
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/overview", nil)
	req.AddCookie(cookie)
	if res, _ := c.Do(req); res.StatusCode != 200 {
		t.Fatalf("overview: %d", res.StatusCode)
	}
	// cross-site change refused
	req, _ = http.NewRequest("PUT", srv.URL+"/api/settings", strings.NewReader("{}"))
	req.Header.Set("Origin", "https://evil.example")
	req.AddCookie(cookie)
	if res, _ := c.Do(req); res.StatusCode != 403 {
		t.Fatalf("cross-site: %d", res.StatusCode)
	}
	if res := post("/api/login", map[string]string{"username": "anna", "password": "nope"}, nil); res.StatusCode != 401 {
		t.Fatalf("bad login: %d", res.StatusCode)
	}
	if res := post("/api/login", map[string]string{"username": "Anna", "password": "long-password-1"}, nil); res.StatusCode != 200 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	// the app shell is served for client routes
	res, _ = c.Get(srv.URL + "/archive/2026")
	if res.StatusCode != 200 && res.StatusCode != 500 {
		t.Fatalf("spa: %d", res.StatusCode)
	}
}

func TestRolesAndTokens(t *testing.T) {
	a := testApp(t)
	srv := httptest.NewServer(a.routes())
	defer srv.Close()
	c := srv.Client()
	do := func(method, path string, body any, cookie *http.Cookie, bearer string) (*http.Response, map[string]any) {
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, srv.URL+path, rd)
		if cookie != nil {
			req.Header.Set("Origin", srv.URL)
			req.AddCookie(cookie)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		return res, out
	}
	session := func(res *http.Response) *http.Cookie {
		for _, ck := range res.Cookies() {
			if ck.Name == sessionCookie {
				return ck
			}
		}
		t.Fatal("no session cookie")
		return nil
	}
	res, _ := do("POST", "/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"}, &http.Cookie{Name: "x", Value: "y"}, "")
	admin := session(res)

	// a viewer may read, not change
	if res, out := do("POST", "/api/users", map[string]string{"username": "ben", "password": "long-password-2", "role": "viewer"}, admin, ""); res.StatusCode != 200 {
		t.Fatalf("add viewer: %d %v", res.StatusCode, out)
	}
	res, _ = do("POST", "/api/login", map[string]string{"username": "ben", "password": "long-password-2"}, &http.Cookie{Name: "x", Value: "y"}, "")
	viewer := session(res)
	if res, _ := do("GET", "/api/docs", nil, viewer, ""); res.StatusCode != 200 {
		t.Fatalf("viewer reads: %d", res.StatusCode)
	}
	if res, _ := do("PUT", "/api/settings", defaultSettings(), viewer, ""); res.StatusCode != 403 {
		t.Fatalf("viewer changes settings: %d", res.StatusCode)
	}
	if res, _ := do("POST", "/api/scan", nil, viewer, ""); res.StatusCode != 403 {
		t.Fatalf("viewer scans: %d", res.StatusCode)
	}
	// the last admin stays an admin
	var annaID int64
	a.db.QueryRow(`SELECT id FROM users WHERE username = 'anna'`).Scan(&annaID)
	if res, _ := do("DELETE", fmt.Sprintf("/api/users/%d", annaID), nil, admin, ""); res.StatusCode != 400 {
		t.Fatalf("deleting yourself: %d", res.StatusCode)
	}

	// API tokens: no cookie, no Origin needed; read-only means read-only
	_, out := do("POST", "/api/tokens", map[string]any{"name": "script", "readonly": false}, admin, "")
	tok, _ := out["token"].(string)
	if !strings.HasPrefix(tok, "sb_") {
		t.Fatalf("token: %v", out)
	}
	if res, _ := do("GET", "/api/docs", nil, nil, tok); res.StatusCode != 200 {
		t.Fatalf("token reads: %d", res.StatusCode)
	}
	if res, _ := do("PUT", "/api/settings", defaultSettings(), nil, tok); res.StatusCode != 200 {
		t.Fatalf("admin token writes: %d", res.StatusCode)
	}
	if res, _ := do("POST", "/api/tokens", map[string]any{"name": "x"}, nil, tok); res.StatusCode != 403 {
		t.Fatalf("token creating tokens: %d", res.StatusCode)
	}
	_, out = do("POST", "/api/tokens", map[string]any{"name": "ro", "readonly": true}, admin, "")
	ro, _ := out["token"].(string)
	if res, _ := do("PUT", "/api/settings", defaultSettings(), nil, ro); res.StatusCode != 403 {
		t.Fatalf("read-only token writes: %d", res.StatusCode)
	}
	if res, _ := do("GET", "/api/docs", nil, nil, "sb_wrong"); res.StatusCode != 401 {
		t.Fatalf("wrong token: %d", res.StatusCode)
	}
	// revoked
	var tid int64
	a.db.QueryRow(`SELECT id FROM api_tokens WHERE name = 'script'`).Scan(&tid)
	do("DELETE", fmt.Sprintf("/api/tokens/%d", tid), nil, admin, "")
	if res, _ := do("GET", "/api/docs", nil, nil, tok); res.StatusCode != 401 {
		t.Fatalf("revoked token: %d", res.StatusCode)
	}
	// passkey sign-in starts (the browser part is tested end to end)
	// (passkeys need a host name, not an IP address)
	req, _ := http.NewRequest("POST", srv.URL+"/api/login/passkey/begin", nil)
	req.Host = "localhost"
	req.Header.Set("Origin", "http://localhost")
	if res, err := c.Do(req); err != nil || res.StatusCode != 200 {
		t.Fatalf("passkey begin: %v %v", err, res.StatusCode)
	}
}

func TestLearningAndSuggestions(t *testing.T) {
	a := testApp(t)
	letter := func(sender, extra string) string {
		return sender + " GmbH\nKundenservice Postfach 12 34\nIhre Abrechnung für Wasser und Abwasser\n" + extra + "\nZählerstand Trinkwasser Frischwasser Schmutzwasser Gebühren\n"
	}
	for i, extra := range []string{"Januar", "Februar", "März", "April"} {
		if _, err := a.insertDoc(NewDoc{Status: "filed", Path: fmt.Sprintf("w%d.pdf", i), Title: "Wasser " + extra, Sender: "Wasserwerk Beispiel",
			Tags: []string{"Wasser", "Nebenkosten"}, Text: letter("Wasserwerk Beispiel", extra)}); err != nil {
			t.Fatal(err)
		}
	}
	for i, extra := range []string{"Kfz", "Hausrat"} {
		a.insertDoc(NewDoc{Status: "filed", Path: fmt.Sprintf("v%d.pdf", i), Title: "Versicherung " + extra, Sender: "Beispiel Versicherung",
			Tags: []string{"Versicherung"}, Text: "Beispiel Versicherung AG\nIhr Versicherungsschein " + extra + "\nBeitrag Police Laufzeit Selbstbeteiligung"})
	}
	l := a.learn(1, letter("Irgendwer", "Mai"), 0)
	if !containsFold(l.Tags, "Wasser") || containsFold(l.Tags, "Versicherung") {
		t.Errorf("learned tags %v", l.Tags)
	}
	if l.Sender != "Wasserwerk Beispiel" {
		t.Errorf("learned sender %q", l.Sender)
	}
	sg := a.ruleSuggestions(1)
	var found *RuleSuggestion
	for i := range sg {
		if sg[i].Sender == "Wasserwerk Beispiel" {
			found = &sg[i]
		}
	}
	if found == nil {
		t.Fatalf("no suggestion for the water company: %+v", sg)
	}
	if found.Covered != 4 || !containsFold(found.Tags, "Wasser") {
		t.Errorf("suggestion %+v", *found)
	}
	r := &Rule{Kind: "exact", Pattern: found.Pattern, NoCase: true}
	if !r.matches(letter("Wasserwerk Beispiel", "Juni")) {
		t.Errorf("suggested pattern %q doesn't match the next letter", found.Pattern)
	}

	// backups go into the archive folder
	b, err := a.backup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a.cfg.Archive, backupDir, b.Name)); err != nil {
		t.Fatal(err)
	}
	if n := len(a.listBackups()); n != 1 {
		t.Errorf("%d backups listed", n)
	}
}

// rawBody is sent as it is (a multipart upload) instead of as JSON.
type rawBody struct {
	ctype string
	data  []byte
}

type doFunc func(method, path string, body any, cookie *http.Cookie, lib int64) (int, map[string]any, []any)

// testHTTP: the app behind a test server; do sends JSON as a signed-in
// account (in a library, 0 for none), session signs in.
func testHTTP(t *testing.T, a *App) (doFunc, func(path string, body any) *http.Cookie) {
	srv := httptest.NewServer(a.routes())
	t.Cleanup(srv.Close)
	c := srv.Client()
	do := func(method, path string, body any, cookie *http.Cookie, lib int64) (int, map[string]any, []any) {
		ctype := "application/json"
		var b []byte
		if raw, ok := body.(rawBody); ok {
			ctype, b = raw.ctype, raw.data
		} else {
			b, _ = json.Marshal(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("Content-Type", ctype)
		if lib > 0 {
			req.Header.Set("X-Library", fmt.Sprint(lib))
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var raw any
		rb, _ := io.ReadAll(res.Body)
		if json.Unmarshal(rb, &raw) != nil {
			raw = map[string]any{"_raw": string(rb)} // text answers (metrics)
		}
		m, _ := raw.(map[string]any)
		l, _ := raw.([]any)
		return res.StatusCode, m, l
	}
	session := func(path string, body any) *http.Cookie {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.Do(req)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("%s: %v %v", path, err, res.StatusCode)
		}
		for _, ck := range res.Cookies() {
			if ck.Name == sessionCookie {
				return ck
			}
		}
		t.Fatal("no session")
		return nil
	}
	return do, session
}

func TestLibraries(t *testing.T) {
	a := testApp(t)
	do, session := testHTTP(t, a)
	anna := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	// ben only gets the shared library
	if code, out, _ := do("POST", "/api/users", map[string]any{"username": "ben", "password": "long-password-2", "role": "member"}, anna, 0); code != 200 {
		t.Fatalf("add ben: %d %v", code, out)
	}
	ben := session("/api/login", map[string]string{"username": "ben", "password": "long-password-2"})

	// a private library for anna, in its own folder
	priv := filepath.Join(t.TempDir(), "anna-private")
	code, out, _ := do("POST", "/api/libraries", map[string]string{"name": "Anna privat", "path": priv}, anna, 0)
	if code != 200 {
		t.Fatalf("create library: %d %v", code, out)
	}
	lib2 := int64(out["id"].(float64))
	if code, _, _ := do("POST", "/api/libraries", map[string]string{"name": "Bad", "path": a.cfg.DataDir}, anna, 0); code != 400 {
		t.Errorf("library in the data folder accepted: %d", code)
	}
	if code, _, _ := do("POST", "/api/libraries", map[string]string{"name": "Taken", "path": filepath.Join(famDir(a), "2026")}, anna, 0); code != 200 {
		t.Errorf("an empty folder inside the first library was refused: %d", code)
	}
	if code, _, _ := do("POST", "/api/libraries", map[string]string{"name": "Ben", "path": priv + "2"}, ben, 0); code != 403 {
		t.Errorf("non-admin created a library: %d", code)
	}

	// a document in the private library, filed into its folder
	inbox := filepath.Join(a.cfg.DataDir, "inbox", "99.pdf")
	f, _ := os.Open("testdata/letter.png")
	img, _ := png.Decode(f)
	f.Close()
	var jb bytes.Buffer
	jpeg.Encode(&jb, img, &jpeg.Options{Quality: 80})
	imagePDF(t, jb.Bytes(), inbox)
	id, err := a.insertDoc(NewDoc{LibraryID: lib2, Status: "inbox", Path: "99.pdf", Title: "Arztrechnung", Sender: "Praxis Beispiel", Date: "2026-05-04", Tags: []string{"Privat"}, Text: "Praxis Beispiel Rechnung"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.fileDoc(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	d, _ := a.getDoc(id)
	if _, err := os.Stat(filepath.Join(priv, d.Path)); err != nil || !strings.HasPrefix(d.Path, "2026/05/") {
		t.Fatalf("filed into %q (in %s): %v", d.Path, priv, err)
	}
	if _, err := os.Stat(filepath.Join(famDir(a), d.Path)); err == nil {
		t.Error("the private document landed in the shared folder too")
	}

	// ben sees nothing of it
	if code, _, _ := do("GET", fmt.Sprintf("/api/docs/%d", id), nil, ben, 0); code != 404 {
		t.Errorf("ben opens the private document: %d", code)
	}
	if code, _, _ := do("GET", fmt.Sprintf("/api/docs/%d/pdf", id), nil, ben, 0); code != 404 {
		t.Errorf("ben downloads the private document: %d", code)
	}
	if code, _, _ := do("GET", "/api/docs", nil, ben, lib2); code != 403 {
		t.Errorf("ben lists the private library: %d", code)
	}
	_, out, _ = do("GET", "/api/docs?q=praxis", nil, ben, 1)
	if out["total"].(float64) != 0 {
		t.Errorf("the private document shows in the shared library: %v", out)
	}
	_, out, _ = do("GET", "/api/docs?q=praxis", nil, anna, lib2)
	if out["total"].(float64) != 1 {
		t.Errorf("anna doesn't find her document: %v", out)
	}
	// tags belong to their library
	_, _, tags := do("GET", "/api/tags", nil, anna, 1)
	for _, x := range tags {
		if x.(map[string]any)["name"] == "Privat" {
			t.Error("the private tag shows in the shared library")
		}
	}
	// share it with ben as a reader: he reads, but can't change
	var benID int64
	a.db.QueryRow(`SELECT id FROM users WHERE username = 'ben'`).Scan(&benID)
	if code, _, _ := do("PUT", fmt.Sprintf("/api/libraries/%d/members", lib2), map[string]any{"user_id": benID, "role": "reader"}, anna, 0); code != 200 {
		t.Fatalf("share: %d", code)
	}
	if code, _, _ := do("GET", fmt.Sprintf("/api/docs/%d", id), nil, ben, 0); code != 200 {
		t.Errorf("reader can't open: %d", code)
	}
	if code, _, _ := do("PATCH", fmt.Sprintf("/api/docs/%d", id), map[string]string{"title": "x"}, ben, 0); code != 403 {
		t.Errorf("reader changed a document: %d", code)
	}
	if code, _, _ := do("POST", "/api/rules", map[string]any{"kind": "any", "pattern": "x", "nocase": true, "enabled": true}, ben, lib2); code != 403 {
		t.Errorf("reader added a rule: %d", code)
	}
	// the folder watcher looks through both folders, each into its own library
	os.MkdirAll(filepath.Join(priv, "2025", "12"), 0o755)
	imagePDF(t, jb.Bytes(), filepath.Join(priv, "2025", "12", "Brief.pdf"))
	old := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(priv, "2025", "12", "Brief.pdf"), old, old)
	a.watcher.scan()
	ctx := context.Background()
	for len(a.jobs.queue) > 0 {
		a.jobs.run(ctx, <-a.jobs.queue)
	}
	var lib int64
	if err := a.db.QueryRow(`SELECT library_id FROM docs WHERE path = '2025/12/Brief.pdf'`).Scan(&lib); err != nil || lib != lib2 {
		t.Errorf("hand-copied file: library %d, %v", lib, err)
	}
	// moving a document to another library: readers can't, editors take file, tags and sender along
	if code, _, _ := do("POST", fmt.Sprintf("/api/docs/%d/move", id), map[string]any{"library": 1}, ben, 0); code != 403 {
		t.Errorf("a reader moved a document: %d", code)
	}
	if code, out, _ := do("POST", fmt.Sprintf("/api/docs/%d/move", id), map[string]any{"library": 1}, anna, 0); code != 200 {
		t.Fatalf("move: %d %v", code, out)
	}
	moved, _ := a.getDoc(id)
	if _, err := os.Stat(filepath.Join(famDir(a), moved.Path)); err != nil || moved.LibraryID != 1 || moved.Sender != "Praxis Beispiel" || len(moved.Tags) != 1 {
		t.Errorf("after the move: %+v %v", moved, err)
	}
	if _, err := os.Stat(filepath.Join(priv, d.Path)); err == nil {
		t.Error("the file stayed in the old library's folder")
	}
	// only empty libraries can go
	if code, _, _ := do("DELETE", fmt.Sprintf("/api/libraries/%d", lib2), nil, anna, 0); code != 400 {
		t.Errorf("deleted a library with documents: %d", code)
	}
}

func TestLibraryOwnFolder(t *testing.T) {
	a := testApp(t)
	// as before Homes: the first library at the top of the archive folder
	if famDir(a) != filepath.Join(a.cfg.Archive, "family") {
		t.Fatalf("on start the first library went to %s", famDir(a))
	}
	os.Remove(famDir(a))
	a.db.Exec(`UPDATE libraries SET path = '' WHERE id = 1`)
	if _, err := a.createUser("anna", "Anna", "a-long-password", "admin"); err != nil {
		t.Fatal(err)
	}
	// a filed document of the first library, and the folder of a second one
	f, _ := os.Open("testdata/letter.png")
	img, _ := png.Decode(f)
	f.Close()
	var jb bytes.Buffer
	jpeg.Encode(&jb, img, &jpeg.Options{Quality: 80})
	imagePDF(t, jb.Bytes(), filepath.Join(a.cfg.DataDir, "inbox", "1.pdf"))
	id, _ := a.insertDoc(NewDoc{Status: "inbox", Path: "1.pdf", Title: "Rechnung", Sender: "Stadtwerke", Date: "2026-10-24", Text: "Stadtwerke"})
	if err := a.fileDoc(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(a.cfg.Archive, "private"), 0o750)
	a.db.Exec(`INSERT INTO libraries(name, path, created_at) VALUES('Private', ?, ?)`, filepath.Join(a.cfg.Archive, "private"), now())
	os.MkdirAll(filepath.Join(a.cfg.Archive, ".shoebox-backup"), 0o750)

	req := httptest.NewRequest("POST", "/api/libraries/1/own-folder", strings.NewReader(`{"folder":"shared"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.handleLibraryOwnFolder(rec, req)
	if rec.Code != 200 {
		t.Fatalf("move: %d %s", rec.Code, rec.Body.String())
	}
	d, _ := a.getDoc(id)
	p, err := a.docFile(d)
	if err != nil || !strings.HasPrefix(p, filepath.Join(a.cfg.Archive, "shared")+string(filepath.Separator)) || !fileExists(p) {
		t.Fatalf("document now at %s (%v)", p, err)
	}
	for _, stays := range []string{"private", ".shoebox-backup", "home/anna"} {
		if !fileExists(filepath.Join(a.cfg.Archive, stays)) {
			t.Errorf("%s was moved", stays)
		}
	}
	// the folder watcher finds nothing missing
	a.watcher.scan()
	if d, _ := a.getDoc(id); d.Status != "filed" {
		t.Errorf("after the move: %s", d.Status)
	}
}

func TestHomes(t *testing.T) {
	needTools(t, "tesseract", "qpdf", "pdftotext", "pdfinfo")
	a := testApp(t)
	do, session := testHTTP(t, a)
	anna := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	if code, out, _ := do("POST", "/api/users", map[string]any{"username": "ben", "password": "long-password-2", "role": "member"}, anna, 0); code != 200 {
		t.Fatalf("add ben: %d %v", code, out)
	}
	ben := session("/api/login", map[string]string{"username": "ben", "password": "long-password-2"})

	// each sees their own Home first, then Family
	libsOf := func(c *http.Cookie) []any { _, _, l := do("GET", "/api/libraries", nil, c, 0); return l }
	al, bl := libsOf(anna), libsOf(ben)
	if len(al) != 2 || len(bl) != 2 {
		t.Fatalf("libraries: anna %v, ben %v", al, bl)
	}
	aHome, bHome := al[0].(map[string]any), bl[0].(map[string]any)
	annaHome, benHome := int64(aHome["id"].(float64)), int64(bHome["id"].(float64))
	if aHome["home"] != true || aHome["name"] != "Home" || al[1].(map[string]any)["name"] != "Family" || annaHome == benHome {
		t.Fatalf("anna's libraries: %v", al)
	}
	if aHome["path"] != filepath.Join(a.cfg.Archive, "home", "anna") || famDir(a) != filepath.Join(a.cfg.Archive, "family") {
		t.Errorf("folders: %v, family %s", aHome["path"], famDir(a))
	}
	// private, also from admins
	_, all, _ := do("GET", "/api/libraries/all", nil, anna, 0)
	for _, l := range all["libraries"].([]any) {
		if int64(l.(map[string]any)["id"].(float64)) == benHome {
			t.Error("the admin sees ben's Home")
		}
	}
	if code, _, _ := do("PUT", fmt.Sprintf("/api/libraries/%d/members", benHome), map[string]any{"user_id": 1, "role": "reader"}, anna, 0); code != 400 {
		t.Errorf("admin joined ben's Home: %d", code)
	}
	if code, _, _ := do("GET", "/api/docs", nil, anna, benHome); code != 403 {
		t.Errorf("anna reads ben's Home: %d", code)
	}

	// a scan lands in the Home, even while Family is picked, and Family's rules sort it
	a.db.Exec(`INSERT INTO rules(name, kind, pattern, nocase, sender, tags, title, position, enabled, library_id)
		VALUES('Stadtwerke', 'any', 'stadtwerke', 1, 'Stadtwerke Musterstadt', '["Strom"]', 'Stromrechnung', 0, 1, 1)`)
	var mb bytes.Buffer
	mw := multipart.NewWriter(&mb)
	fw, _ := mw.CreateFormFile("pages", "page-1.png")
	img, _ := os.ReadFile("testdata/letter.png")
	fw.Write(img)
	mw.Close()
	code, out, _ := do("POST", "/api/scan", rawBody{mw.FormDataContentType(), mb.Bytes()}, anna, 1)
	if code != 200 || int64(out["library"].(float64)) != annaHome {
		t.Fatalf("scan: %d %v", code, out)
	}

	a.jobs.run(context.Background(), <-a.jobs.queue)
	var j Job
	for _, x := range a.jobs.snapshot() {
		j = x
	}
	d, _ := a.getDoc(j.DocID)
	if d == nil || d.LibraryID != annaHome || d.Status != "inbox" || d.Rule != "Stadtwerke" || d.Sender != "Stadtwerke Musterstadt" {
		t.Fatalf("scanned: %+v (%s)", d, j.Error)
	}
	// the library picked in the app (?library=) wins over the Home; one that can't be added to is refused
	if code, out, _ := do("POST", "/api/scan?library=1", rawBody{mw.FormDataContentType(), mb.Bytes()}, anna, annaHome); code != 200 || out["library"] != 1.0 {
		t.Errorf("scan into Family: %d %v", code, out)
	} else {
		<-a.jobs.queue // not run here
	}
	if code, _, _ := do("POST", fmt.Sprintf("/api/scan?library=%d", benHome), rawBody{mw.FormDataContentType(), mb.Bytes()}, anna, 0); code != 403 {
		t.Errorf("scan into ben's Home: %d", code)
	}

	// shared with Family from Review, though Family has scans of its own (they keep no source hash)
	a.insertDoc(NewDoc{Status: "inbox", Path: "other-scan.pdf", Title: "Another scan", Source: "scan", FileSHA: "abc", LibraryID: 1})
	if code, out, _ := do("POST", fmt.Sprintf("/api/docs/%d/move", d.ID), map[string]any{"library": 1}, anna, annaHome); code != 200 {
		t.Fatalf("move to Family: %d %v", code, out)
	}
	if code, out, _ := do("GET", fmt.Sprintf("/api/docs/%d", d.ID), nil, ben, 1); code != 200 {
		t.Errorf("ben can't see it in Family: %d %v", code, out)
	}

	// a library made from the library menu: only a name, the folder follows it
	for i, want := range []string{"muttis-buero", "muttis-buero-2"} {
		code, out, _ := do("POST", "/api/libraries", map[string]any{"name": "Muttis Büro"}, anna, 0)
		if code != 200 {
			t.Fatalf("create %d: %d %v", i, code, out)
		}
		if p, _ := a.libPath(int64(out["id"].(float64))); p != filepath.Join(a.cfg.Archive, want) {
			t.Errorf("new library in %s, want %s", p, want)
		}
	}

	// renaming oneself: the Home folder follows, a taken name is refused
	if code, _, _ := do("PATCH", "/api/account", map[string]any{"username": "ben"}, anna, 0); code != 400 {
		t.Errorf("took ben's username: %d", code)
	}
	if code, out, _ := do("PATCH", "/api/account", map[string]any{"username": "anna.b", "name": "Anna B."}, anna, 0); code != 200 || out["user"].(map[string]any)["username"] != "anna.b" {
		t.Fatalf("rename: %d %v", code, out)
	}
	if p, _ := a.libPath(annaHome); p != filepath.Join(a.cfg.Archive, "home", "anna.b") || !fileExists(p) || fileExists(filepath.Join(a.cfg.Archive, "home", "anna")) {
		t.Errorf("Home after the rename: %s", p)
	}
	session("/api/login", map[string]string{"username": "anna.b", "password": "long-password-1"})

	// an account goes with its Home, but only an empty one
	id, _ := a.insertDoc(NewDoc{Status: "inbox", Path: "x.pdf", Title: "Ben's", LibraryID: benHome})
	if code, _, _ := do("DELETE", "/api/users/2", nil, anna, 0); code != 400 {
		t.Errorf("deleted ben with documents in his Home: %d", code)
	}
	a.db.Exec(`DELETE FROM docs WHERE id = ?`, id)
	if code, out, _ := do("DELETE", "/api/users/2", nil, anna, 0); code != 200 {
		t.Fatalf("delete ben: %d %v", code, out)
	}
	if a.homeOwner(benHome) != 0 || a.homeLib(2) != 0 {
		t.Error("ben's Home is left over")
	}
}

func TestMetrics(t *testing.T) {
	a := testApp(t)
	do, session := testHTTP(t, a)
	anna := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	if code, out, _ := do("POST", "/api/users", map[string]any{"username": "ben", "password": "long-password-2", "role": "member"}, anna, 0); code != 200 {
		t.Fatalf("add ben: %d %v", code, out)
	}
	ben := session("/api/login", map[string]string{"username": "ben", "password": "long-password-2"})
	a.insertDoc(NewDoc{Status: "filed", Path: "2026/01/a.pdf", Title: "A", Pages: 2, Size: 1000, Source: "upload", LibraryID: 1})
	a.insertDoc(NewDoc{Status: "inbox", Path: "b.pdf", Title: "B", Pages: 1, Size: 500, Source: "scan", LibraryID: a.homeLib(2)})

	_, out, _ := do("GET", "/api/metrics", nil, anna, 0)
	prom, _ := out["_raw"].(string)
	for _, want := range []string{`shoebox_documents{library="Family",status="filed"} 1`, `shoebox_documents{library="Homes",status="inbox"} 1`,
		`shoebox_pages{library="Family"} 2`, "# TYPE shoebox_ocr_seconds_total counter", `shoebox_info{version="`} {
		if !strings.Contains(prom, want) {
			t.Errorf("prometheus: no %q in\n%s", want, prom)
		}
	}
	if strings.Contains(prom, `library="Home"`) {
		t.Error("a single Home shows up")
	}
	_, js, _ := do("GET", "/api/metrics?format=json", nil, anna, 0)
	if js["documents"] != 2.0 || js["inbox"] != 1.0 || js["libraries"].(map[string]any)["Family"].(map[string]any)["filed"] != 1.0 {
		t.Errorf("json: %v", js)
	}
	_, inf, _ := do("GET", "/api/metrics?format=influx", nil, anna, 0)
	if s, _ := inf["_raw"].(string); !strings.Contains(s, "shoebox_documents,library=Family,status=filed value=1 ") {
		t.Errorf("influx:\n%s", s)
	}
	if code, _, _ := do("GET", "/api/metrics", nil, ben, 0); code != 403 {
		t.Errorf("a member read the metrics: %d", code)
	}
	// a read-only token may go into the URL, a full one not
	_, ro, _ := do("POST", "/api/tokens", map[string]any{"name": "grafana", "readonly": true}, anna, 0)
	_, rw, _ := do("POST", "/api/tokens", map[string]any{"name": "script"}, anna, 0)
	if code, _, _ := do("GET", "/api/metrics?token="+ro["token"].(string), nil, nil, 0); code != 200 {
		t.Errorf("read-only token in the URL: %d", code)
	}
	if code, _, _ := do("GET", "/api/metrics?token="+rw["token"].(string), nil, nil, 0); code != 403 {
		t.Errorf("full token in the URL: %d", code)
	}

	// pushing: the body arrives in the chosen format, with the header
	got := make(chan *http.Request, 1)
	var gotBody string
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		got <- r
	}))
	defer sink.Close()
	if code, out, _ := do("POST", "/api/metrics/push", map[string]any{"url": sink.URL + "/write", "format": "influx", "header": "Authorization: Token abc"}, anna, 0); code != 200 {
		t.Fatalf("push: %d %v", code, out)
	}
	r := <-got
	if r.Header.Get("Authorization") != "Token abc" || !strings.Contains(gotBody, "shoebox_pages,library=Family value=2 ") {
		t.Errorf("pushed %q with %q", gotBody, r.Header.Get("Authorization"))
	}
	// the header is a secret: saved, but not sent back
	s := a.settings()
	s.Metrics = MetricsPush{URL: sink.URL, Format: "json", Minutes: 5, Header: "X-Key: secret"}
	a.saveSettings(s)
	if _, out, _ := do("GET", "/api/settings", nil, ben, 0); out["metrics_header_set"] != true || strings.Contains(fmt.Sprint(out), "secret") {
		t.Errorf("settings show the header: %v", out["settings"])
	}
}

func TestAIOnly(t *testing.T) {
	needTools(t, "tesseract", "qpdf", "pdftotext", "pdfinfo", "pdftoppm")
	a := testApp(t)
	broken := false
	pages := 0
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken {
			http.Error(w, "out of memory", 500)
			return
		}
		pages++
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"content":"Stadtwerke Musterstadt\nRechnungsdatum 24.10.2026\nGesamtbetrag 84,20 EUR\nModellwort Zitronenfalter"}}]}`))
	}))
	defer ai.Close()
	s := a.settings()
	s.AI = AISettings{Enabled: true, Only: true, BaseURL: ai.URL, Model: "ocr", TimeoutSec: 30, MaxPages: 5}
	a.saveSettings(s)

	// the model reads alone: its text, no Tesseract text layer in the PDF
	j := waitJob(t, a, scanJob(t, a, 1))
	d, _ := a.getDoc(j.DocID)
	if d == nil || d.OCR != "ai" || pages != 1 {
		t.Fatalf("AI only: %+v (%s), model asked %d times", d, j.Error, pages)
	}
	if docs, _, _ := a.listDocs(DocQuery{Library: 1, Q: "zitronenfalter", Status: "inbox"}); len(docs) != 1 {
		t.Errorf("the model's text is not searchable: lib %d, text %q", d.LibraryID, a.docText(d.ID))
	}
	p, _ := a.docFile(d)
	if hasText(pdfText(context.Background(), p)) {
		t.Error("the PDF got a text layer although the model reads alone")
	}
	if n := pdfPages(context.Background(), p); n != 1 {
		t.Errorf("the PDF has %d pages", n)
	}

	// the model fails: Tesseract after all, so the document has its text
	broken = true
	j = waitJob(t, a, scanJob(t, a, 2))
	d, _ = a.getDoc(j.DocID)
	if d == nil || d.OCR != "tesseract" || !strings.Contains(strings.ToLower(a.docText(d.ID)), "stadtwerke") {
		t.Fatalf("fallback: %+v (%s)", d, j.Error)
	}
}

func TestAIEnrich(t *testing.T) {
	needTools(t, "tesseract", "qpdf", "pdftotext", "pdfinfo", "pdftoppm")
	a := testApp(t)
	do, session := testHTTP(t, a)
	anna := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	// the archive's own words: tags that exist in Family
	for _, tag := range []string{"Strom", "Rechnung", "Versicherung", "Auto", "Steuer", "Bank", "Arzt", "Schule", "Miete", "Handy"} {
		a.db.Exec(`INSERT INTO tags(library_id, name) VALUES(1, ?)`, tag)
	}
	var schemaSeen, refuseSchema bool
	var lastPrompt string
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		_, hasSchema := in["response_format"]
		if hasSchema && refuseSchema {
			http.Error(w, `{"error":"response_format not supported"}`, 400)
			return
		}
		schemaSeen = schemaSeen || hasSchema
		msgs := in["messages"].([]any)
		if c, ok := msgs[0].(map[string]any)["content"].(string); ok {
			lastPrompt = c
		}
		w.Header().Set("Content-Type", "application/json")
		ans := map[string]any{"title": "Stromrechnung Oktober", "date": "2026-10-24", "sender": "Stadtwerke Musterstadt", "amount": 84.2,
			"tags": []string{"strom", "Rechnung", "Fantasie"}, "new_tags": []string{"Energie"},
			"keywords": []string{"Kundennummer 4711", "Abschlag", "Kundennummer 4711"},
			"summary":  "Jahresabrechnung Strom mit 84,20 € Nachzahlung.", "due": "2026-11-30", "action": "Betrag überweisen"}
		b, _ := json.Marshal(ans)
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(b)}}}})
		w.Write(out)
	}))
	defer ai.Close()
	s := a.settings()
	s.AI = AISettings{Enabled: true, Fields: true, BaseURL: ai.URL, Model: "m", TimeoutSec: 30, MaxPages: 2}
	s.Sidecar = true
	a.saveSettings(s)

	j := waitJob(t, a, scanJob(t, a, 1))
	d, _ := a.getDoc(j.DocID)
	if d == nil {
		t.Fatalf("no document: %s", j.Error)
	}
	if !schemaSeen || !strings.Contains(lastPrompt, "EXISTING TAGS: ") || !strings.Contains(lastPrompt, "Today is ") {
		t.Errorf("prompt or schema missing (schema %v):\n%s", schemaSeen, lastPrompt)
	}
	// tags only from the archive's words, spelled as there; no new ones with ten tags
	if !containsFold(d.Tags, "Strom") || !containsFold(d.Tags, "Rechnung") || containsFold(d.Tags, "Fantasie") || containsFold(d.Tags, "Energie") {
		t.Errorf("tags: %v", d.Tags)
	}
	if d.Summary == "" || len(d.Keywords) != 2 || d.Due != "2026-11-30" || d.Action != "Betrag überweisen" {
		t.Errorf("enriched: summary %q keywords %v due %q action %q", d.Summary, d.Keywords, d.Due, d.Action)
	}
	if docs, _, _ := a.listDocs(DocQuery{Library: 1, Q: "abschlag", Status: "inbox"}); len(docs) != 1 {
		t.Error("keywords are not searchable")
	}

	// to do: listed until marked done
	_, todo, _ := do("GET", "/api/todo", nil, anna, 0)
	if list := todo["docs"].([]any); len(list) != 1 || list[0].(map[string]any)["due"] != "2026-11-30" {
		t.Errorf("todo: %v", todo)
	}

	// the .md next to the filed PDF, moved along with a new title, and to the trash with the PDF
	if code, out, _ := do("POST", fmt.Sprintf("/api/docs/%d/file", d.ID), map[string]any{}, anna, 1); code != 200 {
		t.Fatalf("file: %d %v", code, out)
	}
	d, _ = a.getDoc(d.ID)
	p, _ := a.docFile(d)
	md, err := os.ReadFile(sidecarPath(p))
	if err != nil || !strings.Contains(string(md), `due: 2026-11-30`) || !strings.Contains(string(md), "Jahresabrechnung Strom") || !strings.Contains(string(md), `tags: ["`) {
		t.Fatalf("sidecar %s: %v\n%s", sidecarPath(p), err, md)
	}
	title := "Strom Jahresabrechnung"
	do("PATCH", fmt.Sprintf("/api/docs/%d", d.ID), map[string]any{"title": title}, anna, 1)
	d, _ = a.getDoc(d.ID)
	p2, _ := a.docFile(d)
	if p2 == p || !fileExists(sidecarPath(p2)) || fileExists(sidecarPath(p)) {
		t.Errorf("sidecar after renaming: %s (old %s)", sidecarPath(p2), sidecarPath(p))
	}
	if code, _, _ := do("PATCH", fmt.Sprintf("/api/docs/%d", d.ID), map[string]any{"done": true}, anna, 1); code != 200 {
		t.Error("marking done failed")
	}
	_, todo, _ = do("GET", "/api/todo", nil, anna, 0)
	if list := todo["docs"].([]any); len(list) != 0 {
		t.Errorf("done, but still to do: %v", list)
	}

	// asking again later, from a server that can't take a schema: asked again without one
	refuseSchema = true
	empty := ""
	a.patchDoc(d.ID, DocPatch{Summary: &empty})
	if code, out, _ := do("POST", fmt.Sprintf("/api/docs/%d/enrich", d.ID), nil, anna, 1); code != 200 || out["doc"].(map[string]any)["summary"] == "" {
		t.Errorf("enrich again: %d %v", code, out)
	}
	if code, _, _ := do("DELETE", fmt.Sprintf("/api/docs/%d", d.ID), nil, anna, 1); code != 200 || fileExists(sidecarPath(p2)) {
		t.Errorf("the .md stayed after deleting: %d", code)
	}
}

func TestParseEnrich(t *testing.T) {
	// a young archive: new tags are taken; a deadline before the document's date is not
	f, err := parseEnrich("```json\n{\"title\":\"Kündigungsbestätigung\",\"date\":\"2026-05-02\",\"sender\":\"Fitness\",\"amount\":null,"+
		"\"tags\":[\"Vertrag\"],\"new_tags\":[\"Sport\",\"Vertrag\",\"Kündigung\"],\"keywords\":[],\"summary\":\"\",\"due\":\"2026-04-01\",\"action\":\"\"}\n```", []string{"Vertrag"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.Tags, ",") != "Vertrag,Sport,Kündigung" || f.Due != "" || f.AmountCents != nil {
		t.Errorf("young archive: %+v", f)
	}
	if _, err := parseEnrich("Sorry, I can't read that.", nil); err == nil {
		t.Error("no JSON, but no error")
	}
}

func TestSemanticSearch(t *testing.T) {
	a := testApp(t)
	do, session := testHTTP(t, a)
	anna := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	// a stand-in embedding model that knows three topics
	topics := [][]string{{"kfz", "fahrzeug", "auto", "haftpflicht", "wagen"}, {"strom", "energie", "kwh"}, {"zahn", "arzt", "behandlung"}}
	calls := 0
	emb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var in struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		var data []any
		for i, text := range in.Input {
			v := []float64{0, 0, 0, 0.15}
			low := strings.ToLower(text)
			for k, words := range topics {
				for _, wd := range words {
					if strings.Contains(low, wd) {
						v[k]++
					}
				}
			}
			data = append(data, map[string]any{"index": i, "embedding": v})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer emb.Close()
	s := a.settings()
	s.AI = AISettings{Enabled: true, BaseURL: emb.URL, EmbedModel: "emb", TimeoutSec: 30}
	a.saveSettings(s)

	car, _ := a.insertDoc(NewDoc{Status: "filed", Path: "2026/01/a.pdf", Title: "Beitragsrechnung", Date: "2026-01-10", LibraryID: 1,
		Text: "Ihre Kfz-Haftpflichtversicherung für den Wagen M-AB 123. Bitte zahlen Sie den Beitrag."})
	power, _ := a.insertDoc(NewDoc{Status: "filed", Path: "2026/02/b.pdf", Title: "Stromrechnung", Date: "2026-02-10", LibraryID: 1, Text: "Verbrauch 2400 kWh Strom"})
	a.insertDoc(NewDoc{Status: "filed", Path: "2026/03/c.pdf", Title: "Zahnarzt", Date: "2026-03-10", LibraryID: 1, Text: "Behandlung Zahnreinigung"})
	if n, err := a.embedSome(context.Background(), a.settings().AI, 20); n != 3 || err != nil {
		t.Fatalf("indexed %d: %v", n, err)
	}
	search := func(q string) []any {
		_, out, _ := do("GET", "/api/docs?sort=relevance&q="+url.QueryEscape(q), nil, anna, 1)
		return out["docs"].([]any)
	}
	// a word that isn't in the letter: found by meaning, with the closest piece
	got := search("Fahrzeug")
	if len(got) == 0 || int64(got[0].(map[string]any)["id"].(float64)) != car || got[0].(map[string]any)["why"] != "meaning" || got[0].(map[string]any)["snippet"] == "" {
		t.Fatalf("Fahrzeug: %v", got)
	}
	for _, d := range got {
		if strings.Contains(fmt.Sprint(d.(map[string]any)["title"]), "Zahnarzt") {
			t.Error("an unrelated document came along")
		}
	}
	if _, out, _ := do("GET", "/api/docs?sort=relevance&exact=1&q=Fahrzeug", nil, anna, 1); out["total"] != 0.0 {
		t.Errorf("full-text alone found %v", out["total"])
	}
	// words and meaning both: first
	if got := search("Strom"); len(got) == 0 || int64(got[0].(map[string]any)["id"].(float64)) != power || got[0].(map[string]any)["why"] != "both" {
		t.Errorf("Strom: %v", got)
	}
	// the other filters still apply
	if _, out, _ := do("GET", "/api/docs?sort=relevance&year=2025&q=Fahrzeug", nil, anna, 1); out["total"] != 0.0 {
		t.Errorf("year filter ignored: %v", out)
	}
	// an edit makes the vectors again
	title := "Kfz Beitrag 2026"
	a.patchDoc(car, DocPatch{Title: &title})
	if n, _ := a.embedSome(context.Background(), a.settings().AI, 20); n != 1 {
		t.Errorf("after an edit %d documents indexed again", n)
	}
	if _, st, _ := do("GET", "/api/semantic", nil, anna, 0); st["done"] != 3.0 || st["total"] != 3.0 {
		t.Errorf("status: %v", st)
	}
}

func TestAsk(t *testing.T) {
	a := testApp(t)
	do, session := testHTTP(t, a)
	anna := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	if code, out, _ := do("POST", "/api/users", map[string]any{"username": "ben", "password": "long-password-2", "role": "member"}, anna, 0); code != 200 {
		t.Fatalf("add ben: %d %v", code, out)
	}
	if code, _, _ := do("POST", "/api/ask", map[string]any{"question": "Wann endet der Handyvertrag?"}, anna, 0); code != 400 {
		t.Errorf("without a model: %d", code)
	}
	var prompt string
	chat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		prompt = in["messages"].([]any)[0].(map[string]any)["content"].(string)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{
			"content": "<think>hm</think>Der Handyvertrag läuft bis zum 31.03.2027 [1]."}}}})
	}))
	defer chat.Close()
	s := a.settings()
	s.AI = AISettings{Enabled: true, BaseURL: chat.URL, Model: "m", TimeoutSec: 30}
	a.saveSettings(s)
	mobile, _ := a.insertDoc(NewDoc{Status: "filed", Path: "2025/04/v.pdf", Title: "Handyvertrag", Sender: "Funkfix", Date: "2025-04-01", LibraryID: 1,
		Due: "2027-03-31", Action: "kündigen", Text: "Ihr Handyvertrag Tarif L läuft 24 Monate bis 31.03.2027. Kündigungsfrist drei Monate."})
	a.insertDoc(NewDoc{Status: "filed", Path: "2026/01/s.pdf", Title: "Stromrechnung", LibraryID: 1, Text: "Strom 2400 kWh"})
	// in ben's private Home: anna's question must not reach it
	a.insertDoc(NewDoc{Status: "filed", Path: "x.pdf", Title: "Bens Handyvertrag", LibraryID: a.homeLib(2), Text: "Handyvertrag Geheimtarif"})

	code, out, _ := do("POST", "/api/ask", map[string]any{"question": "Wann endet der Handyvertrag?"}, anna, 0)
	if code != 200 {
		t.Fatalf("ask: %d %v", code, out)
	}
	if !strings.Contains(prompt, `"Handyvertrag", from Funkfix`) || !strings.Contains(prompt, "deadline 2027-03-31 (kündigen)") || !strings.Contains(prompt, "Wann endet der Handyvertrag?") {
		t.Errorf("prompt:\n%s", prompt)
	}
	if strings.Contains(prompt, "Geheimtarif") {
		t.Error("a document from someone else's Home reached the model")
	}
	src := out["sources"].([]any)
	if out["answer"] != "Der Handyvertrag läuft bis zum 31.03.2027 [1]." || len(src) == 0 || int64(src[0].(map[string]any)["id"].(float64)) != mobile {
		t.Errorf("answer: %v", out)
	}
	// nothing about it: no model call, a plain answer
	prompt = ""
	_, out, _ = do("POST", "/api/ask", map[string]any{"question": "Zahnarztrechnung Implantat?"}, anna, 0)
	if prompt != "" || len(out["sources"].([]any)) != 0 {
		t.Errorf("nothing found, but: %v (prompt %q)", out, prompt)
	}
}

func TestAskSums(t *testing.T) {
	a := testApp(t)
	do, session := testHTTP(t, a)
	anna := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	if code, out, _ := do("POST", "/api/users", map[string]any{"username": "ben", "password": "long-password-2", "role": "member"}, anna, 0); code != 200 {
		t.Fatalf("add ben: %d %v", code, out)
	}
	var plans int
	var answerPrompt string
	plan := `{"aggregate":"sum","words":"Strom","tags":[],"sender":"","from":"2025-01-01","to":"2025-12-31"}`
	chat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		content := "Insgesamt 1.023,00 € [1]."
		if _, ok := in["response_format"]; ok { // the plan
			plans++
			content = plan
		} else {
			answerPrompt = in["messages"].([]any)[0].(map[string]any)["content"].(string)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
	}))
	defer chat.Close()
	s := a.settings()
	s.AI = AISettings{Enabled: true, BaseURL: chat.URL, Model: "m", TimeoutSec: 30}
	a.saveSettings(s)
	cents := func(c int64) *int64 { return &c }
	var want int64
	for m := 1; m <= 12; m++ {
		c := int64(8000 + m*100) // 81,00 … 92,00
		want += c
		a.insertDoc(NewDoc{Status: "filed", Path: fmt.Sprintf("2025/%02d/s.pdf", m), Title: fmt.Sprintf("Stromrechnung %02d", m), Sender: "Stadtwerke",
			Date: fmt.Sprintf("2025-%02d-15", m), AmountCents: cents(c), LibraryID: 1, Text: "Abschlag Strom"})
	}
	a.insertDoc(NewDoc{Status: "filed", Path: "2024/12/s.pdf", Title: "Stromrechnung 12", Date: "2024-12-15", AmountCents: cents(9999), LibraryID: 1})
	a.insertDoc(NewDoc{Status: "filed", Path: "2025/05/m.pdf", Title: "Mietvertrag", Date: "2025-05-01", AmountCents: cents(120000), LibraryID: 1,
		Text: "Strom und Gas zahlt der Mieter selbst."})
	a.insertDoc(NewDoc{Status: "filed", Path: "x.pdf", Title: "Stromrechnung Ben", Date: "2025-03-01", AmountCents: cents(5000), LibraryID: a.homeLib(2)})

	code, out, _ := do("POST", "/api/ask", map[string]any{"question": "Was haben wir 2025 insgesamt für Strom bezahlt?"}, anna, 0)
	if code != 200 || out["calc"] == nil {
		t.Fatalf("ask: %d %v", code, out)
	}
	c := out["calc"].(map[string]any)
	if int64(c["total_cents"].(float64)) != want || c["count"] != 12.0 || len(c["items"].([]any)) != 12 {
		t.Errorf("calc: total %v (want %d), count %v", c["total_cents"], want, c["count"])
	}
	if !strings.Contains(answerPrompt, fmt.Sprintf("Total %d.%02d over 12 documents", want/100, want%100)) {
		t.Errorf("the model wasn't given the figures:\n%s", answerPrompt)
	}
	// a count
	plan = `{"aggregate":"count","words":"","tags":[],"sender":"Stadtwerke","from":"","to":""}`
	_, out, _ = do("POST", "/api/ask", map[string]any{"question": "Wie viele Briefe kamen von den Stadtwerken?"}, anna, 0)
	if c := out["calc"].(map[string]any); c["kind"] != "count" || c["count"] != 12.0 {
		t.Errorf("count: %v", c)
	}
	// nothing matches: said so without asking the model for an answer
	plan = `{"aggregate":"sum","words":"Zahnarzt","tags":[],"sender":"","from":"","to":""}`
	answerPrompt = ""
	_, out, _ = do("POST", "/api/ask", map[string]any{"question": "Wie viel kostete der Zahnarzt insgesamt?"}, anna, 0)
	if !strings.HasPrefix(fmt.Sprint(out["answer"]), "No documents match") || answerPrompt != "" {
		t.Errorf("no match: %v", out)
	}
	// not a sum or a count: no plan at all
	n := plans
	do("POST", "/api/ask", map[string]any{"question": "Wer ist unser Stromanbieter?"}, anna, 0)
	if plans != n {
		t.Error("a plan for a question without a sum")
	}
}

// a stand-in for LiteParse's lit: "models list" says the model is there,
// "parse" answers in lit's JSON (or fails, with LIT_FAIL set)
const fakeLit = `#!/bin/sh
case "$1" in
--version) echo 2.24.0 ;;
models) [ "$2" = list ] && echo "ocria-nano@1.5.1  111.0 MB  $HOME/.cache/liteparse/models/ocria-nano" ;;
parse)
  [ -n "$LIT_FAIL" ] && { echo "boom" >&2; exit 1; }
  for x in "$@"; do case "$x" in --format|--quiet|-o|-*) case "$x" in --format|--quiet|-o) ;; *) echo "error: unknown option '$x'" >&2; exit 1 ;; esac ;; esac; done
  while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
  cat > "$out" <<'J'
{"pages":[{"page":1,"width":595.2,"height":841.92,"text":"Stadtwerke Musterstadt GmbH\nGrüße aus Köln: 84,20 €","text_items":[
 {"text":"Stadtwerke Musterstadt GmbH","x":56.8,"y":55.2,"width":337,"height":26.3},
 {"text":"Grüße aus Köln: 84,20 €","x":56.8,"y":120,"width":250,"height":14}]}]}
J
  ;;
esac
`

func TestOCRia(t *testing.T) {
	needTools(t, "tesseract", "qpdf", "pdftotext", "pdfinfo", "pdftoppm")
	a := testApp(t)
	lit := filepath.Join(t.TempDir(), "lit")
	os.WriteFile(lit, []byte(fakeLit), 0o755)
	t.Setenv("SB_LIT", lit)
	s := a.settings()
	s.OCREngine = "ocria"
	a.saveSettings(s)

	j := waitJob(t, a, scanJob(t, a, 1))
	d, _ := a.getDoc(j.DocID)
	if d == nil || d.OCR != "ocria" {
		t.Fatalf("scan with OCRia-nano: %+v (%s)", d, j.Error)
	}
	p, _ := a.docFile(d)
	// a real hidden text layer: other PDF viewers find the words, umlauts and € too
	if layer := pdfText(context.Background(), p); !strings.Contains(layer, "Grüße aus Köln: 84,20 €") {
		t.Errorf("text layer: %q", layer)
	}
	if !strings.Contains(a.docText(d.ID), "Stadtwerke Musterstadt GmbH") {
		t.Error("the text isn't searchable")
	}
	// lit fails: Tesseract reads it after all
	t.Setenv("LIT_FAIL", "1")
	a.ocria.checked = time.Time{}
	j = waitJob(t, a, scanJob(t, a, 2))
	if d, _ = a.getDoc(j.DocID); d == nil || d.OCR != "tesseract" || !strings.Contains(strings.ToLower(a.docText(d.ID)), "stadtwerke") {
		t.Errorf("fallback: %+v (%s)", d, j.Error)
	}
	// chosen, but lit isn't installed: Tesseract, no error
	t.Setenv("SB_LIT", filepath.Join(t.TempDir(), "missing"))
	a.ocria.checked = time.Time{}
	j = waitJob(t, a, scanJob(t, a, 3))
	if d, _ = a.getDoc(j.DocID); d == nil || d.OCR != "tesseract" {
		t.Errorf("without lit: %+v (%s)", d, j.Error)
	}
}

// With the real OCRia-nano: SB_TEST_LIT (the lit command) and
// SB_TEST_LIT_HOME (a home whose .cache/liteparse holds the model).
func TestOCRiaReal(t *testing.T) {
	lit, home := os.Getenv("SB_TEST_LIT"), os.Getenv("SB_TEST_LIT_HOME")
	if lit == "" || home == "" {
		t.Skip("set SB_TEST_LIT and SB_TEST_LIT_HOME to test with the real model")
	}
	needTools(t, "qpdf", "pdftotext", "pdfinfo")
	a := testApp(t)
	t.Setenv("SB_LIT", lit)
	os.MkdirAll(a.litHome(), 0o750)
	os.Symlink(filepath.Join(home, ".cache"), filepath.Join(a.litHome(), ".cache"))
	s := a.settings()
	s.OCREngine = "ocria"
	a.saveSettings(s)
	j := waitJob(t, a, scanJob(t, a, 1))
	d, _ := a.getDoc(j.DocID)
	if d == nil || d.OCR != "ocria" {
		t.Fatalf("real OCRia-nano: %+v (%s)", d, j.Error)
	}
	p, _ := a.docFile(d)
	layer := pdfText(context.Background(), p)
	for _, want := range []string{"Stadtwerke Musterstadt", "Gesamtbetrag", "84,20"} {
		if !strings.Contains(layer, want) {
			t.Errorf("text layer lacks %q:\n%s", want, layer)
		}
	}
	t.Logf("OCRia-nano text layer:\n%s", layer)
}
