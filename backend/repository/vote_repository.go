package repository

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"livepoll/backend/models"
)

const votesCollection = "votes"

type VoteRepository struct{ votes *mongo.Collection }

func NewVoteRepository(db *mongo.Database) *VoteRepository {
	return &VoteRepository{votes: db.Collection(votesCollection)}
}

// Create stores a vote. If two requests from one voter arrive together, the
// unique index lets exactly one through and the other gets ErrAlreadyVoted.
func (r *VoteRepository) Create(ctx context.Context, vote *models.Vote) error {
	vote.ID = bson.NewObjectID()
	_, err := r.votes.InsertOne(ctx, vote)
	if mongo.IsDuplicateKeyError(err) {
		return models.ErrAlreadyVoted
	}
	return err
}

func (r *VoteRepository) FindByVoter(ctx context.Context, pollID bson.ObjectID, voterKey string) (*models.Vote, error) {
	var vote models.Vote
	err := r.votes.FindOne(ctx, bson.M{"pollId": pollID, "voterKey": voterKey}).Decode(&vote)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &vote, nil
}

func (r *VoteRepository) Count(ctx context.Context, pollID bson.ObjectID) (int64, error) {
	return r.votes.CountDocuments(ctx, bson.M{"pollId": pollID})
}

// ForEachBatch streams a poll's votes in batches, so rebuilding a large poll
// never loads every vote into memory at once.
func (r *VoteRepository) ForEachBatch(ctx context.Context, pollID bson.ObjectID, size int, fn func([]models.Vote) error) error {
	cursor, err := r.votes.Find(ctx, bson.M{"pollId": pollID},
		options.Find().SetProjection(bson.M{"optionIds": 1}).SetBatchSize(int32(size)))
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)

	batch := make([]models.Vote, 0, size)
	for cursor.Next(ctx) {
		var vote models.Vote
		if err := cursor.Decode(&vote); err != nil {
			return err
		}
		batch = append(batch, vote)
		if len(batch) == size {
			if err := fn(batch); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if err := cursor.Err(); err != nil {
		return err
	}
	if len(batch) > 0 {
		return fn(batch)
	}
	return nil
}

// Tally computes results straight from MongoDB. It is the fallback used while
// Redis is unavailable.
func (r *VoteRepository) Tally(ctx context.Context, pollID bson.ObjectID) (map[string]int64, int64, error) {
	total, err := r.Count(ctx, pollID)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := r.votes.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"pollId": pollID}}},
		{{Key: "$unwind", Value: "$optionIds"}},
		{{Key: "$group", Value: bson.M{"_id": "$optionIds", "count": bson.M{"$sum": 1}}}},
	})
	if err != nil {
		return nil, 0, err
	}
	var rows []struct {
		OptionID string `bson:"_id"`
		Count    int64  `bson:"count"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, 0, err
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.OptionID] = row.Count
	}
	return counts, total, nil
}

func (r *VoteRepository) DeleteByPoll(ctx context.Context, pollID bson.ObjectID) error {
	_, err := r.votes.DeleteMany(ctx, bson.M{"pollId": pollID})
	return err
}
