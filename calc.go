package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Sums and counts for "Ask": "Was haben wir 2025 für Strom bezahlt?" The
// model only turns the question into a filter (period, tags, sender,
// words); Shoebox finds every matching document and adds the amounts up
// itself. A model would see only a few documents, and small ones miscount.

var reAggregate = regexp.MustCompile(`(?i)\b(wie ?viel\w*|insgesamt|summe|gesamt\w*|zusammen|total|how (much|many)|wie oft|anzahl|ausgegeben|bezahlt|gezahlt|kosten|kostet|kostete|spent|paid|count)\b`)

const planPrompt = `Turn a question about a household's document archive into a filter, as JSON only.
- aggregate: "sum" when it asks how much was paid/cost/spent in total, "count" when it asks how many/how often, else "none"
- words: the topic words to find the documents by (like "Strom" or "Kfz Versicherung"), "" when tags or sender say it already
- tags: tags from the EXISTING TAGS that the question means, else []
- sender: the company or office the question names (spelled as in KNOWN SENDERS when it is there), else ""
- from, to: the period as YYYY-MM-DD (the document's date), "" when open; "2025" means 2025-01-01 to 2025-12-31, "last year" is the year before today's
Today is %s.
EXISTING TAGS: %s
KNOWN SENDERS: %s
QUESTION: %s`

var planSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"aggregate": map[string]any{"type": "string", "enum": []string{"sum", "count", "none"}},
		"words":     map[string]any{"type": "string"},
		"tags":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"sender":    map[string]any{"type": "string"},
		"from":      map[string]any{"type": "string"},
		"to":        map[string]any{"type": "string"},
	},
	"required":             []string{"aggregate", "words", "tags", "sender", "from", "to"},
	"additionalProperties": false,
}

type calcPlan struct {
	Aggregate string   `json:"aggregate"`
	Words     string   `json:"words"`
	Tags      []string `json:"tags"`
	Sender    string   `json:"sender"`
	From      string   `json:"from"`
	To        string   `json:"to"`
}

type calcItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Sender      string `json:"sender"`
	Date        string `json:"date"`
	AmountCents *int64 `json:"amount_cents"`
	Library     string `json:"library"`
}

type calcResult struct {
	Kind       string     `json:"kind"`        // sum | count
	TotalCents int64      `json:"total_cents"` // the amounts added up
	Count      int        `json:"count"`       // documents found
	WithAmount int        `json:"with_amount"` // … of them with an amount
	Filter     string     `json:"filter"`      // what was looked for, in words
	Items      []calcItem `json:"items"`       // the documents, newest first (at most 100)
}

// calculate: nil when the question isn't about a sum or a count (or the model couldn't plan it).
func (a *App) calculate(ctx context.Context, s AISettings, libs []Library, q string) *calcResult {
	if !reAggregate.MatchString(q) || len(libs) == 0 {
		return nil
	}
	var vocab, senders []string
	for _, l := range libs {
		for _, t := range a.tagNames(l.ID, 80) {
			if !containsFold(vocab, t) {
				vocab = append(vocab, t)
			}
		}
		for _, n := range a.senderNames(l.ID) {
			if !containsFold(senders, n) && len(senders) < 200 {
				senders = append(senders, n)
			}
		}
	}
	prompt := fmt.Sprintf(planPrompt, todayISO(), strings.Join(vocab, ", "), strings.Join(senders, ", "), q)
	ans, err := a.chatJSON(ctx, s, []chatMessage{{Role: "user", Content: prompt}}, 300, planSchema)
	if err != nil {
		return nil
	}
	ans = stripFences(stripThinking(ans))
	if i, j := strings.Index(ans, "{"), strings.LastIndex(ans, "}"); i >= 0 && j > i {
		ans = ans[i : j+1]
	}
	var p calcPlan
	if json.Unmarshal([]byte(ans), &p) != nil || (p.Aggregate != "sum" && p.Aggregate != "count") {
		return nil
	}
	// only what really exists
	var tags []string
	for _, t := range p.Tags {
		for _, v := range vocab {
			if strings.EqualFold(strings.TrimSpace(t), v) && !containsFold(tags, v) {
				tags = append(tags, v)
			}
		}
	}
	p.Tags = tags
	if !validDate(p.From) {
		p.From = ""
	}
	if !validDate(p.To) {
		p.To = ""
	}
	if strings.TrimSpace(p.Words) == "" && len(p.Tags) == 0 && strings.TrimSpace(p.Sender) == "" && p.From == "" && p.To == "" {
		return nil // no filter at all: summing up the whole archive is not what anyone asked
	}
	return a.runCalc(libs, p)
}

