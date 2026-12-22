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
	total, _ := strconv.Atoi(db.Get("search." + ns + ".n"))
	avg, _ := strconv.ParseFloat(db.Get("search."+ns+".avg"), 64)
	if total == 0 || avg == 0 {
		return nil, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(words)), ",")
	args := []any{ns}
	for _, w := range words {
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
		idf[term] = math.Log(1 + (float64(total)-float64(df)+0.5)/(float64(df)+0.5))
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
	for _, w := range words {
		asked[w] = true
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
// (or every word of a one-word query), and come within 60% of the best one.
func Confident(hits []Hit, query string, floor float64) []Hit {
	size := len(unique(Tokens(query)))
	need := 2
	if size < need {
		need = size
	}
	var good []Hit
	for _, h := range hits {
		if h.Score >= floor && len(unique(h.Matched)) >= need {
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
