package tests

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/models"
	"livepoll/backend/services"
)

func TestAuthentication(t *testing.T) {
	w := newWorld(t)
	s := w.start()
	auth := s.signup("Asha@Example.com")

	var me struct{ User map[string]any }
	s.mustCall(200, "GET", "/api/v1/auth/me", auth, nil, &me)
	if me.User["email"] != "asha@example.com" {
		t.Errorf("email = %v", me.User["email"])
	}
	for key := range me.User {
		if strings.Contains(strings.ToLower(key), "password") {
			t.Errorf("response leaks %s", key)
		}
	}
	var stored models.User
	if err := w.db.Collection("users").FindOne(t.Context(), bson.M{}).Decode(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.PasswordHash, "$2a$10$") {
		t.Error("password is not stored as a bcrypt hash")
	}

	login := func(email, password string) services.LoginInput {
		return services.LoginInput{Email: email, Password: password}
	}
	s.mustCall(200, "POST", "/api/v1/auth/login", nil, login("ASHA@example.com", "correct horse"), nil)
	s.expectError(401, "INVALID_CREDENTIALS", "POST", "/api/v1/auth/login", nil, login("asha@example.com", "wrong"))
	s.expectError(401, "INVALID_CREDENTIALS", "POST", "/api/v1/auth/login", nil, login("nobody@example.com", "wrong"))
	s.expectError(409, "EMAIL_TAKEN", "POST", "/api/v1/auth/signup", nil,
		services.SignupInput{Name: "B", Email: "asha@example.com", Password: "correct horse"})
	bad := s.expectError(422, "VALIDATION_FAILED", "POST", "/api/v1/auth/signup", nil,
		services.SignupInput{Name: " ", Email: "nope", Password: "short"})
	if len(bad.Fields) != 3 {
		t.Errorf("fields = %v, want three", bad.Fields)
	}

	tampered := headers{"Authorization": auth["Authorization"] + "x"}
	for _, h := range []headers{nil, tampered, {"Authorization": "Bearer"}, {"Authorization": "Basic abc"}} {
		s.expectError(401, "UNAUTHORIZED", "GET", "/api/v1/polls", h, nil)
		s.expectError(401, "UNAUTHORIZED", "POST", "/api/v1/polls", h, pollInput("A", "B"))
	}
}

func TestOnlyTheOwnerCanManageAPoll(t *testing.T) {
	s := newWorld(t).start()
	owner, other := s.signup("owner@example.com"), s.signup("other@example.com")
	poll := s.createPoll(owner, pollInput("A", "B"))
	path := "/api/v1/polls/" + poll.ID

	s.expectError(404, "NOT_FOUND", "GET", path, other, nil)
	s.expectError(404, "NOT_FOUND", "PUT", path, other, pollInput("X", "Y"))
	s.expectError(404, "NOT_FOUND", "POST", path+"/close", other, nil)
	s.expectError(404, "NOT_FOUND", "POST", path+"/reopen", other, nil)
	s.expectError(404, "NOT_FOUND", "DELETE", path, other, nil)

	var list struct {
		Items []services.PollWithResults
		Total int
	}
	s.mustCall(200, "GET", "/api/v1/polls", other, nil, &list)
	if list.Total != 0 || len(list.Items) != 0 {
		t.Errorf("another user sees %d polls", list.Total)
	}
	s.mustCall(200, "GET", "/api/v1/polls", owner, nil, &list)
	if list.Total != 1 || list.Items[0].Poll.ID != poll.ID {
		t.Errorf("owner list = %+v", list)
	}
}

func TestMalformedRequests(t *testing.T) {
	s := newWorld(t).start()
	auth := s.signup("a@example.com")
	poll := s.createPoll(auth, pollInput("A", "B"))

	s.expectError(400, "INVALID_JSON", "POST", "/api/v1/polls", auth, `{"question":`)
	s.expectError(400, "INVALID_JSON", "POST", "/api/v1/polls", auth, `{"question":"Hello there","ownerId":"x"}`)
	s.expectError(400, "INVALID_JSON", "POST", "/api/v1/polls", auth, `{"question":{"$gt":""}}`)
	s.expectError(400, "INVALID_JSON", "POST", "/api/v1/polls", auth, `{} {}`)
	s.expectError(400, "INVALID_JSON", "POST", "/api/v1/polls", auth, "")
	s.expectError(413, "BODY_TOO_LARGE", "POST", "/api/v1/polls", auth, `{"question":"`+strings.Repeat("a", 20_000)+`"}`)
	s.expectError(404, "NOT_FOUND", "GET", "/api/v1/polls/not-an-id", auth, nil)
	s.expectError(404, "NOT_FOUND", "GET", "/api/v1/polls/"+bson.NewObjectID().Hex(), auth, nil)
	s.expectError(404, "NOT_FOUND", "GET", "/api/v1/public/polls/missing", nil, nil)
	s.expectError(404, "NOT_FOUND", "GET", "/ws/polls/missing", nil, nil)
	s.expectError(404, "NOT_FOUND", "GET", "/nowhere", nil, nil)
	s.expectError(405, "METHOD_NOT_ALLOWED", "PATCH", "/api/v1/polls/"+poll.ID, auth, nil)

	voter, a, b := s.voter(), poll.Options[0].ID, poll.Options[1].ID
	for _, ids := range [][]string{nil, {"nope"}, {a, b}, {a, a}} {
		s.expectError(422, "VALIDATION_FAILED", "POST", votePath(poll), voter, choose(ids...))
	}
	s.expectError(400, "VOTER_REQUIRED", "POST", votePath(poll), nil, choose(a))
	s.expectError(400, "VOTER_REQUIRED", "POST", votePath(poll), headers{"X-Voter-Token": "made.up"}, choose(a))
	if got := s.results(poll).TotalVotes; got != 0 {
		t.Errorf("rejected votes were counted: %d", got)
	}
}

