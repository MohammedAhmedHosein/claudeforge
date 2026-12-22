package catalog

import (
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

// Doc is one searchable skill.
type Doc struct {
	ID, Description, Category, Kind string
}

// Hit is a search result.
type Hit struct {
	Score       float64
	Matched     []string
	NameMatch   bool // every distinctive word of the skill's name is in the query
	ID          string
	Description string
	Kind        string // "native", "library" or "restricted"
}

// BuildIndex replaces the index of namespace ns (for example "native" or "catalog:v22.9.0").
// The scoring is BM25 with k1=1.2 and b=0.75; words in the name count three times.
func BuildIndex(db *store.DB, ns string, docs []Doc) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"search_docs", "search_terms"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE ns = ?", ns); err != nil {
			return err
		}
	}
	insertDoc, err := tx.Prepare(`INSERT INTO search_docs (ns, n, id, description, kind, len) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	insertTerm, err := tx.Prepare(`INSERT INTO search_terms (ns, term, n, tf) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	total := 0
	for n, d := range docs {
		name := strings.NewReplacer("-", " ", "/", " ", "_", " ").Replace(d.ID)
		desc := d.Description
		if len(desc) > 600 {
			desc = desc[:600]
		}
		counts := map[string]int{}
		for _, t := range Tokens(name) {
			counts[t] += 3
		}
		for _, t := range append(Tokens(desc), Tokens(d.Category)...) {
			counts[t]++
		}
		length := 0
		for _, c := range counts {
			length += c
		}
		if length == 0 {
			length = 1
		}
		total += length
		short := d.Description
		if len(short) > 180 {
			short = short[:180]
		}
		if _, err := insertDoc.Exec(ns, n, d.ID, short, d.Kind, length); err != nil {
			return err
		}
		for term, tf := range counts {
			if _, err := insertTerm.Exec(ns, term, n, tf); err != nil {
				return err
			}
		}
	}
	avg := 1.0
	if len(docs) > 0 {
		avg = float64(total) / float64(len(docs))
	}
	for key, value := range map[string]string{"search." + ns + ".n": strconv.Itoa(len(docs)), "search." + ns + ".avg": strconv.FormatFloat(avg, 'f', 4, 64)} {
		if _, err := tx.Exec(`INSERT INTO kv (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Search ranks namespace ns for query. Restricted skills are left out unless asked for.
func Search(db *store.DB, ns, query string, limit int, withRestricted bool) ([]Hit, error) {
	words := unique(Tokens(query))
	if len(words) == 0 {
		return nil, nil
	}
	// Other forms of the query's words (harden/hardening, migrate/migration) count at a lower weight.
	weight := map[string]float64{}
	for _, w := range words {
		weight[w] = 1
	}
	for _, w := range words {
		for _, v := range variants(w) {
			if _, ok := weight[v]; !ok {
				weight[v] = 0.6
			}
		}
	}
	terms := make([]string, 0, len(weight))
	for t := range weight {
		terms = append(terms, t)
	}
	sort.Strings(terms)
	total, _ := strconv.Atoi(db.Get("search." + ns + ".n"))
	avg, _ := strconv.ParseFloat(db.Get("search."+ns+".avg"), 64)
	if total == 0 || avg == 0 {
		return nil, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(terms)), ",")
	args := []any{ns}
	for _, w := range terms {
		args = append(args, w)
	}
	rows, err := db.Query(`SELECT term, COUNT(*) FROM search_terms WHERE ns = ? AND term IN (`+placeholders+`) GROUP BY term`, args...)
	if err != nil {
		return nil, err
	}
	idf := map[string]float64{}
	for rows.Next() {
		var term string
		var df int
		rows.Scan(&term, &df)
		idf[term] = math.Log(1+(float64(total)-float64(df)+0.5)/(float64(df)+0.5)) * weight[term]
	}
	rows.Close()
	if len(idf) == 0 {
		return nil, nil
	}
	values := make([]string, 0, len(idf))
	qargs := []any{}
	for term, weight := range idf {
		values = append(values, "(?, ?)")
		qargs = append(qargs, term, weight)
	}
	qargs = append(qargs, avg, ns, limit*8+20) // CROSS JOIN keeps SQLite from scanning every term (31 ms -> 0.1 ms)
	result, err := db.Query(`WITH q(term, idf) AS (VALUES `+strings.Join(values, ",")+`)
		SELECT d.id, d.description, d.kind, SUM(q.idf * t.tf * 2.2 / (t.tf + 1.2 * (0.25 + 0.75 * d.len / ?))) AS score, group_concat(t.term, ' ')
		FROM q CROSS JOIN search_terms t ON t.ns = ? AND t.term = q.term JOIN search_docs d ON d.ns = t.ns AND d.n = t.n
		GROUP BY d.n ORDER BY score DESC LIMIT ?`, qargs...)
	if err != nil {
		return nil, err
	}
	defer result.Close()
	asked := map[string]bool{}
	for t := range weight {
		asked[t] = true
	}
	var hits []Hit
	for result.Next() {
		var h Hit
		var matched sql.NullString
		if err := result.Scan(&h.ID, &h.Description, &h.Kind, &h.Score, &matched); err != nil {
			return nil, err
		}
		h.Matched = strings.Fields(matched.String)
		last := h.ID[strings.LastIndex(h.ID, "/")+1:]
		h.Score *= nameBonus(&h, last, asked)
		for _, t := range Tokens(strings.ReplaceAll(last, "-", " ")) {
			if tech[t] && !asked[t] {
				h.Score *= 0.5
				break
			}
		}
		if h.Kind == "restricted" && !withRestricted {
			continue
		}
		hits = append(hits, h)
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, result.Err()
}

// Confident keeps hits that score at least floor, share at least two words with the query
// (or every word of a one-word query), and come within 60% of the best one. A skill whose
// distinctive name the query spells out (mongodb, electron, godot migration) needs only one
// shared word and 70% of the floor.
func Confident(hits []Hit, query string, floor float64) []Hit {
	size := len(unique(Tokens(query)))
	need := 2
	if size < need {
		need = size
	}
	var good []Hit
	for _, h := range hits {
		if (h.Score >= floor && len(unique(h.Matched)) >= need) || (h.NameMatch && h.Score >= floor*0.7) {
			good = append(good, h)
		}
	}
	if len(good) == 0 {
		return nil
	}
	var out []Hit
	for _, h := range good {
		if h.Score >= good[0].Score*0.6 {
			out = append(out, h)
		}
	}
	return out
}

func unique(words []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range words {
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// String is a compact one-line form of a hit.
func (h Hit) String() string { return fmt.Sprintf("%-10s %5.1f  %s", h.Kind, h.Score, h.ID) }

// genericName are name words that say little about a skill's subject.
var genericName = toSet(`pro expert skill pattern best practice development developer dev template advanced guide master
automation workflow tool helper kit basic fundamental essential setup builder generator manager management engineer engineering
specialist assistant core starter agent ai complete ultimate modern community official cli`)

// everyday are technology names that are also ordinary English words; as a skill's whole name
// they are no stronger a signal than any other word.
var everyday = toSet(`go next swift spring rust unity cursor slack notion effect remix neon expo fp canva`)

// nameBonus rewards a skill whose name the query spells out: 1.6x when every distinctive word of
// the name is in the query, up to 1.4x for some of them.
func nameBonus(h *Hit, name string, asked map[string]bool) float64 {
	var distinctive, covered int
	only := ""
	for _, t := range unique(Tokens(strings.NewReplacer("-", " ", "_", " ").Replace(name))) {
		if genericName[t] {
			continue
		}
		distinctive++
		only = t
		if asked[t] {
			covered++
		}
	}
	switch {
	case distinctive == 0 || covered == 0:
		return 1
	case covered == distinctive && (distinctive > 1 || (tech[only] && !everyday[only])):
		// a multi-word name (godot 4 migration) or a technology's name (mongodb) is a strong signal
		h.NameMatch = true
		return 1.6
	case covered == distinctive:
		// a one-word name may be an ordinary word (go, post, speed, commit): a smaller lift and no
		// relaxed threshold, so "go ahead and implement it" does not summon a skill called go
		return 1.25
	}
	return 1 + 0.4*float64(covered)/float64(distinctive)
}

// variants are other forms of a word as skill names and descriptions write them.
func variants(w string) []string {
	var out []string
	add := func(v string) {
		if len(v) > 2 && v != w {
			out = append(out, v)
		}
	}
	switch {
	case len(w) > 5 && strings.HasSuffix(w, "ing"):
		stem := w[:len(w)-3]
		add(stem)
		add(stem + "e")
		if n := len(stem); n > 2 && stem[n-1] == stem[n-2] {
			add(stem[:n-1])
		}
	case len(w) > 4 && strings.HasSuffix(w, "ed"):
		add(w[:len(w)-2])
		add(w[:len(w)-1])
	case len(w) > 6 && strings.HasSuffix(w, "ation"):
		add(w[:len(w)-5] + "ate")
		add(w[:len(w)-5] + "e")
	case len(w) > 4 && strings.HasSuffix(w, "ate"):
		add(w[:len(w)-1] + "ion")
	case len(w) > 4 && strings.HasSuffix(w, "ize"):
		add(w[:len(w)-1] + "ation")
	}
	if !strings.HasSuffix(w, "ing") && !strings.HasSuffix(w, "ed") && len(w) > 3 {
		if strings.HasSuffix(w, "e") {
			add(w[:len(w)-1] + "ing")
		} else {
			add(w + "ing")
		}
	}
	return out
}
