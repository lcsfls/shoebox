package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What one account must not learn about, or do to, another's documents.
func TestPrivacyBetweenAccounts(t *testing.T) {
	a := testApp(t)
	do, session := testHTTP(t, a)
	anna := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	do("POST", "/api/users", map[string]any{"username": "ben", "password": "long-password-2", "role": "member"}, anna, 0)
	ben := session("/api/login", map[string]string{"username": "ben", "password": "long-password-2"})
	annaHome, benHome := a.homeLib(1), a.homeLib(2)

	// a finished Family letter whose document anna moved into her Home
	p, _ := a.inArchive(annaHome, "letter.pdf")
	if err := os.WriteFile(p, []byte("%PDF-private-copy"), 0o640); err != nil {
		t.Fatal(err)
	}
	id, err := a.insertDoc(NewDoc{LibraryID: annaHome, Status: "filed", Path: "letter.pdf", SHA256: "x", FileSHA: "x", Title: "Letter", Source: "letter", AddedBy: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`INSERT INTO letters(library_id, status, form, lang, recipient, your_ref, our_ref, date, subject, salutation, body, closing, signature, enclosures, doc_id, created_by, created_at, updated_at)
		VALUES(1, 'final', 'B', 'de', 'X', '', '', '2026-01-01', 'S', '', 'Text', '', '', '', ?, 1, ?, ?)`, id, now(), now()); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := do("GET", "/api/letters/1/pdf", nil, anna, 1); code != 200 || !strings.Contains(fmt.Sprint(out["_raw"]), "private-copy") {
		t.Errorf("anna gets her own document: %d", code)
	}
	if code, out, _ := do("GET", "/api/letters/1/pdf", nil, ben, 1); code != 200 || strings.Contains(fmt.Sprint(out["_raw"]), "private-copy") {
		t.Errorf("ben reads a document from anna's Home through the letter: %d", code)
	}

	// storage: no one else's Home, not even for admins
	for _, c := range []struct {
		who   *http.Cookie
		other int64
	}{{anna, benHome}, {ben, annaHome}} {
		_, out, _ := do("GET", "/api/storage", nil, c.who, 0)
		libs, _ := out["libraries"].([]any)
		if len(libs) != 1 || int64(libs[0].(map[string]any)["id"].(float64)) == c.other {
			t.Errorf("storage lists %v", libs)
		}
	}

	// jobs of a library one isn't in can't be dismissed
	a.jobs.mu.Lock()
	a.jobs.list = append(a.jobs.list, &Job{ID: 901, LibraryID: annaHome, State: "failed"})
	a.jobs.mu.Unlock()
	if code, _, _ := do("DELETE", "/api/jobs/901", nil, ben, 0); code != 404 || len(a.jobs.snapshot()) != 1 {
		t.Errorf("ben dismissed anna's job: %d", code)
	}
	if code, _, _ := do("DELETE", "/api/jobs/901", nil, anna, 0); code != 200 || len(a.jobs.snapshot()) != 0 {
		t.Errorf("anna can't dismiss her job: %d", code)
	}

	// the export's address may hold a token
	s := a.settings()
	s.Metrics.URL = "https://stats.example/write?token=abc"
	a.saveSettings(s)
	url := func(c *http.Cookie) any {
		_, out, _ := do("GET", "/api/settings", nil, c, 0)
		return out["settings"].(map[string]any)["metrics"].(map[string]any)["url"]
	}
	if url(ben) != "" || url(anna) != s.Metrics.URL {
		t.Errorf("metrics address: ben %v, anna %v", url(ben), url(anna))
	}
}

// Behind a proxy that appends to X-Forwarded-For, made-up entries in front
// must not get a client around the sign-in limit.
func TestClientIPBehindProxy(t *testing.T) {
	a := &App{cfg: Config{TrustProx: true, DataDir: filepath.Join(t.TempDir())}}
	r := httptest.NewRequest("POST", "/api/login", nil)
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.9")
	if ip := a.clientIP(r); ip != "203.0.113.9" {
		t.Errorf("client is %s", ip)
	}
	r.Header.Add("X-Forwarded-For", "203.0.113.10")
	if ip := a.clientIP(r); ip != "203.0.113.10" {
		t.Errorf("two headers: client is %s", ip)
	}
	a.cfg.TrustProx = false
	if ip := a.clientIP(r); ip != "192.0.2.1" {
		t.Errorf("without a proxy: client is %s", ip)
	}
}

func TestLimiterForgets(t *testing.T) {
	l := newLimiter(2, time.Millisecond)
	for i := range 1500 {
		l.allow(fmt.Sprint(i))
	}
	time.Sleep(3 * time.Millisecond)
	l.allow("x")
	if len(l.hits) > 1001 { // it tidies up from 1000 on
		t.Errorf("%d addresses kept", len(l.hits))
	}
}
