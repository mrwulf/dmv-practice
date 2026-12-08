package main

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNevadaBankCitesOfficialSources(t *testing.T) {
	bank := bankOf(t, "nv")
	official := []string{"https://dmv.nv.gov/", "https://www.leg.state.nv.us/"}
	isOfficial := func(url string) bool {
		return slices.ContainsFunc(official, func(p string) bool { return strings.HasPrefix(url, p) })
	}
	quiz := 0
	for _, q := range bank {
		if _, ok := TopicNames[q.Topic]; !ok {
			t.Errorf("%s: unknown topic %q", q.ID, q.Topic)
		}
		if !isOfficial(q.SourceURL) || q.SourceLabel == "" || q.SourceQuote == "" {
			t.Errorf("%s: needs an official source link, label and quote, has %q %q %q", q.ID, q.SourceURL, q.SourceLabel, q.SourceQuote)
		}
		if q.Source == "nv-dmv-quiz" {
			quiz++
			if !isOfficial(q.OriginURL) || q.OriginLabel == "" {
				t.Errorf("%s: quiz question does not cite the quiz", q.ID)
			}
		}
	}
	if quiz != 25 {
		t.Errorf("%d questions from the DMV quiz, want 25", quiz)
	}
}

// "All of the above" and "Both of the above" refer to positions, so those options must not move.
func TestOptionsThatPointAtOthersKeepTheirOrder(t *testing.T) {
	for _, q := range allQuestions(t) {
		if slices.ContainsFunc(q.Options, func(o string) bool { return strings.Contains(strings.ToLower(o), "of the above") }) {
			if !q.FixedOrder {
				t.Errorf("%s: %q has an \"of the above\" option but may be shuffled", q.ID, q.Question)
			}
			for range 20 {
				if got := shuffledCopy(q); !slices.Equal(got.Options, q.Options) || got.Answer != q.Answer {
					t.Fatalf("%s was reordered: %v", q.ID, got.Options)
				}
			}
		}
	}
}

type meView struct {
	State   string      `json:"state"`
	Lengths []int       `json:"lengths"`
	States  []stateBank `json:"states"`
	Active  *activeExam `json:"active_exam"`
}

type examReply struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Total     int    `json:"total"`
	Questions []struct {
		ID string `json:"id"`
	} `json:"questions"`
}

func TestSwitchingState(t *testing.T) {
	c := newAPIClient(t)
	var me meView
	if c.do("GET", "/api/me", nil, &me); me.State != "ca" || len(me.States) != 2 || !slices.Equal(me.Lengths, []int{10, 36}) {
		t.Fatalf("new user: %+v", me)
	}
	var ca examReply
	c.do("POST", "/api/exams", map[string]int{"length": 10}, &ca)

	if code := c.do("PUT", "/api/state", map[string]string{"state": "tx"}, nil); code != http.StatusBadRequest {
		t.Fatalf("unknown state = %d", code)
	}
	if code := c.do("PUT", "/api/state", map[string]string{"state": "nv"}, nil); code != http.StatusNoContent {
		t.Fatalf("switch = %d", code)
	}
	me = meView{}
	if c.do("GET", "/api/me", nil, &me); me.State != "nv" || !slices.Equal(me.Lengths, []int{10, 25}) || me.Active != nil {
		t.Fatalf("after switching: %+v (the California test must not show as in progress)", me)
	}

	if code := c.do("POST", "/api/exams", map[string]int{"length": 36}, nil); code != http.StatusBadRequest {
		t.Fatalf("California length for a Nevada exam = %d", code)
	}
	var nv examReply
	if code := c.do("POST", "/api/exams", map[string]int{"length": 25}, &nv); code != http.StatusCreated || nv.State != "nv" || nv.Total != 25 {
		t.Fatalf("Nevada exam: %d %+v", code, nv)
	}
	for _, q := range nv.Questions {
		if !strings.HasPrefix(q.ID, "nv") {
			t.Fatalf("Nevada exam contains %s", q.ID)
		}
	}
	// Starting a test in one state leaves the other state's unfinished test alone.
	if code := c.do("GET", "/api/exams/"+ca.ID, nil, nil); code != 200 {
		t.Fatalf("California exam after starting a Nevada one = %d", code)
	}

	var one struct {
		State string `json:"state"`
	}
	c.do("GET", "/api/questions/"+ca.Questions[0].ID, nil, &one)
	if one.State != "ca" {
		t.Fatalf("question link state = %q", one.State)
	}
}

