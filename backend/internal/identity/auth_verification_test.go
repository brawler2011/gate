package identity

import (
	"context"
	"testing"
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

type fullMockAuthRepo struct {
	users      *fullMockUsersRepo
	sessions   map[uuid.UUID]identitymodel.Session
	tokens     map[uuid.UUID]identitymodel.AuthToken
	tokenIndex map[string]identitymodel.AuthToken // key: token_hash + ":" + token_type
}

func newFullMockAuthRepo(users *fullMockUsersRepo) *fullMockAuthRepo {
	return &fullMockAuthRepo{
		users:      users,
		sessions:   make(map[uuid.UUID]identitymodel.Session),
		tokens:     make(map[uuid.UUID]identitymodel.AuthToken),
		tokenIndex: make(map[string]identitymodel.AuthToken),
	}
}

func (m *fullMockAuthRepo) CreateSession(ctx context.Context, sessionID, userID uuid.UUID, expiresAt time.Time) error {
	m.sessions[sessionID] = identitymodel.Session{
		ID:        sessionID,
		UserID:    userID,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
	}
	return nil
}

func (m *fullMockAuthRepo) GetSession(ctx context.Context, sessionID uuid.UUID) (identitymodel.Session, accessmodel.User, error) {
	if s, ok := m.sessions[sessionID]; ok {
		user, err := m.users.GetUserById(ctx, s.UserID)
		return s, user, err
	}
	return identitymodel.Session{}, accessmodel.User{}, pkg.ErrNotFound
}

func (m *fullMockAuthRepo) DeleteSession(ctx context.Context, sessionID uuid.UUID) error {
	delete(m.sessions, sessionID)
	return nil
}

func (m *fullMockAuthRepo) DeleteSessionsByUserID(ctx context.Context, userID uuid.UUID) error {
	for id, s := range m.sessions {
		if s.UserID == userID {
			delete(m.sessions, id)
		}
	}
	return nil
}

func (m *fullMockAuthRepo) UpdateSessionExpiry(ctx context.Context, sessionID uuid.UUID, expiresAt time.Time) error {
	if s, ok := m.sessions[sessionID]; ok {
		s.ExpiresAt = expiresAt
		m.sessions[sessionID] = s
	}
	return nil
}

func (m *fullMockAuthRepo) CleanupExpiredSessions(ctx context.Context, hardLimitCutoff time.Time) error {
	return nil
}

func (m *fullMockAuthRepo) CreateAuthToken(ctx context.Context, params identitymodel.CreateAuthTokenParams) error {
	tok := identitymodel.AuthToken{
		ID:        params.ID,
		UserID:    params.UserID,
		TokenType: params.TokenType,
		TokenHash: params.TokenHash,
		Payload:   params.Payload,
		ExpiresAt: params.ExpiresAt,
		CreatedAt: time.Now(),
	}
	m.tokens[tok.ID] = tok
	m.tokenIndex[tok.TokenHash+":"+string(tok.TokenType)] = tok
	return nil
}

func (m *fullMockAuthRepo) GetAuthTokenByHash(ctx context.Context, tokenHash string, tokenType identitymodel.AuthTokenType) (identitymodel.AuthToken, error) {
	if tok, ok := m.tokenIndex[tokenHash+":"+string(tokenType)]; ok {
		return tok, nil
	}
	return identitymodel.AuthToken{}, pkg.ErrNotFound
}

func (m *fullMockAuthRepo) DeleteAuthToken(ctx context.Context, id uuid.UUID) error {
	if tok, ok := m.tokens[id]; ok {
		delete(m.tokens, id)
		delete(m.tokenIndex, tok.TokenHash+":"+string(tok.TokenType))
	}
	return nil
}

func (m *fullMockAuthRepo) DeleteAuthTokensByUserIdAndType(ctx context.Context, userID uuid.UUID, tokenType identitymodel.AuthTokenType) error {
	for id, tok := range m.tokens {
		if tok.UserID == userID && tok.TokenType == tokenType {
			delete(m.tokens, id)
			delete(m.tokenIndex, tok.TokenHash+":"+string(tok.TokenType))
		}
	}
	return nil
}

func (m *fullMockAuthRepo) CleanupExpiredAuthTokens(ctx context.Context) error {
	return nil
}

type fullMockUsersRepo struct {
	identityUsersStore
	users        map[uuid.UUID]accessmodel.User
	usersByName  map[string]accessmodel.User
	usersByEmail map[string]accessmodel.User
}

func newFullMockUsersRepo() *fullMockUsersRepo {
	return &fullMockUsersRepo{
		users:        make(map[uuid.UUID]accessmodel.User),
		usersByName:  make(map[string]accessmodel.User),
		usersByEmail: make(map[string]accessmodel.User),
	}
}

func (m *fullMockUsersRepo) CreateUser(ctx context.Context, params identitymodel.CreateUserParams) error {
	u := accessmodel.User{
		Kind:                    params.Kind,
		MustChangePassword:      params.MustChangePassword,
		ManagedByOrganizationID: params.ManagedByOrganizationID,
		Id:                      params.Id,
		Username:                params.Username,
		Role:                    params.Role,
		PasswordHash:            params.PasswordHash,
		Email:                   params.Email,
		AvatarUrl:               params.AvatarUrl,
		ExpiresAt:               params.ExpiresAt,
		IsEmailVerified:         params.IsEmailVerified,
		CreatedAt:               time.Now(),
		UpdatedAt:               time.Now(),
	}
	m.users[u.Id] = u
	m.usersByName[u.Username] = u
	if u.Email != nil {
		m.usersByEmail[*u.Email] = u
	}
	return nil
}

func (m *fullMockUsersRepo) GetUserById(ctx context.Context, id uuid.UUID) (accessmodel.User, error) {
	if u, ok := m.users[id]; ok {
		return u, nil
	}
	return accessmodel.User{}, pkg.ErrNotFound
}

func (m *fullMockUsersRepo) GetUserByUsername(ctx context.Context, username string) (accessmodel.User, error) {
	if u, ok := m.usersByName[username]; ok {
		return u, nil
	}
	return accessmodel.User{}, pkg.ErrNotFound
}

func (m *fullMockUsersRepo) GetUserByUsernameOrEmail(ctx context.Context, identifier string) (accessmodel.User, error) {
	if u, ok := m.usersByName[identifier]; ok {
		return u, nil
	}
	if u, ok := m.usersByEmail[identifier]; ok {
		return u, nil
	}
	return accessmodel.User{}, pkg.ErrNotFound
}

func (m *fullMockUsersRepo) SetUserEmailVerified(ctx context.Context, id uuid.UUID, isVerified bool) error {
	if u, ok := m.users[id]; ok {
		u.IsEmailVerified = isVerified
		m.users[id] = u
		m.usersByName[u.Username] = u
		if u.Email != nil {
			m.usersByEmail[*u.Email] = u
		}
		return nil
	}
	return pkg.ErrNotFound
}

func (m *fullMockUsersRepo) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	if u, ok := m.users[id]; ok {
		u.PasswordHash = passwordHash
		m.users[id] = u
		m.usersByName[u.Username] = u
		return nil
	}
	return pkg.ErrNotFound
}