// runCalc finds every document the filter fits, in the given libraries.
func (a *App) runCalc(libs []Library, p calcPlan) *calcResult {
	names := map[int64]string{}
	in := make([]any, 0, len(libs))
	for _, l := range libs {
		names[l.ID] = l.Name
		in = append(in, l.ID)
	}
	where := []string{`d.library_id IN (` + strings.TrimSuffix(strings.Repeat("?,", len(in)), ",") + `)`, `d.status <> 'missing'`}
	args := append([]any{}, in...)
	if p.From != "" {
		where, args = append(where, `d.doc_date >= ?`), append(args, p.From)
	}
	if p.To != "" {
		where, args = append(where, `d.doc_date <> '' AND d.doc_date <= ?`), append(args, p.To)
	}
	if len(p.Tags) > 0 {
		where = append(where, `EXISTS (SELECT 1 FROM doc_tags dt JOIN tags t ON t.id = dt.tag_id WHERE dt.doc_id = d.id AND t.name COLLATE NOCASE IN (`+
			strings.TrimSuffix(strings.Repeat("?,", len(p.Tags)), ",")+`))`)
		for _, t := range p.Tags {
			args = append(args, t)
		}
	}
	if s := strings.TrimSpace(p.Sender); s != "" {
		where, args = append(where, `s.name LIKE ?`), append(args, "%"+s+"%")
	}
	from := `docs d LEFT JOIN senders s ON s.id = d.sender_id`
	words := ftsWords(p.Words)
	if words != "" && len(p.Tags) == 0 && strings.TrimSpace(p.Sender) == "" {
		// the topic in what the document is called, not anywhere in its text (a letter that mentions "Strom" once isn't a Stromrechnung)
		from = `docs_fts JOIN docs d ON d.id = docs_fts.rowid LEFT JOIN senders s ON s.id = d.sender_id`
		where, args = append(where, `docs_fts MATCH ?`), append(args, `{title sender tags} : (`+words+`)`)
	}
	rows, err := a.db.Query(`SELECT d.id, d.title, COALESCE(s.name,''), d.doc_date, d.amount_cents, d.library_id FROM `+from+
		` WHERE `+strings.Join(where, " AND ")+` ORDER BY d.doc_date DESC, d.id DESC`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	r := &calcResult{Kind: p.Aggregate, Items: []calcItem{}, Filter: describePlan(p)}
	for rows.Next() {
		var it calcItem
		var amount *int64
		var lib int64
		rows.Scan(&it.ID, &it.Title, &it.Sender, &it.Date, &amount, &lib)
		it.AmountCents, it.Library = amount, names[lib]
		r.Count++
		if amount != nil {
			r.WithAmount++
			r.TotalCents += *amount
		}
		if len(r.Items) < 100 {
			r.Items = append(r.Items, it)
		}
	}
	return r
}

// ftsWords: the words as an FTS query, each with its beginnings ("strom" finds "Stromrechnung"), any of them.
func ftsWords(s string) string {
	var parts []string
	for _, w := range strings.FieldsFunc(s, func(r rune) bool {
		return !(r == '-' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r > 127)
	}) {
		if w = strings.Trim(w, "-"); len([]rune(w)) >= 3 {
			parts = append(parts, `"`+w+`"*`)
		}
	}
	return strings.Join(parts, " OR ")
}

func describePlan(p calcPlan) string {
	var out []string
	if p.Words != "" {
		out = append(out, "“"+p.Words+"”")
	}
	if len(p.Tags) > 0 {
		out = append(out, "tags "+strings.Join(p.Tags, ", "))
	}
	if p.Sender != "" {
		out = append(out, "from "+p.Sender)
	}
	switch {
	case p.From != "" && p.To != "" && p.From[:4] == p.To[:4] && strings.HasSuffix(p.From, "-01-01") && strings.HasSuffix(p.To, "-12-31"):
		out = append(out, p.From[:4])
	case p.From != "" && p.To != "":
		out = append(out, p.From+" to "+p.To)
	case p.From != "":
		out = append(out, "since "+p.From)
	case p.To != "":
		out = append(out, "until "+p.To)
	}
	return strings.Join(out, " · ")
}

// calcText: the figures for the model, which only has to put them into words.
func calcText(r *calcResult) string {
	var b strings.Builder
	euros := func(c int64) string { return fmt.Sprintf("%d.%02d", c/100, abs64(c%100)) }
	if r.Kind == "sum" {
		fmt.Fprintf(&b, "Total %s over %d documents with an amount (%d found in all) for %s.\n", euros(r.TotalCents), r.WithAmount, r.Count, r.Filter)
	} else {
		fmt.Fprintf(&b, "%d documents found for %s.\n", r.Count, r.Filter)
	}
	items := append([]calcItem{}, r.Items...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Date < items[j].Date })
	for i, it := range items {
		if i == 24 {
			fmt.Fprintf(&b, "… and %d more\n", len(items)-24)
			break
		}
		amount := "no amount"
		if it.AmountCents != nil {
			amount = euros(*it.AmountCents)
		}
		fmt.Fprintf(&b, "- %s %q from %s: %s\n", it.Date, it.Title, it.Sender, amount)
	}
	return b.String()
}