func TestCloseReopenAndDeleteAreLive(t *testing.T) {
	w := newWorld(t)
	s := w.start()
	auth := s.signup("a@example.com")
	poll := s.createPoll(auth, pollInput("A", "B"))
	path, viewer := "/api/v1/polls/"+poll.ID, s.watch(poll)
	statusIs := func(want models.PollStatus) func(map[models.EventType]models.Event) bool {
		return func(l map[models.EventType]models.Event) bool { return l[models.EventPoll].Poll.Status == want }
	}

	s.mustCall(201, "POST", votePath(poll), s.voter(), choose(poll.Options[0].ID), nil)
	s.mustCall(200, "POST", path+"/close", auth, nil, nil)
	viewer.waitFor("closed", statusIs(models.StatusClosed))
	s.expectError(409, "POLL_CLOSED", "POST", votePath(poll), s.voter(), choose(poll.Options[0].ID))

	s.mustCall(200, "POST", path+"/reopen", auth, nil, nil)
	viewer.waitFor("open", statusIs(models.StatusOpen))
	s.mustCall(201, "POST", votePath(poll), s.voter(), choose(poll.Options[1].ID), nil)

	s.mustCall(204, "DELETE", path, auth, nil, nil)
	viewer.waitFor("deleted", func(l map[models.EventType]models.Event) bool {
		_, ok := l[models.EventDeleted]
		return ok
	})
	s.expectError(404, "NOT_FOUND", "GET", "/api/v1/public/polls/"+poll.Slug, nil, nil)
	if n := w.storedVotes(poll); n != 0 {
		t.Errorf("%d votes left behind", n)
	}
	if n := w.rdb.Exists(t.Context(), w.tallyKey(poll)).Val(); n != 0 {
		t.Error("counters left behind")
	}
}

func TestClosingTime(t *testing.T) {
	w := newWorld(t)
	s := w.start()
	auth := s.signup("a@example.com")

	past := time.Now().Add(-time.Hour)
	in := pollInput("A", "B")
	in.ClosesAt = &past
	if e := s.expectError(422, "VALIDATION_FAILED", "POST", "/api/v1/polls", auth, in); e.Fields["closesAt"] == "" {
		t.Error("missing closesAt message")
	}
	soon := time.Now().Add(time.Hour)
	in.ClosesAt = &soon
	poll := s.createPoll(auth, in)

	// Move the closing time into the past, as if an hour had gone by.
	id, _ := bson.ObjectIDFromHex(poll.ID)
	if _, err := w.db.Collection("polls").UpdateByID(t.Context(), id, bson.M{"$set": bson.M{"closesAt": past}}); err != nil {
		t.Fatal(err)
	}
	s.expectError(409, "POLL_CLOSED", "POST", votePath(poll), s.voter(), choose(poll.Options[0].ID))
	var reopened services.PollWithResults
	s.mustCall(200, "POST", "/api/v1/polls/"+poll.ID+"/reopen", auth, nil, &reopened)
	if reopened.Poll.Status != models.StatusOpen || reopened.Poll.ClosesAt != nil {
		t.Errorf("reopened = %+v", reopened.Poll)
	}
	s.mustCall(201, "POST", votePath(poll), s.voter(), choose(poll.Options[0].ID), nil)
}

func TestEditingRules(t *testing.T) {
	s := newWorld(t).start()
	auth := s.signup("a@example.com")
	poll := s.createPoll(auth, pollInput("A", "B"))
	path := "/api/v1/polls/" + poll.ID

	edit := pollInput()
	edit.Options = []services.OptionInput{{ID: poll.Options[0].ID, Text: "A+"}, {Text: "C"}, {ID: "made-up", Text: "D"}}
	var edited services.PollWithResults
	s.mustCall(200, "PUT", path, auth, edit, &edited)
	got := edited.Poll.Options
	if len(got) != 3 || got[0].ID != poll.Options[0].ID || got[0].Text != "A+" || got[2].ID == "made-up" {
		t.Errorf("options = %+v", got)
	}

	s.mustCall(201, "POST", votePath(poll), s.voter(), choose(got[0].ID), nil)
	s.expectError(409, "OPTIONS_LOCKED", "PUT", path, auth, pollInput("X", "Y"))

	wording := services.PollInput{Question: "A clearer question?"}
	for _, o := range got {
		wording.Options = append(wording.Options, services.OptionInput{ID: o.ID, Text: o.Text})
	}
	s.mustCall(200, "PUT", path, auth, wording, &edited)
	if edited.Poll.Question != "A clearer question?" || edited.Results.TotalVotes != 1 {
		t.Errorf("edited = %+v", edited)
	}
}

