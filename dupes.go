package main

import (
	"context"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Possible duplicates: the same letter scanned twice, or scanned and also
// downloaded. The files differ, so their hashes say nothing; the words and
// numbers on them are nearly the same. Bills of one sender look alike too,
// but have another date, amount and number, so those have to agree. It is a
// hint only: the document waits in Review like any other.
//
// docs.dup_of: the document it resembles, 0 none, -1 "not a duplicate" (someone said so)
// docs.dup_checked: 1 done, 0 to compare with older documents, -1 with all (after a move)

const (
	dupWords      = 0.8  // share of the words both have
	dupNumbers    = 0.75 // … and of the numbers, when date or amount agree
	dupOnlyNumber = 0.92 // … when neither was found on both
	dupMinWords   = 15   // less text than this says too little
)

var reNumber = regexp.MustCompile(`\d(?:[\d.,/:\-]*\d)?`)

type fingerprint struct {
	words, numbers   map[string]int
	nWords, nNumbers int
	date             string
	dates            map[string]bool
	amount           int64
	amounts          map[int64]bool
}

func fingerprintOf(text string) fingerprint {
	text = firstChars(text, 20000)
	f := fingerprint{words: map[string]int{}, numbers: map[string]int{}, dates: map[string]bool{}, amounts: map[int64]bool{}}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if w = foldWord(w); len([]rune(w)) >= 3 {
			f.words[w]++
			f.nWords++
		}
	}
	for _, n := range reNumber.FindAllString(text, -1) {
		n = strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, n)
		if len(n) >= 3 {
			f.numbers[n]++
			f.nNumbers++
		}
	}
	nowT := time.Now()
	f.date = findDate(text, nowT)
	for _, h := range dateHits(text, nowT) {
		f.dates[h.t.Format("2006-01-02")] = true
	}
	if a := findAmount(text); a != nil {
		f.amount = *a
	}
	for _, m := range reAmountIdx(text) {
		if c := amountCents(m.value); c > 0 {
			f.amounts[c] = true
		}
	}
	return f
}

// shared says how much two bags of words have in common, 0 to 1 (Dice).
func shared(a, b map[string]int, na, nb int) float64 {
	if na+nb == 0 {
		return 1
	}
	both := 0
	for w, n := range a {
		both += min(n, b[w])
	}
	return 2 * float64(both) / float64(na+nb)
}

// sameLetter compares two documents; the score is the share of common words.
func sameLetter(a, b fingerprint) (float64, bool) {
	if a.nWords < dupMinWords || b.nWords < dupMinWords {
		return 0, false
	}
	need := dupOnlyNumber
	// One of them may carry a stamp with a date of its own, so it is enough
	// when the date of either one is somewhere on the other.
	if a.date != "" && b.date != "" {
		if !b.dates[a.date] && !a.dates[b.date] {
			return 0, false
		}
		need = dupNumbers
	}
	if a.amount != 0 && b.amount != 0 {
		if !b.amounts[a.amount] && !a.amounts[b.amount] {
			return 0, false
		}
		need = dupNumbers
	}
	if shared(a.numbers, b.numbers, a.nNumbers, b.nNumbers) < need {
		return 0, false
	}
	s := shared(a.words, b.words, a.nWords, b.nWords)
	return s, s >= dupWords
}

// dupCandidates: the documents that share this one's rarest words and numbers.
func (a *App) dupCandidates(d *Doc, text string, all bool) []int64 {
	type term struct {
		w  string
		df int
	}
	seen := map[string]bool{}
	var terms []term
	for _, w := range strings.FieldsFunc(firstChars(text, 20000), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		w = foldWord(w)
		if len([]rune(w)) < 3 || seen[w] || stopWords[w] {
			continue
		}
		if seen[w] = true; len(seen) > 400 {
			break
		}
		var df int
		a.db.QueryRow(`SELECT doc FROM docs_vocab WHERE term = ?`, w).Scan(&df)
		if df >= 2 { // its own entry counts too
			terms = append(terms, term{w, df})
		}
	}
	if len(terms) < 3 {
		return nil
	}
	sort.SliceStable(terms, func(i, j int) bool { return terms[i].df < terms[j].df })
	var q []string
	for _, t := range terms[:min(len(terms), 24)] {
		q = append(q, `"`+t.w+`"`)
	}
	rows, err := a.db.Query(`SELECT d.id FROM docs_fts JOIN docs d ON d.id = docs_fts.rowid
		WHERE docs_fts MATCH ? AND d.library_id = ? AND d.status <> 'missing' AND d.id <> ? AND d.dup_of <> ? AND (d.id < ? OR ?)
		ORDER BY bm25(docs_fts) LIMIT 10`, "body : ("+strings.Join(q, " OR ")+")", d.LibraryID, d.ID, d.ID, d.ID, all)
	if err != nil {
		log.Printf("duplicates: %v", err)
		return nil
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

// checkDup looks for a document this one repeats and notes it.
func (a *App) checkDup(id int64) {
	d, err := a.getDoc(id)
	if err != nil {
		return
	}
	var state int
	a.db.QueryRow(`SELECT dup_checked FROM docs WHERE id = ?`, id).Scan(&state)
	if state == 1 {
		return
	}
	text := a.docText(id)
	mine := fingerprintOf(text)
	var best int64
	var bestScore float64
	if mine.nWords >= dupMinWords {
		for _, c := range a.dupCandidates(d, text, state < 0) {
			if s, ok := sameLetter(mine, fingerprintOf(a.docText(c))); ok && s > bestScore {
				best, bestScore = c, s
			}
		}
	}
	// a library change or another check in the meantime wins
	a.db.Exec(`UPDATE docs SET dup_of = ?, dup_checked = 1 WHERE id = ? AND dup_checked = ? AND library_id = ?`, best, id, state, d.LibraryID)
}

// forgetDup: the document is gone from where it was; what pointed at it is compared again.
func forgetDup(tx execer, id int64) {
	tx.Exec(`UPDATE docs SET dup_of = 0, dup_checked = 0 WHERE dup_of = ?`, id)
}

// dupLoop compares the documents not looked at yet: the whole archive after
// an update, and what comes in by folder or import.
func (a *App) dupLoop(ctx context.Context) {
	wait := 3 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		began := time.Now()
		if wait = 10 * time.Second; a.checkDups(5) > 0 {
			wait = max(50*time.Millisecond, 2*time.Since(began)) // more waiting, but a small server has other work too
		}
	}
}

func (a *App) checkDups(n int) int {
	rows, err := a.db.Query(`SELECT id FROM docs WHERE dup_checked <> 1 AND status <> 'missing' ORDER BY id LIMIT ?`, n)
	if err != nil {
		return 0
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		a.checkDup(id)
	}
	return len(ids)
}

// handleNotDuplicate: someone compared them, they are two documents.
func (a *App) handleNotDuplicate(w http.ResponseWriter, r *http.Request) {
	d, ok := a.loadDoc(w, r, true)
	if !ok {
		return
	}
	a.db.Exec(`UPDATE docs SET dup_of = -1, dup_checked = 1 WHERE id = ?`, d.ID)
	writeJSON(w, 200, map[string]any{"ok": true})
}
