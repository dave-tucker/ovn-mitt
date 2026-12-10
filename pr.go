package main

import (
	"context"
	"database/sql"
	"html/template"
	"log"
	"net/http"
)

var prPage = template.Must(template.New("pr").Funcs(template.FuncMap{"repository": repository}).Parse(layout + `<nav><a href="/">All runs</a></nav><h1>PR #{{.PR}}</h1><p><a href="https://github.com/{{repository}}/pull/{{.PR}}">Open pull request on GitHub</a></p><h2>Recorded attempts</h2><p>Up to 100 attempts explicitly linked to this PR, newest run first. A later pass does not erase an earlier failure or establish that the same revision was tested.</p><table><tr><th>Workflow attempt</th><th>CI outcome</th><th>Tracked jobs</th><th>Test evidence</th></tr>{{range .Attempts}}<tr><td><a href="/runs/{{.Run}}/{{.Attempt}}">Run {{.Run}} · attempt {{.Attempt}}</a></td><td>{{.CI}}</td><td>{{.Failures}} failed / {{.Jobs}} observed</td><td>{{.Results}}</td></tr>{{end}}</table></main>`))

func prView(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := positiveID(r.PathValue("pr"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		vs, err := queryAttempts(r.Context(), db, attemptQuery+" WHERE m.pr=$1", id)
		if err != nil {
			log.Print(err)
			http.Error(w, "results unavailable", 500)
			return
		}
		if len(vs) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := prPage.Execute(w, struct {
			PR       int64
			Attempts []attemptView
		}{vs[0].PR, vs}); err != nil {
			log.Print(err)
		}
	}
}

type testFinding struct {
	Name, Lane, Invocation, Suite, Outcome string
	Artifact                               int64
}

func attemptFindings(ctx context.Context, db *sql.DB, run int64, at int) ([]testFinding, error) {
	rows, err := db.QueryContext(ctx, `SELECT t->>'name',lane,s->>'invocation',coalesce(s->>'suite',''), CASE WHEN t->>'final'='failed' THEN 'Failed' ELSE 'Recovered' END,artifact FROM junit_artifacts CROSS JOIN LATERAL jsonb_array_elements(suites) s CROSS JOIN LATERAL jsonb_array_elements(s->'tests') t WHERE run=$1 AND attempt=$2 AND (t->>'final'='failed' OR (t->>'final'='passed' AND jsonb_array_length(t->'retryMarkers')>0)) ORDER BY (t->>'final'='failed') DESC,artifact,s->>'invocation',t->>'name' LIMIT 20`, run, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []testFinding
	for rows.Next() {
		var f testFinding
		if err := rows.Scan(&f.Name, &f.Lane, &f.Invocation, &f.Suite, &f.Outcome, &f.Artifact); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
