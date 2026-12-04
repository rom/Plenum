package app

// Crash tests for durable answer receipts.
//
// The test binary starts itself again as a real Plenum server (a child
// process, see crashChild), drives it over HTTP like phones do, and kills
// it with SIGKILL at chosen points between receiving an answer, writing it
// to the database and sending the receipt. Failpoints (internal/failpoint)
// hold the child at those points; the test arms them over a test-only
// endpoint that exists only in the child's own wrapper, never in the
// server. After each crash it checks the database directly, restarts the
// child on the same database and retries every unconfirmed answer with its
// original key, as the phone's queue does.
//
// They run on SQLite, and on PostgreSQL when PLENUM_TEST_POSTGRES_DSN is
// set (in a schema of their own, so other tests are not disturbed).

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/failpoint"
)

const (
	crashChildEnv  = "PLENUM_CRASH_CHILD"
	crashConfigEnv = "PLENUM_CRASH_CONFIG"
	crashAdmin     = "crash@example.com"
	crashPassword  = "a crash test passphrase"
)

func TestMain(m *testing.M) {
	if os.Getenv(crashChildEnv) != "" {
		os.Exit(crashChild())
	}
	os.Exit(m.Run())
}

// crashChild runs a server for the crash tests. It prints "LISTEN <addr>"
// once it serves and "HIT <failpoint>" when an armed failpoint is reached;
// an armed failpoint then blocks its goroutine until the process is killed.
func crashChild() int {
	cfg, err := config.Load(os.Getenv(crashConfigEnv))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	ctx := context.Background()
	rt, err := Build(ctx, cfg, "crash", os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := bootstrap(ctx, cfg, rt.Store, false, rt.Log, io.Discard); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	// Background work as in serve (grade passback, purges, scheduler).
	go rt.Server.RunMaintenance(ctx)
	var out sync.Mutex
	say := func(s string) {
		out.Lock()
		fmt.Fprintln(os.Stdout, s)
		out.Unlock()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /__crash/arm", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("fp")
		var once sync.Once
		failpoint.Enable(name, func() {
			once.Do(func() { say("HIT " + name) })
			select {} // hold here until SIGKILL
		})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/", rt.Server)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	say("LISTEN " + ln.Addr().String())
	_ = (&http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}).Serve(ln)
	return 0
}

// ---- the child process ----

type crashChildProc struct {
	cmd  *exec.Cmd
	url  string
	hits chan string
	errb *bytes.Buffer
}

// startCrashChild starts a child; owner kills it when owner's test ends
// (a child started in one case lives on into the next).
func startCrashChild(t, owner *testing.T, cfgPath string) *crashChildProc {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), crashChildEnv+"=1", crashConfigEnv+"="+cfgPath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	c := &crashChildProc{cmd: cmd, hits: make(chan string, 16), errb: &bytes.Buffer{}}
	cmd.Stderr = &lockedWriter{w: c.errb}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	owner.Cleanup(c.kill)
	addr := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "LISTEN "):
				addr <- strings.TrimPrefix(line, "LISTEN ")
			case strings.HasPrefix(line, "HIT "):
				c.hits <- strings.TrimPrefix(line, "HIT ")
			}
		}
	}()
	select {
	case a := <-addr:
		c.url = "http://" + a
	case <-time.After(60 * time.Second):
		t.Fatalf("child did not start: %s", c.errb.String())
	}
	waitHealthy(t, c.url)
	return c
}

// kill ends the child with SIGKILL: no shutdown code runs.
func (c *crashChildProc) kill() {
	if c.cmd.ProcessState != nil {
		return
	}
	_ = c.cmd.Process.Signal(syscall.SIGKILL)
	_ = c.cmd.Wait()
}

func (c *crashChildProc) arm(t *testing.T, fp string) {
	t.Helper()
	res, err := http.Post(c.url+"/__crash/arm?fp="+url.QueryEscape(fp), "text/plain", nil)
	if err != nil || res.StatusCode != http.StatusNoContent {
		t.Fatalf("arm %s: %v", fp, err)
	}
	res.Body.Close()
}

