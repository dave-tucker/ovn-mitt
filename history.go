package main

import (
	"database/sql"
	"html/template"
	"log"
	"net/http"
)

var historyPage = template.Must(template.New("history").Parse(layout + `<nav><a href="/runs/{{.Run}}/{{.Attempt}}">← Selected attempt {{.Run}} / {{.Attempt}}</a></nav><h1>Test history</h1><h2>{{.Name}}</h2><p>Suite: {{.Suite}} · Lane: {{.Lane}} · Invocation: {{.Invocation}}</p><p>Showing up to 100 matching executions from the 100 newest recorded attempts with reports for this lane. Matches require the exact test name, suite, lane label, and invocation. Tested revisions and configuration equivalence are unverified; these are observations, not a failure rate.</p>{{if .Rows}}<table><tr><th>Run / attempt</th><th>Trigger</th><th>Result</th><th>Seconds</th><th>Artifact</th></tr>{{range .Rows}}<tr><td><a href="/runs/{{.Run}}/{{.At}}">{{.Run}} / {{.At}}</a></td><td>{{.Event}}</td><td>{{.Outcome}}</td><td>{{.Seconds}}</td><td><a href="/runs/{{.Run}}/{{.At}}/junit/">{{.Artifact}}</a></td></tr>{{end}}</table>{{else}}<p>No matching executions in this window.</p>{{end}}</main>`))

type historyRow struct {
	Run, At, Artifact       int64
	Event, Outcome, Seconds string
}

func testHistory(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, e := positiveID(r.PathValue("run"))
		at, f := positiveID(r.PathValue("attempt"))
		if e != nil || f != nil {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		name, suite, lane, inv := q.Get("name"), q.Get("suite"), q.Get("lane"), q.Get("invocation")
		if name == "" || suite == "" || lane == "" || inv == "" {
			http.Error(w, "Exact test, suite, lane and invocation required", 400)
			return
		}
		rows, err := db.QueryContext(r.Context(), `WITH recent AS MATERIALIZED (SELECT DISTINCT run,attempt FROM junit_artifacts WHERE lane=$1 ORDER BY run DESC,attempt DESC LIMIT 100)
 SELECT a.run,a.attempt,a.artifact,coalesce(nullif(m.event,''),'Unknown'),CASE WHEN t->>'final'='failed' THEN 'Failed' WHEN t->>'final'='passed' AND jsonb_array_length(t->'retryMarkers')>0 THEN 'Recovered' WHEN t->>'final'='passed' THEN 'Passed' ELSE coalesce(t->>'final','Unknown') END,coalesce(t->>'seconds','—') FROM recent w JOIN junit_artifacts a USING(run,attempt) LEFT JOIN run_attempts m USING(run,attempt) CROSS JOIN LATERAL jsonb_array_elements(a.suites) s CROSS JOIN LATERAL jsonb_array_elements(s->'tests') t WHERE a.lane=$1 AND s->>'invocation'=$2 AND s->>'suite'=$3 AND t->>'name'=$4 ORDER BY a.run DESC,a.attempt DESC,a.artifact LIMIT 100`, lane, inv, suite, name)
		if err != nil {
			log.Print(err)
			http.Error(w, "history unavailable", 500)
			return
		}
		defer rows.Close()
		var results []historyRow
		for rows.Next() {
			var h historyRow
			if err := rows.Scan(&h.Run, &h.At, &h.Artifact, &h.Event, &h.Outcome, &h.Seconds); err != nil {
				http.Error(w, "history unavailable", 500)
				return
			}
			results = append(results, h)
		}
		if rows.Err() != nil {
			http.Error(w, "history unavailable", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := historyPage.Execute(w, struct {
			Run, Attempt                  int64
			Name, Suite, Lane, Invocation string
			Rows                          []historyRow
		}{run, at, name, suite, lane, inv, results}); err != nil {
			log.Print(err)
		}
	}
}
