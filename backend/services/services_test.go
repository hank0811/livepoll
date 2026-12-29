package services

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/models"
)

func TestValidatePoll(t *testing.T) {
	at := time.Now()
	opts := func(texts ...string) (out []OptionInput) {
		for _, text := range texts {
			out = append(out, OptionInput{Text: text})
		}
		return
	}
	tests := []struct {
		name, field string
		in          PollInput
	}{
		{"valid", "", PollInput{Question: "Lunch today?", Options: opts("Dosa", "Pizza")}},
		{"characters, not bytes", "", PollInput{Question: strings.Repeat("த", 200), Options: opts("ஆம்", "இல்லை")}},
		{"blank question", "question", PollInput{Question: "  \n ", Options: opts("A", "B")}},
		{"long question", "question", PollInput{Question: strings.Repeat("a", 201), Options: opts("A", "B")}},
		{"one option", "options", PollInput{Question: "Lunch today?", Options: opts("A")}},
		{"eleven options", "options", PollInput{Question: "Lunch today?", Options: opts(strings.Split("abcdefghijk", "")...)}},
		{"blank option", "options.1", PollInput{Question: "Lunch today?", Options: opts("A", " ")}},
		{"same option in other case", "options.1", PollInput{Question: "Lunch today?", Options: opts("Ice  cream", " ice CREAM ")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := validatePoll(tt.in, nil, at)
			if tt.field == "" {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				return
			}
			var invalid *models.ValidationError
			if !errors.As(err, &invalid) || invalid.Fields[tt.field] == "" {
				t.Fatalf("error = %v, want a message for %s", err, tt.field)
			}
		})
	}
}

func TestTokenServiceRejectsForgeries(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	s := NewTokenService(secret, time.Hour)
	id := bson.NewObjectID()
	token, _, err := s.Issue(id)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Verify(token); err != nil || got != id {
		t.Fatalf("Verify = %v, %v", got, err)
	}

	claims := jwt.RegisteredClaims{Issuer: tokenIssuer, Subject: id.Hex(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}
	sign := func(method jwt.SigningMethod, c jwt.RegisteredClaims, key any) string {
		raw, err := jwt.NewWithClaims(method, c).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	expired, noExpiry, otherIssuer := claims, claims, claims
	expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	noExpiry.ExpiresAt = nil
	otherIssuer.Issuer = "someone else"
	for name, raw := range map[string]string{
		"alg none":        sign(jwt.SigningMethodNone, claims, jwt.UnsafeAllowNoneSignatureType),
		"other algorithm": sign(jwt.SigningMethodHS512, claims, secret),
		"other secret":    sign(jwt.SigningMethodHS256, claims, []byte("another secret")),
		"expired":         sign(jwt.SigningMethodHS256, expired, secret),
		"no expiry":       sign(jwt.SigningMethodHS256, noExpiry, secret),
		"other issuer":    sign(jwt.SigningMethodHS256, otherIssuer, secret),
		"garbage":         "a.b.c",
	} {
		if _, err := s.Verify(raw); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestVoterService(t *testing.T) {
	s := NewVoterService([]byte("one secret"))
	token := s.Issue()
	id, ok := s.Verify(token)
	if !ok || id == "" {
		t.Fatal("own token refused")
	}
	for _, bad := range []string{"", ".", id, id + ".", "x" + token, NewVoterService([]byte("another")).Issue()} {
		if _, ok := s.Verify(bad); ok {
			t.Errorf("%q was accepted", bad)
		}
	}
	if s.Key("poll1", "user", id) == s.Key("poll2", "user", id) {
		t.Error("the same person has the same key in two polls")
	}
}
