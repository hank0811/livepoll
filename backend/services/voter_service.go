package services

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// VoterService gives anonymous participants a signed identity. The browser
// keeps the token, but only the server can create one, so nobody can vote
// repeatedly by inventing voter IDs.
type VoterService struct{ secret []byte }

func NewVoterService(secret []byte) *VoterService { return &VoterService{secret: secret} }

// Issue returns "<random id>.<signature>".
func (s *VoterService) Issue() string {
	id := rand.Text()
	return id + "." + s.sign("token", id)
}

// Verify returns the voter ID when the signature is valid.
func (s *VoterService) Verify(token string) (string, bool) {
	id, signature, found := strings.Cut(token, ".")
	if !found || id == "" {
		return "", false
	}
	return id, hmac.Equal([]byte(signature), []byte(s.sign("token", id)))
}

// Key derives what is stored with a vote. It differs per poll, so the votes
// collection cannot be used to follow one person from poll to poll.
func (s *VoterService) Key(pollID, kind, id string) string {
	return s.sign("vote", pollID, kind, id)
}

func (s *VoterService) sign(parts ...string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(mac.Sum(nil))
}