func TestStatsAndLeaderboardArePerState(t *testing.T) {
	c := newAPIClient(t)
	ctx := context.Background()
	finish := func(state string, pick func(question) int) {
		t.Helper()
		qs := bankOf(t, state)[:4]
		id, err := c.st.createExam(ctx, "user-1", qs, "", state)
		if err != nil {
			t.Fatal(err)
		}
		for pos, q := range qs {
			if _, err = c.st.answerQuestion(ctx, "user-1", id, pos, pick(q)); err != nil {
				t.Fatal(err)
			}
		}
	}
	finish("ca", rightAnswer)
	finish("nv", wrongAnswer)

	for state, want := range map[string]struct{ avg, mastered, total int }{
		"ca": {100, 4, len(bankOf(t, "ca"))},
		"nv": {0, 0, len(bankOf(t, "nv"))},
	} {
		var stats struct {
			Exams   []examSummary `json:"exams"`
			Mastery masteryView   `json:"mastery"`
		}
		c.do("GET", "/api/stats?state="+state, nil, &stats)
		if len(stats.Exams) != 1 || stats.Mastery.Mastered != want.mastered || stats.Mastery.Total != want.total {
			t.Errorf("%s stats: %d exams, %+v", state, len(stats.Exams), stats.Mastery)
		}
		var board struct {
			State string      `json:"state"`
			Users []boardUser `json:"users"`
		}
		c.do("GET", "/api/leaderboard?state="+state, nil, &board)
		if board.State != state || len(board.Users) != 1 || board.Users[0].AvgPct != want.avg || board.Users[0].Tests != 1 {
			t.Errorf("%s leaderboard: %+v", state, board)
		}
		var detail struct {
			Exams []boardExam `json:"exams"`
		}
		c.do("GET", "/api/leaderboard/"+boardRef("user-1")+"?state="+state, nil, &detail)
		if len(detail.Exams) != 1 {
			t.Errorf("%s leaderboard detail: %+v", state, detail)
		}
	}
	// Looking at another state's board does not change the user's own state.
	var me meView
	if c.do("GET", "/api/me", nil, &me); me.State != "ca" {
		t.Errorf("state changed to %q", me.State)
	}
	if code := c.do("GET", "/api/leaderboard?state=tx", nil, nil); code != http.StatusBadRequest {
		t.Errorf("unknown state board = %d", code)
	}
}

func TestMigrationMarksOldRowsCalifornia(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE users (sub TEXT PRIMARY KEY, name TEXT NOT NULL, created_at INTEGER NOT NULL)`,
		`CREATE TABLE exams (id TEXT PRIMARY KEY, sub TEXT NOT NULL, created_at INTEGER NOT NULL, finished_at INTEGER, deleted_at INTEGER, topic TEXT NOT NULL DEFAULT '', total INTEGER NOT NULL, correct INTEGER NOT NULL DEFAULT 0, questions TEXT NOT NULL)`,
		`INSERT INTO users VALUES ('u','U',1)`,
		`INSERT INTO exams VALUES ('e1','u',1,2,NULL,'',1,1,'[]')`,
	} {
		if _, err = old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()
	st, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if exams, _, err := st.stats(ctx, "u", "ca"); err != nil || len(exams) != 1 {
		t.Fatalf("old exam under California: %v %+v", err, exams)
	}
	if exams, _, err := st.stats(ctx, "u", "nv"); err != nil || len(exams) != 0 {
		t.Fatalf("old exam under Nevada: %v %+v", err, exams)
	}
	tok, err := st.createSession(ctx, "u", "U", "", sessionTTL)
	if err != nil {
		t.Fatal(err)
	}
	if u, err := st.sessionUser(ctx, tok); err != nil || u.State != "ca" {
		t.Fatalf("old user: %v %+v", err, u)
	}
}

func TestDefaultDBPathKeepsTheFormerDatabase(t *testing.T) {
	dir := t.TempDir()
	current, former := filepath.Join(dir, "dmv-practice.db"), filepath.Join(dir, "ca-dmv.db")
	if got := defaultDBPath(dir); got != current {
		t.Fatalf("empty directory: %s", got)
	}
	if err := os.WriteFile(former, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultDBPath(dir); got != former {
		t.Fatalf("only the former database exists: %s", got)
	}
	if err := os.WriteFile(current, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultDBPath(dir); got != current {
		t.Fatalf("both exist: %s", got)
	}
}
