package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// User is a poll creator. PasswordHash is excluded from every JSON response.
type User struct {
	ID           bson.ObjectID `bson:"_id,omitempty" json:"id"`
	Name         string        `bson:"name" json:"name"`
	Email        string        `bson:"email" json:"email"`
	PasswordHash string        `bson:"passwordHash" json:"-"`
	CreatedAt    time.Time     `bson:"createdAt" json:"createdAt"`
}