func (c *crashChildProc) waitHit(t *testing.T, fp string) {
	t.Helper()
	select {
	case h := <-c.hits:
		if h != fp {
			t.Fatalf("hit %s, want %s", h, fp)
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("failpoint %s not reached", fp)
	}
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// ---- backends ----

type crashBackend struct {
	name   string
	driver string // database/sql driver name
	dsn    string // for the child's config
	open   string // for the test's own connection
}

func crashBackends(t *testing.T) []crashBackend {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "crash.db")
	out := []crashBackend{{name: "sqlite", driver: "sqlite", dsn: "file:" + dbPath, open: "file:" + dbPath + "?_pragma=busy_timeout(10000)"}}
	if dsn := os.Getenv("PLENUM_TEST_POSTGRES_DSN"); dsn != "" {
		schema := "crash_" + randHex(6)
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE SCHEMA ` + schema); err != nil {
			t.Fatalf("postgres: %v", err)
		}
		t.Cleanup(func() {
			db.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
			db.Close()
		})
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		scoped := dsn + sep + "search_path=" + schema
		out = append(out, crashBackend{name: "postgres", driver: "pgx", dsn: scoped, open: scoped})
	}
	return out
}

func crashConfig(t *testing.T, b crashBackend, durability string) string {
	t.Helper()
	dir := t.TempDir()
	driver := b.name
	cfg := fmt.Sprintf(`server:
  listen: 127.0.0.1:0
  public_url: http://127.0.0.1
database:
  driver: %s
  dsn: %q
auth:
  cookie_secure: false
  bootstrap_admin:
    email: %s
    password: %q
live:
  durability: %s
  persist_interval: 100ms
  commit_timeout: 1s
rate_limit:
  enabled: false
hardening:
  data_dir: %s
  landlock: "off"
  seccomp: "off"
  drop_capabilities: false
logging:
  level: error
`, driver, b.dsn, crashAdmin, crashPassword, durability, filepath.Join(dir, "data"))
	path := filepath.Join(dir, "plenum.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- driving the server like phones ----

type crashAnswer struct {
	token, pid string
	key        string
	slide      string
	body       []byte
}

type crashReceipt struct {
	status     int
	durability string
	saved      bool
	err        error
}

var crashHTTP = &http.Client{Timeout: 10 * time.Second}

func sendAnswer(base, code string, a crashAnswer) crashReceipt {
	req, _ := http.NewRequest(http.MethodPost, base+"/api/v1/live/"+code+"/respond", bytes.NewReader(a.body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Participant", a.token)
	req.Header.Set("Idempotency-Key", a.key)
	res, err := crashHTTP.Do(req)
	if err != nil {
		return crashReceipt{err: err}
	}
	defer res.Body.Close()
	var rc struct {
		Durability string `json:"durability"`
		Saved      bool   `json:"saved"`
	}
	_ = json.NewDecoder(res.Body).Decode(&rc)
	return crashReceipt{status: res.StatusCode, durability: rc.Durability, saved: rc.Saved}
}

type crashPresenter struct {
	base   string
	client *http.Client
	csrf   string
}

func (p *crashPresenter) do(t *testing.T, method, path string, body any, out any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, p.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if p.csrf != "" {
		req.Header.Set("X-CSRF-Token", p.csrf)
	}
	res, err := p.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatal(err)
		}
	}
}

// setupCrashSession creates a running self-paced presentation (all slides
// answerable at once) with a choice, a word-cloud and an open-text slide,
// and joins n participants. It returns the join code, the presentation id
// and the participants' tokens and ids.
func setupCrashSession(t *testing.T, base string, n int) (code, presID string, tokens, pids []string) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	p := &crashPresenter{base: base, client: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
	p.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": crashAdmin, "password": crashPassword}, nil)
	var me struct {
		CSRF string `json:"csrf"`
	}
	p.do(t, http.MethodGet, "/api/v1/auth/me", nil, &me)
	p.csrf = me.CSRF
	var pres map[string]any
	p.do(t, http.MethodPost, "/api/v1/presentations", map[string]string{"title": "crash"}, &pres)
	opt := func(id string) map[string]string { return map[string]string{"id": id, "label": strings.ToUpper(id)} }
	pres["slides"] = []map[string]any{
		{"id": "mc", "type": "multiple_choice", "title": "MC", "options": []any{opt("a"), opt("b"), opt("c")}},
		{"id": "wc", "type": "word_cloud", "title": "WC", "max_entries": 10},
		{"id": "ot", "type": "open_text", "title": "OT", "max_entries": 10},
	}
	settings := pres["settings"].(map[string]any)
	settings["pace"] = "audience"
	presID = pres["id"].(string)
	p.do(t, http.MethodPut, "/api/v1/presentations/"+presID, pres, &pres)
	code = pres["code"].(string)
	p.do(t, http.MethodPost, "/api/v1/presentations/"+presID+"/live", map[string]string{"action": "start"}, nil)
	for i := 0; i < n; i++ {
		var j struct {
			Token       string `json:"token"`
			Participant string `json:"participant"`
		}
		b, _ := json.Marshal(map[string]string{"code": code})
		res, err := http.Post(base+"/api/v1/join", "application/json", bytes.NewReader(b))
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("join: %v %v", err, res)
		}
		json.NewDecoder(res.Body).Decode(&j)
		res.Body.Close()
		tokens = append(tokens, j.Token)
		pids = append(pids, j.Participant)
	}
	// The presenter state (started) is saved every persist_interval.
	time.Sleep(400 * time.Millisecond)
	return code, presID, tokens, pids
}

// answersFor builds each participant's answers: one choice, then words and
// texts, each with its own idempotency key.
func answersFor(tokens, pids []string, words, texts int) [][]crashAnswer {
	out := make([][]crashAnswer, len(tokens))
	for i := range tokens {
		mk := func(slide string, ans any) crashAnswer {
			b, _ := json.Marshal(map[string]any{"slide_id": slide, "answer": ans})
			return crashAnswer{token: tokens[i], pid: pids[i], key: "k" + randHex(12), slide: slide, body: b}
		}
		list := []crashAnswer{mk("mc", map[string]any{"choices": []string{string(rune('a' + i%3))}})}
		for w := 0; w < words; w++ {
			list = append(list, mk("wc", map[string]any{"words": []string{fmt.Sprintf("word%dx%d", i, w)}}))
		}
		for x := 0; x < texts; x++ {
			list = append(list, mk("ot", map[string]any{"text": fmt.Sprintf("text %d from %d", x, i)}))
		}
		out[i] = list
	}
	return out
}

// ledger records what each answer's receipts said, like the phone's queue.
type ledger struct {
	mu      sync.Mutex
	all     map[string]crashAnswer
	saved   map[string]bool // got a "saved" receipt
	sent    map[string]bool // got any 2xx receipt
	fastBad []string        // fast-mode receipts that claimed "saved"
}

func newLedger() *ledger {
	return &ledger{all: map[string]crashAnswer{}, saved: map[string]bool{}, sent: map[string]bool{}}
}

func (l *ledger) send(base, code string, a crashAnswer) crashReceipt {
	l.mu.Lock()
	l.all[a.key] = a
	l.mu.Unlock()
	rc := sendAnswer(base, code, a)
	l.mu.Lock()
	defer l.mu.Unlock()
	if rc.err == nil && rc.status/100 == 2 {
		l.sent[a.key] = true
		if rc.saved {
			l.saved[a.key] = true
			if rc.durability != "durable" {
				l.fastBad = append(l.fastBad, a.key)
			}
		}
	}
	return rc
}

// sendAll sends each participant's answers in order (one at a time per
// participant, as the queue does), participants in parallel.
func (l *ledger) sendAll(base, code string, per [][]crashAnswer) {
	var wg sync.WaitGroup
	for _, list := range per {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, a := range list {
				l.send(base, code, a)
			}
		}()
	}
	wg.Wait()
}

// retryUnsaved resends every answer without a "saved" receipt with its
// original key until it is saved, as the queue does after a reconnect.
func (l *ledger) retryUnsaved(t *testing.T, base, code string) {
	t.Helper()
	l.mu.Lock()
	var todo []crashAnswer
	for k, a := range l.all {
		if !l.saved[k] {
			todo = append(todo, a)
		}
	}
	l.mu.Unlock()
	for _, a := range todo {
		for try := 0; ; try++ {
			rc := l.send(base, code, a)
			if rc.err == nil && rc.status == 200 && rc.saved {
				break
			}
			if try > 20 {
				t.Fatalf("retry of %s never saved: %+v", a.key, rc)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// ---- checking the database ----

type dbView struct {
	keys    map[string]bool // stored answer keys
	choices map[string]int  // participant -> responses rows (choice slide)
	entries map[string]int  // participant -> text entries (word cloud + open text)
}

// keysOf lists the answer keys of a set of per-participant answers.
func keysOf(per [][]crashAnswer) []string {
	var keys []string
	for _, list := range per {
		for _, a := range list {
			keys = append(keys, a.key)
		}
	}
	return keys
}

// waitStored waits until every key is in the database. A fast-mode receipt
// comes before the write, and the write interval can take longer than
// usual on a slow runner (fsync on macOS), so a fixed sleep is not enough.
func waitStored(t *testing.T, b crashBackend, presID string, keys []string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		v := readDB(t, b, presID)
		missing := 0
		for _, k := range keys {
			if !v.keys[k] {
				missing++
			}
		}
		if missing == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d answers still not stored after 20 s", missing, len(keys))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func readDB(t *testing.T, b crashBackend, presID string) dbView {
	t.Helper()
	db, err := sql.Open(b.driver, b.open)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ph := func(q string) string {
		if b.driver == "pgx" {
			return strings.ReplaceAll(q, "?", "$1")
		}
		return q
	}
	v := dbView{keys: map[string]bool{}, choices: map[string]int{}, entries: map[string]int{}}
	scan := func(q string, fn func(*sql.Rows)) {
		rows, err := db.Query(ph(q), presID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			fn(rows)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	scan(`SELECT idem_key FROM answer_keys WHERE presentation_id=?`, func(r *sql.Rows) {
		var k string
		r.Scan(&k)
		v.keys[k] = true
	})
	scan(`SELECT participant_id FROM responses WHERE presentation_id=?`, func(r *sql.Rows) {
		var p string
		r.Scan(&p)
		v.choices[p]++
	})
	scan(`SELECT participant_id FROM text_entries WHERE presentation_id=?`, func(r *sql.Rows) {
		var p string
		r.Scan(&p)
		v.entries[p]++
	})
	return v
}

// checkSavedStored asserts (a): every answer with a "saved" receipt is in
// the database.
func checkSavedStored(t *testing.T, l *ledger, v dbView) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	for k := range l.saved {
		if !v.keys[k] {
			t.Errorf("answer %s got a saved receipt but is not in the database", k)
		}
	}
}

// checkExactlyOnce asserts (b): after the retries every answer is stored
// exactly once (one choice row per participant, one entry per text key).
func checkExactlyOnce(t *testing.T, l *ledger, v dbView) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	wantEntries := map[string]int{}
	wantChoice := map[string]bool{}
	for k, a := range l.all {
		if !v.keys[k] {
			t.Errorf("answer %s missing after retries", k)
		}
		if a.slide == "mc" {
			wantChoice[a.pid] = true
		} else {
			wantEntries[a.pid]++
		}
	}
	if len(v.keys) != len(l.all) {
		t.Errorf("stored keys %d, sent answers %d", len(v.keys), len(l.all))
	}
	for p := range wantChoice {
		if v.choices[p] != 1 {
			t.Errorf("participant %s: %d choice rows, want 1", p, v.choices[p])
		}
	}
	for p, n := range wantEntries {
		if v.entries[p] != n {
			t.Errorf("participant %s: %d entries, want %d (duplicates or losses)", p, v.entries[p], n)
		}
	}
}

// ---- the tests ----

func TestCrash_DurableReceipts(t *testing.T) {
	if testing.Short() {
		t.Skip("starts and kills server processes")
	}
	for _, b := range crashBackends(t) {
		t.Run(b.name, func(t *testing.T) {
			cfgPath := crashConfig(t, b, "durable")
			// Each case crashes the server at one point; the next case
			// runs on the restarted server with the same database.
			cases := []struct {
				name string
				fp   string // "" = kill at a random moment under load
				// held: how many of the answers held at the failpoint are
				// in the database after the crash ("none", "some", "all").
				held string
			}{
				{"before-commit", failpoint.WriterBeforeApply, "none"},
				{"after-commit-before-release", failpoint.WriterAfterApply, "some"},
				{"after-commit-before-receipt", failpoint.ReceiptBeforeWrite, "all"},
				{"random-under-load", "", ""},
			}
			owner := t
			c := startCrashChild(t, owner, cfgPath)
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					code, presID, tokens, pids := setupCrashSession(t, c.url, 6)
					per := answersFor(tokens, pids, 3, 2)
					l := newLedger()
					// Phase 1: a normal round; every receipt says saved.
					first := make([][]crashAnswer, len(per))
					hold := make([][]crashAnswer, len(per))
					later := make([][]crashAnswer, len(per))
					for i := range per {
						first[i], hold[i], later[i] = per[i][:3], per[i][3:4], per[i][4:]
					}
					l.sendAll(c.url, code, first)
					if len(l.saved) != len(l.all) {
						t.Fatalf("normal round: %d of %d saved", len(l.saved), len(l.all))
					}
					if tc.fp != "" {
						// Phase 2: hold the server at the failpoint with one
						// answer per participant in flight, then kill it.
						c.arm(t, tc.fp)
						done := make(chan struct{})
						go func() {
							l.sendAll(c.url, code, hold)
							close(done)
						}()
						c.waitHit(t, tc.fp)
						time.Sleep(1500 * time.Millisecond) // past commit_timeout
						c.kill()
						<-done
					} else {
						rest := make([][]crashAnswer, len(per))
						for i := range per {
							rest[i] = per[i][3:]
						}
						later = nil
						done := make(chan struct{})
						go func() {
							l.sendAll(c.url, code, rest)
							close(done)
						}()
						time.Sleep(time.Duration(50+time.Now().UnixNano()%200) * time.Millisecond)
						c.kill()
						<-done
					}
					v := readDB(t, b, presID)
					checkSavedStored(t, l, v) // (a)
					if tc.fp != "" {
						in := 0
						for _, list := range hold {
							for _, a := range list {
								if l.saved[a.key] {
									t.Errorf("answer %s held at %s got a saved receipt", a.key, tc.fp)
								}
								if v.keys[a.key] {
									in++
								}
							}
						}
						switch {
						case tc.held == "none" && in != 0,
							tc.held == "some" && in == 0,
							tc.held == "all" && in != len(hold):
							t.Errorf("%d of %d held answers in the database, want %s", in, len(hold), tc.held)
						}
					}
					// Restart on the same database; phones retry, then go on.
					c = startCrashChild(t, owner, cfgPath)
					l.retryUnsaved(t, c.url, code)
					l.sendAll(c.url, code, later)
					// Retrying answers that are already saved changes nothing.
					l.mu.Lock()
					var again []crashAnswer
					for _, a := range l.all {
						again = append(again, a)
					}
					l.mu.Unlock()
					for _, a := range again {
						if rc := l.send(c.url, code, a); rc.status != 200 || !rc.saved {
							t.Fatalf("retry of a saved answer: %+v", rc)
						}
					}
					checkExactlyOnce(t, l, readDB(t, b, presID)) // (b)
				})
			}
			c.kill()
		})
	}
}

func TestCommitDelay_Mapping(t *testing.T) {
	if commitDelay(0) >= 0 || commitDelay(20*time.Millisecond) != 20*time.Millisecond {
		t.Fatal("a configured 0 means commit at once")
	}
}

func TestCrash_FastModeNeverClaimsSaved(t *testing.T) {
	if testing.Short() {
		t.Skip("starts and kills server processes")
	}
	for _, b := range crashBackends(t) {
		t.Run(b.name, func(t *testing.T) {
			cfgPath := crashConfig(t, b, "fast")
			c := startCrashChild(t, t, cfgPath)
			code, presID, tokens, pids := setupCrashSession(t, c.url, 6)
			per := answersFor(tokens, pids, 3, 2)
			l := newLedger()
			first := make([][]crashAnswer, len(per))
			rest := make([][]crashAnswer, len(per))
			for i := range per {
				first[i], rest[i] = per[i][:3], per[i][3:]
			}
			l.sendAll(c.url, code, first)
			waitStored(t, b, presID, keysOf(first)) // fast receipts do not wait for the writer
			c.arm(t, failpoint.WriterBeforeApply)
			l.sendAll(c.url, code, rest) // fast receipts do not wait for the writer
			c.waitHit(t, failpoint.WriterBeforeApply)
			c.kill()
			l.mu.Lock()
			if len(l.saved) != 0 || len(l.fastBad) != 0 {
				t.Fatalf("fast mode reported %d answers as saved", len(l.saved))
			}
			if len(l.sent) != len(l.all) {
				t.Fatalf("fast mode: %d of %d accepted", len(l.sent), len(l.all))
			}
			l.mu.Unlock()
			v := readDB(t, b, presID)
			// Loss is bounded: everything sent before the last write interval
			// is stored; only answers of the batch in flight can be lost.
			lost, lostLate := 0, 0
			late := map[string]bool{}
			for _, list := range rest {
				for _, a := range list {
					late[a.key] = true
				}
			}
			for k := range l.all {
				if !v.keys[k] {
					lost++
					if late[k] {
						lostLate++
					}
				}
			}
			if lost == 0 || lost != lostLate {
				t.Fatalf("lost %d answers, %d of them from the last write interval", lost, lostLate)
			}
			t.Logf("fast mode: %d of %d answers lost in the crash, all from the last write interval", lost, len(l.all))
			// After a restart the phones resend; nothing counts twice.
			c = startCrashChild(t, t, cfgPath)
			l.mu.Lock()
			all := make([]crashAnswer, 0, len(l.all))
			for _, a := range l.all {
				all = append(all, a)
			}
			l.mu.Unlock()
			for _, a := range all {
				if rc := l.send(c.url, code, a); rc.status != 200 || rc.saved || rc.durability != "fast" {
					t.Fatalf("fast retry: %+v", rc)
				}
			}
			// Fast receipts come before the write: wait until the resent
			// answers are stored, so the kill below cannot cut that write.
			waitStored(t, b, presID, keysOf([][]crashAnswer{all}))
			c.kill()
			checkExactlyOnce(t, l, readDB(t, b, presID))
		})
	}
}
