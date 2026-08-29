package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrBadCredentials = errors.New("invalid email or password")
	ErrEmailTaken     = errors.New("email already registered")
	ErrUserNotFound   = errors.New("user not found")
	ErrInvalidInput   = errors.New("invalid input")
)

type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

type Repository interface {
	CreateUser(ctx context.Context, u User) error
	UserByEmail(ctx context.Context, email string) (User, error)
}

type Service struct {
	users  Repository
	tokens Issuer
}

func NewService(users Repository, tokens Issuer) *Service {
	return &Service{users: users, tokens: tokens}
}

func (s *Service) Register(ctx context.Context, email, password string) (string, time.Time, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return "", time.Time{}, err
	}
	if err := checkPassword(password); err != nil {
		return "", time.Time{}, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return "", time.Time{}, err
	}
	u := User{ID: uuid.New(), Email: email, PasswordHash: hash, CreatedAt: time.Now().UTC()}
	if err := s.users.CreateUser(ctx, u); err != nil {
		return "", time.Time{}, err
	}
	return s.tokens.Sign(u.ID, time.Now())
}

func (s *Service) Login(ctx context.Context, email, password string) (string, time.Time, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return "", time.Time{}, ErrBadCredentials
	}
	u, err := s.users.UserByEmail(ctx, email)
	switch {
	case errors.Is(err, ErrUserNotFound):
		// тратим тот же bcrypt, что и на живом аккаунте: иначе несуществующий
		// адрес отвечает заметно быстрее неверного пароля
		comparePassword(decoyHash(), password)
		return "", time.Time{}, ErrBadCredentials
	case err != nil:
		return "", time.Time{}, fmt.Errorf("lookup user: %w", err)
	}
	if !comparePassword(u.PasswordHash, password) {
		return "", time.Time{}, ErrBadCredentials
	}
	return s.tokens.Sign(u.ID, time.Now())
}

func normalizeEmail(raw string) (string, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("%w: email is not a valid address", ErrInvalidInput)
	}
	return strings.ToLower(addr.Address), nil
}
