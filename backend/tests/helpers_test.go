// Package tests runs the real application against real MongoDB and Redis.
// Each test uses its own database and key prefix, so they run in parallel.
package tests

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	goredis "github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"livepoll/backend/app"
	"livepoll/backend/config"
	"livepoll/backend/models"
	"livepoll/backend/repository"
	"livepoll/backend/services"
)

const origin = "http://app.test"

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type world struct {
	t   *testing.T
	cfg config.Config
	db  *mongo.Database
	rdb *goredis.Client // Always connected directly, even when the app is not.
}

func newWorld(t *testing.T) *world {
	t.Helper()
	if testing.Short() {
		t.Skip("needs MongoDB and Redis")
	}
	t.Parallel()
	name := "livepoll_test_" + strings.ToLower(rand.Text()[:12])
	cfg := config.Config{
		Env: "production", MongoURI: env("TEST_MONGODB_URI", "mongodb://127.0.0.1:27017"), MongoDatabase: name,
		RedisURL: env("TEST_REDIS_URL", "redis://127.0.0.1:6379/0"), RedisPrefix: name,
		JWTSecret: []byte(rand.Text() + rand.Text()), JWTTTL: time.Hour, VoterSecret: []byte(rand.Text() + rand.Text()),
		AllowedOrigins: []string{origin}, TrustedPlatformHeader: "X-Test-IP",
		VoteLimitPerMinute: 100_000, AuthLimitPerMinute: 1000,
	}
	db, err := repository.Connect(t.Context(), cfg.MongoURI, name)
	if err != nil {
		t.Fatalf("MongoDB is required for these tests: %v", err)
	}
	opts, err := goredis.ParseURL(cfg.RedisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := goredis.NewClient(opts)
	if err := rdb.Ping(t.Context()).Err(); err != nil {
		t.Fatalf("Redis is required for these tests: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for iter := rdb.Scan(ctx, 0, name+":*", 1000).Iterator(); iter.Next(ctx); {
			rdb.Del(ctx, iter.Val())
		}
		_ = db.Drop(ctx)
		_ = db.Client().Disconnect(ctx)
		_ = rdb.Close()
	})
	return &world{t: t, cfg: cfg, db: db, rdb: rdb}
}

type server struct {
	*httptest.Server
	t *testing.T
}

// start runs one server instance. Calling it twice simulates two machines.
func (w *world) start() *server {
	w.t.Helper()
	a, err := app.New(w.t.Context(), w.cfg)
	if err != nil {
		w.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.Run(ctx); close(done) }()
	s := &server{Server: httptest.NewServer(a.Handler), t: w.t}
	w.t.Cleanup(func() { cancel(); <-done; s.Close(); _ = a.Close() })
	return s
}

type headers map[string]string

// call sends a request and returns the status and raw body. It is safe to use
// from many goroutines.
func (s *server) call(method, path string, h headers, body any) (int, []byte) {
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, s.URL+path, reader)
	if err != nil {
		s.t.Error(err)
		return 0, nil
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Error(err)
		return 0, nil
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, raw
}

func (s *server) mustCall(want int, method, path string, h headers, body, out any) {
	s.t.Helper()
	status, raw := s.call(method, path, h, body)
	if status != want {
		s.t.Fatalf("%s %s = %d, want %d: %s", method, path, status, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			s.t.Fatal(err)
		}
	}
}

func (s *server) expectError(want int, code, method, path string, h headers, body any) models.ErrorBody {
	s.t.Helper()
	var res models.ErrorResponse
	s.mustCall(want, method, path, h, body, &res)
	if res.Error.Code != code {
		s.t.Fatalf("%s %s code = %q, want %q", method, path, res.Error.Code, code)
	}
	return res.Error
}

func (s *server) signup(email string) headers {
	s.t.Helper()
	var session struct{ Token string }
	s.mustCall(201, "POST", "/api/v1/auth/signup", nil,
		services.SignupInput{Name: "Test User", Email: email, Password: "correct horse"}, &session)
	return headers{"Authorization": "Bearer " + session.Token}
}

func (s *server) voter() headers {
	s.t.Helper()
	var res struct{ VoterToken string }
	s.mustCall(201, "POST", "/api/v1/public/voters", nil, nil, &res)
	return headers{"X-Voter-Token": res.VoterToken}
}

func pollInput(options ...string) services.PollInput {
	in := services.PollInput{Question: "Which language should we use?"}
	for _, text := range options {
		in.Options = append(in.Options, services.OptionInput{Text: text})
	}
	return in
}

func (s *server) createPoll(auth headers, in services.PollInput) models.PollView {
	s.t.Helper()
	var created services.PollWithResults
	s.mustCall(201, "POST", "/api/v1/polls", auth, in, &created)
	return created.Poll
}

func votePath(p models.PollView) string { return "/api/v1/public/polls/" + p.Slug + "/votes" }

func choose(optionIDs ...string) services.VoteInput { return services.VoteInput{OptionIDs: optionIDs} }

func (s *server) results(p models.PollView) models.Results {
	s.t.Helper()
	var ballot services.Ballot
	s.mustCall(200, "GET", "/api/v1/public/polls/"+p.Slug, nil, nil, &ballot)
	return ballot.Results
}

func (w *world) storedVotes(p models.PollView) int64 {
	w.t.Helper()
	id, _ := bson.ObjectIDFromHex(p.ID)
	n, err := w.db.Collection("votes").CountDocuments(context.Background(), bson.M{"pollId": id})
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) tallyKey(p models.PollView) string {
	return w.cfg.RedisPrefix + ":poll:" + p.ID + ":tally"
}

// watcher is a browser stand-in that remembers the latest event of each type.
type watcher struct {
	t      *testing.T
	conn   *gws.Conn
	mu     sync.Mutex
	latest map[models.EventType]models.Event
	totals []int64
}

func (s *server) watch(p models.PollView) *watcher { s.t.Helper(); return s.connect(p, "") }

func (s *server) connect(p models.PollView, query string) *watcher {
	s.t.Helper()
	url := "ws" + strings.TrimPrefix(s.URL, "http") + "/ws/polls/" + p.Slug + query
	conn, _, err := gws.DefaultDialer.Dial(url, http.Header{"Origin": {origin}})
	if err != nil {
		s.t.Fatal(err)
	}
	w := &watcher{t: s.t, conn: conn, latest: map[models.EventType]models.Event{}}
	s.t.Cleanup(func() { _ = conn.Close() })
	go func() {
		for {
			var e models.Event
			if conn.ReadJSON(&e) != nil {
				return
			}
			w.mu.Lock()
			w.latest[e.Type] = e
			if e.Type == models.EventResults {
				w.totals = append(w.totals, e.Results.TotalVotes)
			}
			w.mu.Unlock()
		}
	}()
	w.waitFor("first snapshot", func(l map[models.EventType]models.Event) bool {
		return l[models.EventResults].Results != nil && l[models.EventPoll].Poll != nil
	})
	return w
}

func (w *watcher) waitFor(what string, ok func(map[models.EventType]models.Event) bool) {
	w.t.Helper()
	eventually(w.t, what, func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return ok(w.latest)
	})
}

func (w *watcher) waitForTotal(n int64) {
	w.t.Helper()
	w.waitFor("live total", func(l map[models.EventType]models.Event) bool {
		return l[models.EventResults].Results.TotalVotes == n
	})
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// parallel runs fn n times on a limited number of goroutines.
func parallel(n int, fn func(i int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 50)
	for i := range n {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			fn(i)
		})
	}
	wg.Wait()
}

// flakyRedis is a TCP proxy in front of Redis that can be switched off, which
// makes a real outage reproducible.
type flakyRedis struct {
	addr, target string
	mu           sync.Mutex
	down         bool
	conns        map[net.Conn]struct{}
}

func newFlakyRedis(t *testing.T, target string) *flakyRedis {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &flakyRedis{addr: l.Addr().String(), target: target, conns: map[net.Conn]struct{}{}}
	t.Cleanup(func() { _ = l.Close(); f.setDown(true) })
	go func() {
		for {
			client, err := l.Accept()
			if err != nil {
				return
			}
			go f.serve(client)
		}
	}()
	return f
}

func (f *flakyRedis) serve(client net.Conn) {
	upstream, err := net.Dial("tcp", f.target)
	if err != nil {
		_ = client.Close()
		return
	}
	f.mu.Lock()
	if f.down {
		f.mu.Unlock()
		_, _ = client.Close(), upstream.Close()
		return
	}
	f.conns[client], f.conns[upstream] = struct{}{}, struct{}{}
	f.mu.Unlock()
	go func() { _, _ = io.Copy(upstream, client); _, _ = client.Close(), upstream.Close() }()
	_, _ = io.Copy(client, upstream)
	_, _ = client.Close(), upstream.Close()
}

func (f *flakyRedis) setDown(down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = down
	if down {
		for c := range f.conns {
			_ = c.Close()
			delete(f.conns, c)
		}
	}
}
