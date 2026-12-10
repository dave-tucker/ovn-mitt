package main

import (
	"database/sql"
	"html/template"
	"log"
	"net/http"
)

type laneArtifact struct {
	Run, At, Artifact        int64
	Index, SuiteTime, Result string
	Suites                   int
}

type laneTile struct{ Label, Result string }

const laneStatus = `CASE WHEN bool_or(t->>'final'='failed') THEN 'Failed'
 WHEN count(t)=0 THEN 'No test results'
 WHEN NOT bool_and(coalesce(t->>'final','')='passed') THEN 'Unknown'
 WHEN bool_or(jsonb_array_length(t->'retryMarkers')>0) THEN 'Recovered' ELSE 'Passed' END`

var laneOverviewPage = template.Must(template.New("overview").Parse(layout + `<nav><a href="/">All runs</a></nav><h1>Lane overview</h1><p>Window: <a href="?hours=24">24 hours</a> · <a href="?hours=48">48 hours</a></p><p>Pass rate over the last {{.Hours}} hours by recorded CI update time, using the latest reported attempt per lane per run in that window. Red = 0%, yellow = 50%, green = 100%. Recovered tests count as passes. Unknown outcomes are excluded; gray means no known outcomes.</p>{{if .Tiles}}` + laneMapStyle + `<div class="lanemap">{{range .Tiles}}<a {{if .Known}}style="background-color:hsl({{.Hue}}, 75%, 76%)"{{end}} href="/runs/{{.Run}}/{{.At}}/lanes?lane={{.Label}}#reports"><strong>{{if .Known}}{{printf "%.0f" .Percent}}% passed ({{.Passed}} / {{.Known}}){{else}}No known outcomes{{end}}</strong>{{.Label}}<br><small>Latest: {{.Run}} / {{.At}}</small></a>{{end}}</div>{{else}}<p>No lane reports in the last {{.Hours}} hours.</p>{{end}}</main>`))

