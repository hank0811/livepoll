package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/sync/errgroup"

	"livepoll/backend/models"
)

const (
	minQuestionLength    = 5
	maxQuestionLength    = 200
	maxDescriptionLength = 500
	minOptions           = 2
	maxOptions           = 10
	maxOptionLength      = 100
	minOpenTime          = time.Minute
	maxOpenTime          = 365 * 24 * time.Hour
	slugAttempts         = 5
	slugLength           = 10
	listConcurrency      = 8
	lateVoteSweep        = 5 * time.Second
)

type PollStore interface {
	Create(ctx context.Context, poll *models.Poll) error
	FindBySlug(ctx context.Context, slug string) (*models.Poll, error)
	FindByID(ctx context.Context, id bson.ObjectID) (*models.Poll, error)
	FindOwned(ctx context.Context, id, ownerID bson.ObjectID) (*models.Poll, error)
	ListByOwner(ctx context.Context, ownerID bson.ObjectID, skip, limit int64) ([]models.Poll, int64, error)
	Update(ctx context.Context, poll *models.Poll, optionsChanged bool) (*models.Poll, error)
	SetStatus(ctx context.Context, id, ownerID bson.ObjectID, status models.PollStatus, clearClosesAt bool, now time.Time) (*models.Poll, error)
	StartVoting(ctx context.Context, poll *models.Poll, chosen []string) error
	Delete(ctx context.Context, id, ownerID bson.ObjectID) error
}

// OptionInput carries an ID only when editing an existing option.
type OptionInput struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// PollInput is the full editable state of a poll, for both create and update.
type PollInput struct {
	Question      string        `json:"question"`
	Description   string        `json:"description"`
	Options       []OptionInput `json:"options"`
	AllowMultiple bool          `json:"allowMultiple"`
	RequireLogin  bool          `json:"requireLogin"`
	ClosesAt      *time.Time    `json:"closesAt"`
}

// PollWithResults is one poll together with its live tally.
type PollWithResults struct {
	Poll    models.PollView `json:"poll"`
	Results models.Results  `json:"results"`
}

type PollService struct {
	polls   PollStore
	votes   VoteStore
	results *ResultsService
	live    Broadcaster
}

func NewPollService(polls PollStore, votes VoteStore, results *ResultsService, live Broadcaster) *PollService {
	return &PollService{polls: polls, votes: votes, results: results, live: live}
}