// An owner replaces the options at the moment the first votes arrive. Either
// the edit or the votes win, but no stored vote may point to a removed option.
func TestEditRacingWithFirstVotes(t *testing.T) {
	s := newWorld(t).start()
	auth := s.signup("a@example.com")
	var edits, votes atomic.Int64
	for range 25 {
		poll := s.createPoll(auth, pollInput("A", "B"))
		voters := []headers{s.voter(), s.voter(), s.voter()}
		parallel(4, func(i int) {
			if i == 3 {
				if status, _ := s.call("PUT", "/api/v1/polls/"+poll.ID, auth, pollInput("X", "Y")); status == 200 {
					edits.Add(1)
				}
				return
			}
			if status, _ := s.call("POST", votePath(poll), voters[i], choose(poll.Options[0].ID)); status == 201 {
				votes.Add(1)
			}
		})
		r := s.results(poll)
		var sum int64
		for _, n := range r.Counts {
			sum += n
		}
		if sum != r.TotalVotes {
			t.Fatalf("%d votes but options add up to %d", r.TotalVotes, sum)
		}
	}
	t.Logf("%d edits and %d votes won", edits.Load(), votes.Load())
}

func TestMultipleChoiceAndReturningVoter(t *testing.T) {
	s := newWorld(t).start()
	in := pollInput("A", "B", "C")
	in.AllowMultiple = true
	poll := s.createPoll(s.signup("a@example.com"), in)
	voter := s.voter()

	var ballot services.Ballot
	s.mustCall(201, "POST", votePath(poll), voter, choose(poll.Options[2].ID, poll.Options[0].ID), &ballot)
	if ballot.Results.TotalVotes != 1 || ballot.Results.Counts[poll.Options[0].ID] != 1 || ballot.Results.Counts[poll.Options[2].ID] != 1 {
		t.Errorf("results = %+v", ballot.Results)
	}
	var again services.Ballot
	s.mustCall(200, "GET", "/api/v1/public/polls/"+poll.Slug, voter, nil, &again)
	if len(again.MyVote) != 2 {
		t.Errorf("myVote = %v", again.MyVote)
	}
}

func TestPollRequiringLogin(t *testing.T) {
	s := newWorld(t).start()
	auth := s.signup("a@example.com")
	in := pollInput("A", "B")
	in.RequireLogin = true
	poll := s.createPoll(auth, in)

	s.expectError(401, "LOGIN_REQUIRED", "POST", votePath(poll), s.voter(), choose(poll.Options[0].ID))
	s.mustCall(201, "POST", votePath(poll), auth, choose(poll.Options[0].ID), nil)
	fresh := s.voter() // A cleared browser does not give the account a second vote.
	fresh["Authorization"] = auth["Authorization"]
	s.expectError(409, "ALREADY_VOTED", "POST", votePath(poll), fresh, choose(poll.Options[1].ID))
}

func TestRateLimit(t *testing.T) {
	w := newWorld(t)
	w.cfg.AuthLimitPerMinute = 3
	s := w.start()
	login := func(ip string) int {
		status, _ := s.call("POST", "/api/v1/auth/login", headers{"X-Test-IP": ip}, services.LoginInput{Email: "x@example.com"})
		return status
	}
	for i := range 3 {
		if got := login("10.0.0.1"); got != 401 {
			t.Fatalf("attempt %d = %d", i, got)
		}
	}
	if got := login("10.0.0.1"); got != 429 {
		t.Errorf("fourth attempt = %d, want 429", got)
	}
	if got := login("10.0.0.2"); got != 401 {
		t.Errorf("another address = %d, want 401", got)
	}
}

func TestCrossOriginRules(t *testing.T) {
	s := newWorld(t).start()
	poll := s.createPoll(s.signup("a@example.com"), pollInput("A", "B"))

	url := "ws" + strings.TrimPrefix(s.URL, "http") + "/ws/polls/" + poll.Slug
	_, res, err := gws.DefaultDialer.Dial(url, http.Header{"Origin": {"https://evil.example"}})
	if err == nil || res == nil || res.StatusCode != 403 {
		t.Error("a WebSocket from an unknown origin was accepted")
	}
	for from, want := range map[string]string{origin: origin, "https://evil.example": ""} {
		req, _ := http.NewRequest("GET", s.URL+"/healthz", nil)
		req.Header.Set("Origin", from)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if got := res.Header.Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("origin %s got %q, want %q", from, got, want)
		}
	}
}
