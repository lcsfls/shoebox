package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// OCRia-nano (LlamaIndex, 32M parameters, CPU) as the text recognition
// instead of Tesseract, through LiteParse's command line tool `lit`
// (npm package @llamaindex/liteparse, which needs Node.js and is built for
// x86_64 Linux). The model is downloaded from Hugging Face only when an
// admin asks for it (Settings → Text recognition), into SB_DATA/liteparse.
// lit gives every line with its position, so the PDF gets a real hidden
// text layer as with Tesseract. Whatever goes wrong, Tesseract steps in.

func litBinary() string {
	if p := env("SB_LIT", ""); p != "" {
		return p
	}
	if p, err := exec.LookPath("lit"); err == nil {
		return p
	}
	return ""
}

// litHome: lit keeps its models under $HOME/.cache/liteparse.
func (a *App) litHome() string { return filepath.Join(a.cfg.DataDir, "liteparse") }

func (a *App) lit(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	bin := litBinary()
	if bin == "" {
		return nil, errors.New("LiteParse (lit) is not installed")
	}
	os.MkdirAll(a.litHome(), 0o750)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "HOME="+a.litHome())
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.Bytes(), err
}

type ocriaState struct {
	mu      sync.Mutex
	ready   bool // lit and the model are there (checked at most once a minute)
	checked time.Time
	pulling bool
	output  string // what the last download printed (the licence notice)
	err     string
}

// ocriaReady: lit is installed and the model downloaded.
func (a *App) ocriaReady(ctx context.Context) bool {
	st := &a.ocria
	st.mu.Lock()
	if time.Since(st.checked) < time.Minute {
		r := st.ready
		st.mu.Unlock()
		return r
	}
	st.mu.Unlock()
	out, err := a.lit(ctx, 20*time.Second, "models", "list")
	ready := err == nil && bytes.Contains(out, []byte("ocria-nano@"))
	st.mu.Lock()
	st.ready, st.checked = ready, time.Now()
	st.mu.Unlock()
	return ready
}

// recognizePDF puts a hidden text layer on a PDF of pictures (in → out):
// with OCRia-nano when it is chosen and there, else (or when it fails)
// with Tesseract. It gives the text and the engine that read it.
func (a *App) recognizePDF(ctx context.Context, in, out string) (string, string, error) {
	s := a.settings()
	if s.OCREngine == "ocria" && a.ocriaReady(ctx) {
		text, err := a.ocriaPDF(ctx, in, out)
		if err == nil && hasText(text) {
			return text, "ocria", nil
		}
		log.Printf("OCRia-nano: %v; Tesseract instead", err)
	}
	text, err := ocrPDF(ctx, in, out, s.Languages)
	return text, "tesseract", err
}

// recognizeImages: photographed pages into a PDF with its text layer.
func (a *App) recognizeImages(ctx context.Context, images []string, out string) (string, string, error) {
	s := a.settings()
	if s.OCREngine == "ocria" && a.ocriaReady(ctx) {
		raw := out + ".pictures.pdf"
		if err := imagesToPDF(images, raw); err == nil { // TIFF and WebP take the Tesseract way
			defer os.Remove(raw)
			if text, err := a.ocriaPDF(ctx, raw, out); err == nil && hasText(text) {
				return text, "ocria", nil
			} else {
				log.Printf("OCRia-nano: %v; Tesseract instead", err)
			}
		}
	}
	text, err := ocrImages(ctx, images, s.Languages, out)
	return text, "tesseract", err
}

type litResult struct {
	Pages []struct {
		Page      int     `json:"page"`
		Width     float64 `json:"width"`
		Height    float64 `json:"height"`
		Text      string  `json:"text"`
		TextItems []struct {
			Text   string  `json:"text"`
			X      float64 `json:"x"`
			Y      float64 `json:"y"`
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
		} `json:"text_items"`
	} `json:"pages"`
}

