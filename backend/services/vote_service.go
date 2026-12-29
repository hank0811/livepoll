package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/models"
)

const recordTimeout = 15 * time.Second

// Voter says who is voting. UserID is set when the request had a valid login,
// Token when it had a voter token.
type Voter struct {
	UserID *bson.ObjectID
	Token  string
}

type VoteInput struct {
	OptionIDs []string `json:"optionIds"`
}

// Ballot is everything the voting page needs. MyVote is nil before voting.
type Ballot struct {
	Poll    models.PollView `json:"poll"`
	Results models.Results  `json:"results"`
	MyVote  []string        `json:"myVote"`
}

type VoteService struct {
	polls   PollStore
	votes   VoteStore
	results *ResultsService
	voters  *VoterService
}

func NewVoteService(polls PollStore, votes VoteStore, results *ResultsService, voters *VoterService) *VoteService {
	return &VoteService{polls: polls, votes: votes, results: results, voters: voters}
}

// Ballot loads a public poll and tells returning voters what they chose.
func (s *VoteService) Ballot(ctx context.Context, slug string, voter Voter) (*Ballot, error) {
	poll, err := s.polls.FindBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	results, err := s.results.Get(ctx, poll)
	if err != nil {
		return nil, err
	}
	ballot := &Ballot{Poll: poll.View(now()), Results: results}
	if key, err := s.voterKey(poll, voter); err == nil {
		vote, err := s.votes.FindByVoter(ctx, poll.ID, key)
		if err == nil {
			ballot.MyVote = vote.OptionIDs
		} else if !errors.Is(err, models.ErrNotFound) {
			return nil, err
		}
	}
	return ballot, nil
}

// Cast validates and stores a vote, then counts it live.
func (s *VoteService) Cast(ctx context.Context, slug string, voter Voter, in VoteInput) (*Ballot, error) {
	poll, chosen, key, err := s.check(ctx, slug, voter, in)
	if err != nil {
		return nil, err
	}
	if !poll.VotingStarted {
		err := s.polls.StartVoting(ctx, poll.ID, chosen)
		if errors.Is(err, models.ErrNotFound) {
			// The owner edited, closed or deleted the poll a moment ago.
			// Check again so the voter gets the accurate reason.
			if poll, chosen, key, err = s.check(ctx, slug, voter, in); err == nil {
				err = s.polls.StartVoting(ctx, poll.ID, chosen)
			}
		}
		if err != nil {
			return nil, err
		}
		poll.VotingStarted = true
	}

	vote := &models.Vote{PollID: poll.ID, VoterKey: key, OptionIDs: chosen, CreatedAt: now()}
	if err := s.votes.Create(ctx, vote); err != nil {
		return nil, err
	}

	// The vote is saved. Finish counting even if the voter closes the page.
	countCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	results, err := s.results.Record(countCtx, poll, vote)
	if err != nil {
		return nil, err
	}
	return &Ballot{Poll: poll.View(now()), Results: results, MyVote: chosen}, nil
}

func (s *VoteService) check(ctx context.Context, slug string, voter Voter, in VoteInput) (*models.Poll, []string, string, error) {
	poll, err := s.polls.FindBySlug(ctx, slug)
	if err != nil {
		return nil, nil, "", err
	}
	if !poll.IsOpen(now()) {
		return nil, nil, "", models.ErrPollClosed
	}
	key, err := s.voterKey(poll, voter)
	if err != nil {
		return nil, nil, "", err
	}
	chosen, err := validateChoice(poll, in.OptionIDs)
	return poll, chosen, key, err
}

func (s *VoteService) voterKey(poll *models.Poll, voter Voter) (string, error) {
	if poll.RequireLogin {
		if voter.UserID == nil {
			return "", models.ErrLoginRequired
		}
		return s.voters.Key(poll.ID.Hex(), "user", voter.UserID.Hex()), nil
	}
	id, ok := s.voters.Verify(voter.Token)
	if !ok {
		return "", models.ErrVoterRequired
	}
	return s.voters.Key(poll.ID.Hex(), "anonymous", id), nil
}

// validateChoice returns the chosen IDs in poll order.
func validateChoice(poll *models.Poll, optionIDs []string) ([]string, error) {
	v := &models.ValidationError{}
	switch {
	case len(optionIDs) == 0:
		v.Add("optionIds", "Choose an option.")
	case len(optionIDs) > 1 && !poll.AllowMultiple:
		v.Add("optionIds", "Choose only one option.")
	}
	valid := poll.OptionIDs()
	seen := make(map[string]bool, len(optionIDs))
	for _, id := range optionIDs {
		if !slices.Contains(valid, id) {
			v.Add("optionIds", "That option is not part of this poll.")
		}
		if seen[id] {
			v.Add("optionIds", "Choose each option only once.")
		}
		seen[id] = true
	}
	if err := v.OrNil(); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(valid, func(id string) bool { return !seen[id] }), nil
}