func (s *PollService) Create(ctx context.Context, ownerID bson.ObjectID, in PollInput) (*PollWithResults, error) {
	created := now()
	in, err := validatePoll(in, nil, created)
	if err != nil {
		return nil, err
	}
	poll := &models.Poll{
		OwnerID: ownerID, Question: in.Question, Description: in.Description,
		Options: buildOptions(in.Options, nil), AllowMultiple: in.AllowMultiple, RequireLogin: in.RequireLogin,
		Status: models.StatusOpen, ClosesAt: in.ClosesAt, CreatedAt: created, UpdatedAt: created,
	}
	for range slugAttempts {
		poll.Slug = strings.ToLower(rand.Text()[:slugLength])
		if err = s.polls.Create(ctx, poll); !errors.Is(err, models.ErrSlugTaken) {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("create poll: %w", err)
	}
	return s.withResults(ctx, poll)
}

// List returns one page of the owner's polls with live totals.
func (s *PollService) List(ctx context.Context, ownerID bson.ObjectID, page, pageSize int64) ([]PollWithResults, int64, error) {
	polls, total, err := s.polls.ListByOwner(ctx, ownerID, (page-1)*pageSize, pageSize)
	if err != nil {
		return nil, 0, err
	}
	items := make([]PollWithResults, len(polls))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(listConcurrency)
	for i := range polls {
		group.Go(func() error {
			item, err := s.withResults(groupCtx, &polls[i])
			if err == nil {
				items[i] = *item
			}
			return err
		})
	}
	return items, total, group.Wait()
}

func (s *PollService) GetOwned(ctx context.Context, id, ownerID bson.ObjectID) (*PollWithResults, error) {
	poll, err := s.polls.FindOwned(ctx, id, ownerID)
	if err != nil {
		return nil, err
	}
	return s.withResults(ctx, poll)
}

func (s *PollService) FindBySlug(ctx context.Context, slug string) (*models.Poll, error) {
	return s.polls.FindBySlug(ctx, slug)
}

// Update replaces the editable fields. Wording and closing time can change at
// any time. Options and voting rules are fixed once voting has started,
// because changing them would change what earlier votes mean.
func (s *PollService) Update(ctx context.Context, id, ownerID bson.ObjectID, in PollInput) (*PollWithResults, error) {
	poll, err := s.polls.FindOwned(ctx, id, ownerID)
	if err != nil {
		return nil, err
	}
	updatedAt := now()
	if in, err = validatePoll(in, poll, updatedAt); err != nil {
		return nil, err
	}
	options := buildOptions(in.Options, poll.Options)
	optionsChanged := !slices.Equal(options, poll.Options) ||
		in.AllowMultiple != poll.AllowMultiple || in.RequireLogin != poll.RequireLogin

	poll.Question, poll.Description, poll.ClosesAt = in.Question, in.Description, in.ClosesAt
	poll.Options, poll.AllowMultiple, poll.RequireLogin = options, in.AllowMultiple, in.RequireLogin
	poll.UpdatedAt = updatedAt

	updated, err := s.polls.Update(ctx, poll, optionsChanged)
	if err != nil {
		return nil, err
	}
	return s.announce(ctx, updated)
}

func (s *PollService) Close(ctx context.Context, id, ownerID bson.ObjectID) (*PollWithResults, error) {
	poll, err := s.polls.SetStatus(ctx, id, ownerID, models.StatusClosed, false, now())
	if err != nil {
		return nil, err
	}
	return s.announce(ctx, poll)
}

func (s *PollService) Reopen(ctx context.Context, id, ownerID bson.ObjectID) (*PollWithResults, error) {
	poll, err := s.polls.FindOwned(ctx, id, ownerID)
	if err != nil {
		return nil, err
	}
	at := now()
	expired := poll.ClosesAt != nil && !at.Before(*poll.ClosesAt)
	if poll, err = s.polls.SetStatus(ctx, id, ownerID, models.StatusOpen, expired, at); err != nil {
		return nil, err
	}
	return s.announce(ctx, poll)
}

// Delete removes the poll first, so no new vote can pass validation, and then
// cleans up what belonged to it.
func (s *PollService) Delete(ctx context.Context, id, ownerID bson.ObjectID) error {
	if err := s.polls.Delete(ctx, id, ownerID); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	s.deleteVotes(ctx, id)
	s.live.Broadcast(ctx, id.Hex(), models.Event{Type: models.EventDeleted})
	// A vote that was checked just before the poll went away can still be
	// saved just after it. Clean up once more when those have finished.
	time.AfterFunc(lateVoteSweep, func() { s.deleteVotes(ctx, id) })
	return nil
}

func (s *PollService) deleteVotes(ctx context.Context, id bson.ObjectID) {
	if err := s.votes.DeleteByPoll(ctx, id); err != nil {
		slog.Error("delete votes of removed poll", "poll", id.Hex(), "error", err)
	}
	if err := s.results.Delete(ctx, id); err != nil {
		slog.Warn("delete counters of removed poll, they will expire", "poll", id.Hex(), "error", err)
	}
}

// Snapshot loads the full live state of a poll for new and reconnecting
// viewers.
func (s *PollService) Snapshot(ctx context.Context, pollID string) ([]models.Event, error) {
	id, err := bson.ObjectIDFromHex(pollID)
	if err != nil {
		return nil, err
	}
	poll, err := s.polls.FindByID(ctx, id)
	if errors.Is(err, models.ErrNotFound) {
		return []models.Event{{Type: models.EventDeleted}}, nil
	}
	if err != nil {
		return nil, err
	}
	results, err := s.results.Get(ctx, poll)
	if err != nil {
		return nil, err
	}
	view := poll.View(now())
	return []models.Event{
		{Type: models.EventPoll, Poll: &view},
		{Type: models.EventResults, Results: &results},
	}, nil
}

func (s *PollService) announce(ctx context.Context, poll *models.Poll) (*PollWithResults, error) {
	view := poll.View(now())
	s.live.Broadcast(ctx, poll.ID.Hex(), models.Event{Type: models.EventPoll, Poll: &view})
	return s.withResults(ctx, poll)
}

func (s *PollService) withResults(ctx context.Context, poll *models.Poll) (*PollWithResults, error) {
	results, err := s.results.Get(ctx, poll)
	if err != nil {
		return nil, err
	}
	return &PollWithResults{Poll: poll.View(now()), Results: results}, nil
}

// validatePoll returns the cleaned input. existing is nil when creating.
func validatePoll(in PollInput, existing *models.Poll, at time.Time) (PollInput, error) {
	v := &models.ValidationError{}
	in.Question = cleanLine(in.Question)
	in.Description = cleanLine(in.Description)

	if n := length(in.Question); n < minQuestionLength || n > maxQuestionLength {
		v.Add("question", "Write a question between 5 and 200 characters.")
	}
	if length(in.Description) > maxDescriptionLength {
		v.Add("description", "Use 500 characters or fewer.")
	}

	if n := len(in.Options); n < minOptions || n > maxOptions {
		v.Add("options", "Add between 2 and 10 options.")
	} else {
		seen := make(map[string]bool, n)
		cleaned := make([]OptionInput, n)
		for i, option := range in.Options {
			field := fmt.Sprintf("options.%d", i)
			text := cleanLine(option.Text)
			key := strings.ToLower(text)
			switch {
			case text == "":
				v.Add(field, "Enter an option or remove it.")
			case length(text) > maxOptionLength:
				v.Add(field, "Use 100 characters or fewer.")
			case seen[key]:
				v.Add(field, "This option is already in the list.")
			}
			seen[key] = true
			cleaned[i] = OptionInput{ID: option.ID, Text: text}
		}
		in.Options = cleaned
	}

	if in.ClosesAt != nil {
		closesAt := in.ClosesAt.UTC().Truncate(time.Millisecond)
		in.ClosesAt = &closesAt
		// Editing the wording of a finished poll must not require a new time.
		unchanged := existing != nil && existing.ClosesAt != nil && existing.ClosesAt.Equal(closesAt)
		if open := closesAt.Sub(at); !unchanged && (open < minOpenTime || open > maxOpenTime) {
			v.Add("closesAt", "Choose a time between one minute and one year from now.")
		}
	}
	return in, v.OrNil()
}

// buildOptions keeps the ID of options that already belong to the poll and
// gives every other option a new one. Client-supplied IDs are never trusted.
func buildOptions(in []OptionInput, existing []models.Option) []models.Option {
	available := make(map[string]bool, len(existing))
	for _, o := range existing {
		available[o.ID] = true
	}
	options := make([]models.Option, len(in))
	for i, o := range in {
		id := o.ID
		if !available[id] {
			id = newOptionID()
		}
		delete(available, id) // A repeated ID counts only once.
		options[i] = models.Option{ID: id, Text: o.Text}
	}
	return options
}

func newOptionID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b) // Never returns an error since Go 1.24.
	return hex.EncodeToString(b)
}