// ocriaPDF reads the pages with OCRia-nano and lays the lines it found, at
// their places, as invisible text over the pages (qpdf --overlay).
func (a *App) ocriaPDF(ctx context.Context, in, out string) (string, error) {
	dir, err := os.MkdirTemp("", "ocria")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	jsonOut := filepath.Join(dir, "lit.json")
	if msg, err := a.lit(ctx, 10*time.Minute, "parse", in, "--format", "json", "--quiet", "-o", jsonOut); err != nil {
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(string(msg)))
	}
	raw, err := os.ReadFile(jsonOut)
	if err != nil {
		return "", err
	}
	var r litResult
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", fmt.Errorf("lit's answer: %w", err)
	}
	if len(r.Pages) == 0 {
		return "", errors.New("lit found no pages")
	}
	var text strings.Builder
	var pages []textLayerPage
	for _, p := range r.Pages {
		lp := textLayerPage{w: p.Width, h: p.Height}
		for _, it := range p.TextItems {
			if strings.TrimSpace(it.Text) != "" && it.Width > 0 && it.Height > 0 {
				lp.lines = append(lp.lines, textLayerLine{it.Text, it.X, it.Y, it.Width, it.Height})
			}
		}
		pages = append(pages, lp)
		text.WriteString(p.Text)
		text.WriteString("\n\f")
	}
	layer := filepath.Join(dir, "layer.pdf")
	if err := os.WriteFile(layer, textLayerPDF(pages), 0o600); err != nil {
		return "", err
	}
	if _, err := run(ctx, 5*time.Minute, "qpdf", in, "--overlay", layer, "--", out); err != nil {
		return "", fmt.Errorf("laying the text over the pages: %w", err)
	}
	return text.String(), nil
}

type textLayerLine struct {
	text       string
	x, y, w, h float64 // from the page's top left, in points
}

type textLayerPage struct {
	w, h  float64
	lines []textLayerLine
}

// textLayerPDF: pages with only invisible text (render mode 3), each line
// stretched to the width it has on the page, so selecting and searching
// in any PDF viewer hits the right place.
func textLayerPDF(pages []textLayerPage) []byte {
	var objs []string
	add := func(o string) int { objs = append(objs, o); return len(objs) }
	add("<< /Type /Catalog /Pages 2 0 R >>")
	add("")
	font := add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	var kids []string
	for _, p := range pages {
		var c strings.Builder
		c.WriteString("BT 3 Tr\n")
		for _, l := range p.lines {
			size := l.h * 0.85
			natural := textW(l.text, size, false)
			scale := 100.0
			if natural > 0 {
				scale = 100 * l.w / natural
			}
			baseline := p.h - (l.y + l.h*0.8)
			fmt.Fprintf(&c, "/F1 %.2f Tf %.2f Tz 1 0 0 1 %.2f %.2f Tm (%s) Tj\n", size, scale, l.x, baseline, winAnsi(l.text))
		}
		c.WriteString("ET\n")
		content := add(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", c.Len(), c.String()))
		kids = append(kids, fmt.Sprintf("%d 0 R", add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>",
			p.w, p.h, font, content))))
	}
	objs[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(kids))
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// --- the settings page: is it there, download, remove ---

func (a *App) handleOCRiaStatus(w http.ResponseWriter, r *http.Request) {
	bin := litBinary()
	out := map[string]any{"installed": bin != "", "arch_ok": runtime.GOARCH == "amd64", "ready": false}
	if bin != "" {
		if v, err := a.lit(r.Context(), 20*time.Second, "--version"); err == nil {
			out["version"] = strings.TrimSpace(string(v))
		}
		a.ocria.mu.Lock()
		a.ocria.checked = time.Time{} // ask again
		a.ocria.mu.Unlock()
		out["ready"] = a.ocriaReady(r.Context())
	}
	a.ocria.mu.Lock()
	out["pulling"], out["output"], out["error"] = a.ocria.pulling, a.ocria.output, a.ocria.err
	a.ocria.mu.Unlock()
	writeJSON(w, 200, out)
}

// handleOCRiaPull downloads the model (POST) or removes it (DELETE).
func (a *App) handleOCRiaPull(w http.ResponseWriter, r *http.Request) {
	if litBinary() == "" {
		fail(w, 400, "Install LiteParse first (see the README).")
		return
	}
	st := &a.ocria
	if r.Method == http.MethodDelete {
		if out, err := a.lit(r.Context(), time.Minute, "models", "rm", "ocria-nano"); err != nil {
			fail(w, 500, strings.TrimSpace(string(out)))
			return
		}
		st.mu.Lock()
		st.checked, st.output = time.Time{}, ""
		st.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	st.mu.Lock()
	if st.pulling {
		st.mu.Unlock()
		fail(w, 409, "The download is already running.")
		return
	}
	st.pulling, st.err, st.output = true, "", ""
	st.mu.Unlock()
	go func() {
		out, err := a.lit(context.Background(), 30*time.Minute, "models", "pull", "ocria-nano")
		st.mu.Lock()
		st.pulling, st.output, st.checked = false, strings.TrimSpace(string(out)), time.Time{}
		if err != nil {
			st.err = err.Error()
		}
		st.mu.Unlock()
		log.Printf("OCRia-nano download: %v", err)
	}()
	writeJSON(w, 200, map[string]any{"ok": true})
}
