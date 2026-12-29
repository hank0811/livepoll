package repository

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"livepoll/backend/models"
)

const pollsCollection = "polls"

type PollRepository struct{ polls *mongo.Collection }

func NewPollRepository(db *mongo.Database) *PollRepository {
	return &PollRepository{polls: db.Collection(pollsCollection)}
}

func (r *PollRepository) Create(ctx context.Context, poll *models.Poll) error {
	poll.ID = bson.NewObjectID()
	_, err := r.polls.InsertOne(ctx, poll)
	if mongo.IsDuplicateKeyError(err) {
		return models.ErrSlugTaken
	}
	return err
}

func (r *PollRepository) FindBySlug(ctx context.Context, slug string) (*models.Poll, error) {
	return decodePoll(r.polls.FindOne(ctx, bson.M{"slug": slug}))
}

func (r *PollRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Poll, error) {
	return decodePoll(r.polls.FindOne(ctx, bson.M{"_id": id}))
}

// FindOwned puts the ownership check in the query itself, so somebody else's
// poll looks exactly like one that does not exist.
func (r *PollRepository) FindOwned(ctx context.Context, id, ownerID bson.ObjectID) (*models.Poll, error) {
	return decodePoll(r.polls.FindOne(ctx, bson.M{"_id": id, "ownerId": ownerID}))
}

// ListByOwner returns one page, newest first, and the owner's total.
func (r *PollRepository) ListByOwner(ctx context.Context, ownerID bson.ObjectID, skip, limit int64) ([]models.Poll, int64, error) {
	filter := bson.M{"ownerId": ownerID}
	total, err := r.polls.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := r.polls.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetSkip(skip).SetLimit(limit))
	if err != nil {
		return nil, 0, err
	}
	polls := []models.Poll{}
	if err := cursor.All(ctx, &polls); err != nil {
		return nil, 0, err
	}
	return polls, total, nil
}

// Update saves the editable fields. When optionsChanged is true the write only
// matches while voting has not started, which makes the check and the change
// one atomic step.
func (r *PollRepository) Update(ctx context.Context, poll *models.Poll, optionsChanged bool) (*models.Poll, error) {
	filter := bson.M{"_id": poll.ID, "ownerId": poll.OwnerID}
	set := bson.M{
		"question": poll.Question, "description": poll.Description,
		"closesAt": poll.ClosesAt, "updatedAt": poll.UpdatedAt,
	}
	if optionsChanged {
		filter["votingStarted"] = false
		set["options"] = poll.Options
		set["allowMultiple"] = poll.AllowMultiple
		set["requireLogin"] = poll.RequireLogin
	}
	updated, err := r.findOneAndSet(ctx, filter, set)
	if errors.Is(err, models.ErrNotFound) && optionsChanged {
		if _, findErr := r.FindOwned(ctx, poll.ID, poll.OwnerID); findErr != nil {
			return nil, findErr
		}
		return nil, models.ErrOptionsLocked
	}
	return updated, err
}

// SetStatus opens or closes a poll. Reopening clears a closing time that has
// already passed, otherwise the poll would still count as closed.
func (r *PollRepository) SetStatus(ctx context.Context, id, ownerID bson.ObjectID, status models.PollStatus, clearClosesAt bool, now time.Time) (*models.Poll, error) {
	set := bson.M{"status": status, "updatedAt": now}
	if clearClosesAt {
		set["closesAt"] = nil
	}
	return r.findOneAndSet(ctx, bson.M{"_id": id, "ownerId": ownerID}, set)
}

// StartVoting marks the poll as having votes, but only while it is open, still
// contains the chosen options and has the voting rules the vote was checked
// against. It returns ErrNotFound when the poll changed since it was read, and
// the caller then reads it again.
func (r *PollRepository) StartVoting(ctx context.Context, poll *models.Poll, chosen []string) error {
	res, err := r.polls.UpdateOne(ctx, bson.M{
		"_id": poll.ID, "status": models.StatusOpen, "options.id": bson.M{"$all": chosen},
		"allowMultiple": poll.AllowMultiple, "requireLogin": poll.RequireLogin,
	}, bson.M{"$set": bson.M{"votingStarted": true}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (r *PollRepository) Delete(ctx context.Context, id, ownerID bson.ObjectID) error {
	res, err := r.polls.DeleteOne(ctx, bson.M{"_id": id, "ownerId": ownerID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (r *PollRepository) findOneAndSet(ctx context.Context, filter, set bson.M) (*models.Poll, error) {
	return decodePoll(r.polls.FindOneAndUpdate(ctx, filter, bson.M{"$set": set, "$inc": bson.M{"revision": 1}},
		options.FindOneAndUpdate().SetReturnDocument(options.After)))
}

func decodePoll(res *mongo.SingleResult) (*models.Poll, error) {
	var poll models.Poll
	err := res.Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &poll, nil
}
