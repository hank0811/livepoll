package services

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"

	"livepoll/backend/models"
)

const (
	// OWASP's minimum. Each step up doubles the work, and small hosting plans
	// with a fraction of a CPU already need most of a second at 10.
	bcryptCost        = 10
	minPasswordLength = 8
	maxPasswordBytes  = 72 // bcrypt cannot use more than this.
	maxNameLength     = 60
	maxEmailLength    = 254
)

type UserStore interface {
	Create(ctx context.Context, user *models.User) error
	FindByEmail(ctx context.Context, email string) (*models.User, error)
	FindByID(ctx context.Context, id bson.ObjectID) (*models.User, error)
}

type SignupInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Session is what a client receives after signing up or logging in.
type Session struct {
	Token     string       `json:"token"`
	ExpiresAt time.Time    `json:"expiresAt"`
	User      *models.User `json:"user"`
}

type AuthService struct {
	users     UserStore
	tokens    *TokenService
	dummyHash []byte
}

func NewAuthService(users UserStore, tokens *TokenService) (*AuthService, error) {
	dummy, err := bcrypt.GenerateFromPassword([]byte("no such user"), bcryptCost)
	if err != nil {
		return nil, err
	}
	return &AuthService{users: users, tokens: tokens, dummyHash: dummy}, nil
}

func (s *AuthService) Signup(ctx context.Context, in SignupInput) (*Session, error) {
	in.Name = cleanLine(in.Name)
	in.Email = NormalizeEmail(in.Email)
	if err := validateSignup(in); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return nil, err
	}
	user := &models.User{Name: in.Name, Email: in.Email, PasswordHash: string(hash), CreatedAt: now()}
	if err := s.users.Create(ctx, user); err != nil {
		return nil, err
	}
	return s.session(user)
}

// Login gives the same answer for an unknown email and a wrong password. It
// also hashes in both cases, so response time does not reveal the difference.
func (s *AuthService) Login(ctx context.Context, in LoginInput) (*Session, error) {
	user, err := s.users.FindByEmail(ctx, NormalizeEmail(in.Email))
	if errors.Is(err, models.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(in.Password))
		return nil, models.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)) != nil {
		return nil, models.ErrInvalidCredentials
	}
	return s.session(user)
}

func (s *AuthService) User(ctx context.Context, id bson.ObjectID) (*models.User, error) {
	return s.users.FindByID(ctx, id)
}

func (s *AuthService) session(user *models.User) (*Session, error) {
	token, expiresAt, err := s.tokens.Issue(user.ID)
	if err != nil {
		return nil, err
	}
	return &Session{Token: token, ExpiresAt: expiresAt, User: user}, nil
}

func validateSignup(in SignupInput) error {
	v := &models.ValidationError{}
	switch {
	case in.Name == "":
		v.Add("name", "Enter your name.")
	case length(in.Name) > maxNameLength:
		v.Add("name", "Use 60 characters or fewer.")
	}
	addr, err := mail.ParseAddress(in.Email)
	if err != nil || addr.Address != in.Email || len(in.Email) > maxEmailLength || !hasDomainDot(in.Email) {
		v.Add("email", "Enter a valid email address.")
	}
	switch {
	case length(in.Password) < minPasswordLength:
		v.Add("password", "Use at least 8 characters.")
	case len(in.Password) > maxPasswordBytes:
		v.Add("password", "Use 72 characters or fewer.")
	}
	return v.OrNil()
}

func hasDomainDot(email string) bool {
	domain := email[strings.LastIndex(email, "@")+1:]
	return strings.Contains(strings.Trim(domain, "."), ".")
}

// NormalizeEmail makes addresses comparable regardless of letter case.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// now uses the precision MongoDB stores, so a value read back is equal.
func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }
