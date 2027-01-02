package main

import (
	"fmt"
	"math/rand"
	"testing"
)

func billText(month, date, amount, number string) string {
	return fmt.Sprintf(`Stadtwerke Musterstadt
Hauptstraße 1, 12345 Musterstadt, Telefon 0123 456789, www.stadtwerke.example
Anna Beispiel, Gartenweg 3, 12345 Musterstadt
Kundennummer 4711-0815, Vertragskonto 2000-334-556
Rechnungsnummer %s
Datum: %s
Stromrechnung %s
Guten Tag Anna Beispiel,
hiermit erhalten Sie die Abrechnung über Ihren Verbrauch. Ihr Verbrauch liegt im üblichen Rahmen.
Gesamtbetrag %s €
Den Betrag buchen wir in den nächsten Tagen von Ihrem Konto ab.
IBAN DE12 3456 7890 1234 5678 90, Amtsgericht Musterstadt HRB 12345
Mit freundlichen Grüßen, Ihre Stadtwerke`, number, date, month, amount)
}

// reread garbles some letters, like a second scan read a little differently.
func reread(s string, every int) string {
	r := rand.New(rand.NewSource(4))
	out := []rune(s)
	for i, c := range out {
		if c >= 'a' && c <= 'z' && r.Intn(every) == 0 {
			out[i] = 'i'
		}
	}
	return string(out)
}

func TestDuplicates(t *testing.T) {
	a := testApp(t)
	add := func(lib int64, status, text string) int64 {
		t.Helper()
		id, err := a.insertDoc(NewDoc{LibraryID: lib, Status: status, Path: fmt.Sprint(rand.Int(), ".pdf"), Title: "T", Text: text})
		if err != nil {
			t.Fatal(err)
		}
		a.checkDup(id)
		return id
	}
	of := func(id int64) int64 {
		d, err := a.getDoc(id)
		if err != nil {
			t.Fatal(err)
		}
		return d.DuplicateOf
	}
	july := billText("Juli", "24.07.2026", "69,10", "R-2026-07-1881")
	first := add(1, "filed", july)
	for i, other := range []string{
		billText("August", "24.08.2026", "67,70", "R-2026-08-2290"),
		billText("September", "24.09.2026", "69,10", "R-2026-09-3017"), // the same amount
		"Guten Tag", "",
	} {
		if d := of(add(1, "filed", other)); d != 0 {
			t.Errorf("other document %d taken for a duplicate of %d", i, d)
		}
	}
	second := add(1, "inbox", reread(july, 60))
	if of(second) != first {
		t.Fatalf("a second scan isn't recognized: %d", of(second))
	}
	stamped := add(1, "inbox", "EINGANG 02.01.2027 Anna SHA-256 9F3A 77B1 0C2E 41D8\n"+july)
	if of(stamped) == 0 {
		t.Error("a stamped copy isn't recognized")
	}
	elsewhere := add(2, "filed", july) // library 2 is the Home of the first account
	if d := of(elsewhere); d != 0 {
		t.Errorf("a document of another library is named: %d", d)
	}

	// over the API: the other document comes along, the filter finds it, and someone can say no
	do, session := testHTTP(t, a)
	me := session("/api/setup", map[string]string{"code": a.setupCode, "username": "anna", "password": "long-password-1"})
	_, out, _ := do("GET", fmt.Sprintf("/api/docs/%d", second), nil, me, 1)
	if o, _ := out["duplicate"].(map[string]any); o == nil || int64(o["id"].(float64)) != first {
		t.Errorf("the other document: %v", out["duplicate"])
	}
	if _, out, _ = do("GET", "/api/docs?dup=1&status=all", nil, me, 1); out["total"] != 2.0 {
		t.Errorf("filter: %v", out["total"])
	}
	if code, _, _ := do("POST", fmt.Sprintf("/api/docs/%d/not-duplicate", second), nil, me, 1); code != 200 || of(second) != 0 {
		t.Errorf("not a duplicate: %d, still %d", code, of(second))
	}
	a.db.Exec(`UPDATE docs SET dup_checked = 0 WHERE id = ?`, stamped)
	a.checkDups(50)
	if of(second) != 0 {
		t.Error("asked again after someone said no")
	}

	// the first one goes: the copies are compared anew, among themselves
	if code, _, _ := do("DELETE", fmt.Sprintf("/api/docs/%d", first), nil, me, 1); code != 200 {
		t.Fatal(code)
	}
	a.checkDups(50)
	if of(stamped) != second {
		t.Errorf("after deleting the original: %d", of(stamped))
	}

	// moved next to a newer copy: the moved one is the one in question
	if code, o, _ := do("POST", "/api/docs/"+fmt.Sprint(second)+"/move", map[string]any{"library": 2}, me, 1); code != 200 {
		t.Fatal(code, o)
	}
	a.checkDups(50)
	if of(second) != elsewhere || of(elsewhere) != 0 {
		t.Errorf("in the other library: %d, %d", of(second), of(elsewhere))
	}
	if code, o, _ := do("POST", "/api/docs/"+fmt.Sprint(second)+"/move", map[string]any{"library": 1}, me, 2); code != 200 {
		t.Fatal(code, o)
	}
	a.checkDups(50)
	if of(second) != stamped || of(elsewhere) != 0 {
		t.Errorf("after moving back: %d, %d", of(second), of(elsewhere))
	}
}
