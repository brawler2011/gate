package accessmodel

import (
	"errors"
	"time"
	"uuid"
)

type UserRole = string

const (
	UserRoleGuest UserRole = "guest"
	UserRoleAdmin UserRole = "admin"
	UserRoleUser  UserRole = "user"
)

func UserRoleValidate(r UserRole) error {
	if r == UserRoleAdmin || r == UserRoleUser {
		return nil
	}

	return errors.New("role must be one of 'admin' or 'user'")
}

// OrganizationKey is an authenticated caller without a user ID, role or membership.
type OrganizationKey struct {
	ID, OrganizationID                                       uuid.UUID
	ProblemsRead, ProblemsWrite, ContestsRead, ContestsWrite bool
	Moderate, SubmissionsRead, SubmissionsImport             bool
	OrganizationsRead                                        bool
}

type UserKind string

const (
	UserKindPersonal UserKind = "personal"
	UserKindManaged  UserKind = "managed"
)

type User struct {
	Kind                    UserKind
	MustChangePassword      bool
	ManagedByOrganizationID *uuid.UUID

	Id              uuid.UUID
	Username        string
	Role            UserRole
	PasswordHash    string
	Email           *string
	AvatarUrl       *string
	ExpiresAt       *time.Time
	IsEmailVerified bool
	OrganizationKey *OrganizationKey
	ClaimedByUserID *uuid.UUID
	ClaimedAt       *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

var Guest = User{
	Id:   uuid.Nil(),
	Role: UserRoleGuest,
}

func (u User) IsGuest() bool {
	return u.Role == UserRoleGuest
}

func (u User) IsUser() bool {
	return u.Role == UserRoleUser
}

func (u User) IsAdmin() bool {
	return u.Role == UserRoleAdmin
}

func (u User) IsExpired() bool {
	return u.ExpiresAt != nil && u.ExpiresAt.Before(time.Now())
}

func (u User) IsManaged() bool {
	return u.Kind == UserKindManaged
}

func (u User) IsClaimed() bool {
	return u.ClaimedByUserID != nil
}

func (u User) UserID() *uuid.UUID {
	if u.Id == uuid.Nil() {
		return nil
	}
	return &u.Id
}
