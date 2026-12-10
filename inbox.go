package main

import (
	"database/sql"
	"html/template"
	"log"
	"net/http"
)

const reviewWindow = `WITH recent AS (SELECT run,attempt FROM (SELECT run,attempt FROM run_attempts UNION SELECT run,attempt FROM lane_jobs UNION SELECT run,attempt FROM junit_artifacts) ids ORDER BY run DESC,attempt DESC LIMIT 100) `

type recoveryItem struct {
	Name, Suite, Lane, Invocation      string
	Count, Run, At, Earlier, EarlierAt int64
}
type reportGap struct {
	Name         string
	Run, At, Job int64
}

var reviewPage = template.Must(template.New("review").Funcs(template.FuncMap{"repository": repository}).Parse(layout + `<nav><a href="/">All runs</a></nav><h1>Maintainer inbox</h1><p>Read-only observations from the 100 newest recorded attempts, by run and attempt number. Each section lists up to 25 items, newest evidence first.</p><nav><a href="#recoveries">Repeated recoveries</a> · <a href="#gaps">Failed jobs without a report</a></nav><section id="recoveries"><h2>Repeated recoveries</h2><p>The same named test passed after a recorded retry in at least two distinct runs with matching suite, lane and invocation. Tested revisions and configuration equivalence are unverified. Investigate first.</p>{{range .Recoveries}}<article><h3>{{.Name}}</h3><p>{{.Suite}} · {{.Lane}} · {{.Invocation}}</p><p>Recovered in {{.Count}} distinct runs. Latest examples: <a href="/runs/{{.Run}}/{{.At}}/junit/">{{.Run}} / {{.At}}</a> and <a href="/runs/{{.Earlier}}/{{.EarlierAt}}/junit/">{{.Earlier}} / {{.EarlierAt}}</a>. <a href="/runs/{{.Run}}/{{.At}}/history?name={{.Name}}&amp;suite={{.Suite}}&amp;lane={{.Lane}}&amp;invocation={{.Invocation}}">Compare test history</a></p></article>{{else}}<p>No repeated recoveries observed in this window.</p>{{end}}</section><section id="gaps"><h2>Failed jobs without a report</h2><p>These jobs failed on attempts with no imported JUnit artifacts and no job-specific report. This is a job outcome, not a named test failure. Attempts with partial artifacts are excluded because artifacts cannot reliably be matched to jobs.</p>{{range .Gaps}}<article><h3>{{.Name}}</h3><p><a href="https://github.com/{{repository}}/actions/runs/{{.Run}}/job/{{.Job}}">GitHub job {{.Job}}</a> · <a href="/runs/{{.Run}}/{{.At}}">Run {{.Run}} / attempt {{.At}}</a></p></article>{{else}}<p>No qualifying failed jobs observed in this window.</p>{{end}}</section></main>`))

func maintainerInbox(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var data struct {
			Recoveries []recoveryItem
			Gaps       []reportGap
		}
		fail := func(err error) { log.Print(err); http.Error(w, "review evidence unavailable", 500) }
		rows, err := db.QueryContext(r.Context(), reviewWindow+`, per_run AS (SELECT t->>'name' AS name,s->>'suite' AS suite,lane,s->>'invocation' AS invocation,run,max(attempt) AS at FROM recent JOIN junit_artifacts USING(run,attempt) CROSS JOIN LATERAL jsonb_array_elements(suites) s CROSS JOIN LATERAL jsonb_array_elements(s->'tests') t WHERE t->>'final'='passed' AND jsonb_array_length(t->'retryMarkers')>0 AND t->>'name'<>'' AND s->>'suite'<>'' AND s->>'invocation'<>'' AND lane<>'' GROUP BY 1,2,3,4,5), grouped AS (SELECT name,suite,lane,invocation,count(*) AS n,array_agg(run ORDER BY run DESC) AS runs,array_agg(at ORDER BY run DESC) AS ats FROM per_run GROUP BY 1,2,3,4 HAVING count(*)>=2) SELECT name,suite,lane,invocation,n,runs[1],ats[1],runs[2],ats[2] FROM grouped ORDER BY runs[1] DESC,ats[1] DESC,name,suite,lane,invocation LIMIT 25`)
		if err != nil {
			fail(err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var i recoveryItem
			if err := rows.Scan(&i.Name, &i.Suite, &i.Lane, &i.Invocation, &i.Count, &i.Run, &i.At, &i.Earlier, &i.EarlierAt); err != nil {
				fail(err)
				return
			}
			data.Recoveries = append(data.Recoveries, i)
		}
		if err := rows.Err(); err != nil {
			fail(err)
			return
		}
		gaps, err := db.QueryContext(r.Context(), reviewWindow+`SELECT j.name,j.run,j.attempt,j.job FROM recent JOIN lane_jobs j USING(run,attempt) WHERE j.conclusion='failure' AND NOT EXISTS (SELECT 1 FROM junit_artifacts a WHERE (a.run,a.attempt)=(j.run,j.attempt)) AND NOT EXISTS (SELECT 1 FROM job_reports p WHERE (p.run,p.attempt,p.job)=(j.run,j.attempt,j.job)) ORDER BY j.run DESC,j.attempt DESC,j.job LIMIT 25`)
		if err != nil {
			fail(err)
			return
		}
		defer gaps.Close()
		for gaps.Next() {
			var g reportGap
			if err := gaps.Scan(&g.Name, &g.Run, &g.At, &g.Job); err != nil {
				fail(err)
				return
			}
			data.Gaps = append(data.Gaps, g)
		}
		if err := gaps.Err(); err != nil {
			fail(err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := reviewPage.Execute(w, data); err != nil {
			log.Print(err)
		}
	}
}