func (m *fullMockUsersRepo) UpdateUserEmail(ctx context.Context, id uuid.UUID, email string, isVerified bool) error {
	if u, ok := m.users[id]; ok {
		if u.Email != nil {
			delete(m.usersByEmail, *u.Email)
		}
		u.Email = &email
		u.IsEmailVerified = isVerified
		m.users[id] = u
		m.usersByName[u.Username] = u
		m.usersByEmail[email] = u
		return nil
	}
	return pkg.ErrNotFound
}

func (m *fullMockUsersRepo) UpdateUser(ctx context.Context, params identitymodel.UpdateUserParams) error {
	u, ok := m.users[params.Id]
	if !ok {
		return pkg.ErrNotFound
	}
	if params.Username != nil {
		delete(m.usersByName, u.Username)
		u.Username = *params.Username
		m.usersByName[u.Username] = u
	}
	if params.Email != nil {
		if u.Email != nil {
			delete(m.usersByEmail, *u.Email)
		}
		u.Email = params.Email
		m.usersByEmail[*params.Email] = u
	}
	if params.Role != nil {
		u.Role = *params.Role
	}
	if params.ExpiresAt != nil {
		u.ExpiresAt = params.ExpiresAt
	}
	if params.IsEmailVerified != nil {
		u.IsEmailVerified = *params.IsEmailVerified
	}
	m.users[u.Id] = u
	return nil
}