func laneOverview(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hours := 48
		switch r.URL.Query().Get("hours") {
		case "", "48":
		case "24":
			hours = 24
		default:
			http.Error(w, "Choose a 24 or 48 hour window", 400)
			return
		}
		rows, err := db.QueryContext(r.Context(), `WITH latest AS (SELECT DISTINCT ON (lane,run) lane,run,attempt,changed FROM junit_artifacts JOIN run_attempts USING(run,attempt) WHERE changed >= now() - $1::int * interval '1 hour' AND changed <= now() ORDER BY lane,run,attempt DESC),
 ranked AS (SELECT *,row_number() OVER (PARTITION BY lane ORDER BY changed DESC,run DESC) AS n FROM latest),
 summary AS (SELECT lane,run,attempt,n,`+laneStatus+` AS result FROM ranked JOIN junit_artifacts USING(lane,run,attempt)
 LEFT JOIN LATERAL jsonb_array_elements(suites) s ON true LEFT JOIN LATERAL jsonb_array_elements(s->'tests') t ON true
 GROUP BY lane,run,attempt,n),
 rates AS (SELECT lane,max(run) FILTER (WHERE n=1) AS run,max(attempt) FILTER (WHERE n=1) AS at,
 count(*) FILTER (WHERE result IN ('Passed','Recovered')) AS passed,
 count(*) FILTER (WHERE result IN ('Passed','Recovered','Failed')) AS known FROM summary GROUP BY lane)
 SELECT lane,run,at,passed,known FROM rates ORDER BY passed::numeric/nullif(known,0),lane`, hours)
		if err != nil {
			log.Print(err)
			http.Error(w, "lane evidence unavailable", 500)
			return
		}
		defer rows.Close()
		type tile struct {
			laneTile
			Run, At            int64
			Passed, Known, Hue int
			Percent            float64
		}
		var tiles []tile
		for rows.Next() {
			var v tile
			if err := rows.Scan(&v.Label, &v.Run, &v.At, &v.Passed, &v.Known); err != nil {
				http.Error(w, "lane evidence unavailable", 500)
				return
			}
			if v.Known > 0 {
				v.Percent = 100 * float64(v.Passed) / float64(v.Known)
				v.Hue = 120 * v.Passed / v.Known
			}
			tiles = append(tiles, v)
		}
		if rows.Err() != nil {
			http.Error(w, "lane evidence unavailable", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := laneOverviewPage.Execute(w, struct {
			Hours int
			Tiles []tile
		}{hours, tiles}); err != nil {
			log.Print(err)
		}
	}
}

const laneMapStyle = `<style>.lanemap{display:grid;grid-template-columns:repeat(auto-fit,minmax(12rem,1fr));gap:.4rem;margin:1rem 0}.lanemap a{padding:.45rem .65rem;background:#e4e7ec;color:#19212a;border-radius:.3rem;text-decoration:none;font-size:.85rem;overflow-wrap:anywhere}.lanemap a:hover,.lanemap a:focus-visible{text-decoration:underline}.lanemap strong{display:block}.lanemap [data-state=Failed]{background:#ffd6d2}.lanemap [data-state=Recovered]{background:#ffe7ad}.lanemap [data-state=Passed]{background:#d4efd8}</style>`

var lanePage = template.Must(template.New("lanes").Parse(layout + `<nav><a href="/runs/{{.Run}}/{{.At}}">← Run {{.Run}} / attempt {{.At}}</a> · <a href="/lanes">All lanes</a></nav><h1>Lane explorer</h1><h2>Reported lanes on this attempt</h2>{{if .Labels}}` + laneMapStyle + `<p>One tile per reported lane on this attempt. Red: failed test. Amber: passed after a recorded retry. Green: reported tests passed. Gray: insufficient test evidence. Lanes without artifacts are not shown.</p><div class="lanemap">{{range .Labels}}<a href="?lane={{.Label}}#reports" data-state="{{.Result}}"><strong>{{.Result}}</strong>{{.Label}}</a>{{end}}</div><form method="get"><label for="lane">Lane</label> <select id="lane" name="lane" required><option value="">Choose a lane</option>{{range .Labels}}<option value="{{.Label}}"{{if eq .Label $.Selected}} selected{{end}}>{{.Label}}</option>{{end}}</select> <button type="submit">Show reports</button></form>{{else}}<p>No JUnit lane reports observed. Job conclusions alone are not test outcomes.</p>{{end}}{{if .Selected}}<h2 id="reports">{{.Selected}}</h2><p>Reports for this exact artifact lane label, up to 100, with the selected attempt first. Matching labels do not establish identical configuration or tested revision. Matrix indices are local to an attempt.</p><table><tr><th>Run / attempt</th><th>Reported tests</th><th>Artifact</th><th>Matrix index</th><th>Suite records</th><th>Summed suite seconds</th></tr>{{range .Rows}}<tr><td><a href="/runs/{{.Run}}/{{.At}}">{{.Run}} / {{.At}}</a></td><td><strong>{{.Result}}</strong></td><td><a href="/runs/{{.Run}}/{{.At}}/junit/">{{.Artifact}}</a></td><td>{{.Index}}</td><td>{{.Suites}}</td><td>{{.SuiteTime}}</td></tr>{{end}}</table><p>Failed means at least one named test ended in failure. Passed means all recorded named test outcomes were passes, including passes after a retry. This is not the job conclusion.</p><p>Suite durations are not job wall time. A dash means timing is missing.</p>{{end}}<p><a href="/runs/{{.Run}}/{{.At}}">Inspect tracked jobs on the selected attempt</a>. Reports are not mapped to jobs by matrix index.</p></main>`))

func laneExplorer(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, e := positiveID(r.PathValue("run"))
		at, f := positiveID(r.PathValue("attempt"))
		if e != nil || f != nil {
			http.NotFound(w, r)
			return
		}
		fail := func(err error) { log.Print(err); http.Error(w, "lane evidence unavailable", 500) }
		vs, err := attempts(r.Context(), db, run, int(at))
		if err != nil {
			fail(err)
			return
		}
		if len(vs) == 0 {
			http.NotFound(w, r)
			return
		}
		rows, err := db.QueryContext(r.Context(), `SELECT lane, `+laneStatus+` AS result
 FROM junit_artifacts LEFT JOIN LATERAL jsonb_array_elements(suites) s ON true
 LEFT JOIN LATERAL jsonb_array_elements(s->'tests') t ON true
 WHERE run=$1 AND attempt=$2 GROUP BY lane ORDER BY CASE WHEN bool_or(t->>'final'='failed') THEN 0 WHEN bool_or(jsonb_array_length(t->'retryMarkers')>0) THEN 1 ELSE 2 END,lane`, run, at)
		if err != nil {
			fail(err)
			return
		}
		defer rows.Close()
		var labels []laneTile
		sel := r.URL.Query().Get("lane")
		found := false
		for rows.Next() {
			var label laneTile
			if err := rows.Scan(&label.Label, &label.Result); err != nil {
				fail(err)
				return
			}
			labels = append(labels, label)
			if label.Label == sel {
				found = true
			}
		}
		if err := rows.Err(); err != nil {
			fail(err)
			return
		}
		var artifacts []laneArtifact
		if sel != "" {
			if !found {
				http.NotFound(w, r)
				return
			}
			rs, err := db.QueryContext(r.Context(), `WITH recent AS (SELECT run,attempt,artifact,matrix_index,suites FROM junit_artifacts WHERE lane=$1 ORDER BY (run=$2 AND attempt=$3) DESC,run DESC,attempt DESC,artifact LIMIT 100) SELECT run,attempt,artifact,coalesce(matrix_index::text,'—'),jsonb_array_length(suites),coalesce((SELECT CASE WHEN count(*)=count(s->>'seconds') THEN round(sum((s->>'seconds')::numeric),1)::text END FROM jsonb_array_elements(suites) s),'—'),
 (SELECT CASE WHEN bool_or(t->>'final' = 'failed') THEN 'Failed'
              WHEN count(*) = 0 THEN 'No test results'
              WHEN bool_and(coalesce(t->>'final', '') = 'passed') THEN 'Passed'
              ELSE 'Unknown' END
  FROM jsonb_array_elements(suites) s CROSS JOIN LATERAL jsonb_array_elements(s->'tests') t)
 FROM recent ORDER BY (run=$2 AND attempt=$3) DESC,run DESC,attempt DESC,artifact`, sel, run, at)
			if err != nil {
				fail(err)
				return
			}
			defer rs.Close()
			for rs.Next() {
				var a laneArtifact
				if err := rs.Scan(&a.Run, &a.At, &a.Artifact, &a.Index, &a.Suites, &a.SuiteTime, &a.Result); err != nil {
					fail(err)
					return
				}
				artifacts = append(artifacts, a)
			}
			if err := rs.Err(); err != nil {
				fail(err)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := lanePage.Execute(w, struct {
			Run, At  int64
			Labels   []laneTile
			Selected string
			Rows     []laneArtifact
		}{run, at, labels, sel, artifacts}); err != nil {
			log.Print(err)
		}
	}
}