func (m *fullMockUsersRepo) SetUserAvatar(_ context.Context, id uuid.UUID, avatarURL *string) error {
	u, ok := m.users[id]
	if !ok {
		return pkg.ErrNotFound
	}
	u.AvatarUrl = avatarURL
	m.users[id] = u
	return nil
}

// The password can change while bcrypt runs outside the transaction.
type changedPasswordStore struct{ identityTestStore }

func (s changedPasswordStore) GetUserById(ctx context.Context, id uuid.UUID) (accessmodel.User, error) {
	user, err := s.identityUsersStore.GetUserById(ctx, id)
	user.PasswordHash = "new password hash"
	return user, err
}
func TestLoginRejectsPasswordChangedBeforeSessionCommit(t *testing.T) {
	users := newFullMockUsersRepo()
	sessions := newFullMockAuthRepo(users)
	hash, err := bcrypt.GenerateFromPassword([]byte("OldPassword123"), bcrypt.MinCost)
	require.NoError(t, err)
	require.NoError(t, users.CreateUser(context.Background(), identitymodel.CreateUserParams{Id: uuid.New(), Username: "login_race", Role: accessmodel.UserRoleUser, PasswordHash: string(hash), IsEmailVerified: true}))
	store := changedPasswordStore{identityTestStore{identityUsersStore: users, identityAuthStore: sessions}}
	uc := NewAuthUseCase(users, sessions, testTransactions[IdentityTxStore]{store}, nil, nil)
	_, id, err := uc.Login(context.Background(), "login_race", "OldPassword123")
	require.ErrorIs(t, err, pkg.ErrUnauthenticated)
	require.Equal(t, uuid.Nil(), id)
	require.Empty(t, sessions.sessions)
}

func TestAccountCommandsRejectStaleAdministratorAndSelfPromotion(t *testing.T) {
	users := newFullMockUsersRepo()
	user := accessmodel.User{Id: uuid.New(), Username: "ordinary", Role: accessmodel.UserRoleUser}
	users.users[user.Id] = user
	uc := NewUsersUseCase(users, testTransactions[IdentityTxStore]{identityTestStore{identityUsersStore: users}}, nil)
	ctx := accessmodel.WithUser(context.Background(), accessmodel.User{Id: user.Id, Role: accessmodel.UserRoleAdmin})
	_, err := uc.CreateUser(ctx, identitymodel.CreateUserInput{Username: "denied", Password: "Password123!", Role: accessmodel.UserRoleUser})
	require.ErrorIs(t, err, pkg.ErrForbidden)
	name := "renamed"
	other := uuid.New()
	require.ErrorIs(t, uc.UpdateUser(ctx, identitymodel.UpdateUserInput{Id: other, Username: &name}), pkg.ErrForbidden)
	role := accessmodel.UserRoleAdmin
	ctx = accessmodel.WithUser(ctx, user)
	require.ErrorIs(t, uc.UpdateUser(ctx, identitymodel.UpdateUserInput{Id: user.Id, Role: &role}), pkg.ErrForbidden)
	require.Equal(t, accessmodel.UserRoleUser, users.users[user.Id].Role)
}

func TestLoginRechecksSetupUnderLock(t *testing.T) {
	ctx := context.Background()
	users := newFullMockUsersRepo()
	sessions := newFullMockAuthRepo(users)
	hash, err := bcrypt.GenerateFromPassword([]byte("OldPassword123"), bcrypt.MinCost)
	require.NoError(t, err)
	id := uuid.New()
	require.NoError(t, users.CreateUser(ctx, identitymodel.CreateUserParams{Id: id, Username: "student", Kind: accessmodel.UserKindPersonal, PasswordHash: string(hash), Role: accessmodel.UserRoleUser}))
	// The identifier lookup sees the earlier snapshot, the locked ID lookup sees the new requirement.
	current := users.users[id]
	current.MustChangePassword = true
	users.users[id] = current
	store := identityTestStore{identityUsersStore: users, identityAuthStore: sessions}
	auth := NewAuthUseCase(users, sessions, testTransactions[IdentityTxStore]{store}, nil, nil)
	_, _, err = auth.Login(ctx, "student", "OldPassword123")
	require.ErrorIs(t, err, pkg.ErrPasswordChangeRequired)
	require.Empty(t, sessions.sessions)
}
