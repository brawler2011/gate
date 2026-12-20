//go:build integration
// +build integration

package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/invitations"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	access "github.com/brawler2011/gate/backend/internal/access"
	blogs "github.com/brawler2011/gate/backend/internal/blogs"
	contests "github.com/brawler2011/gate/backend/internal/contests"
	identity "github.com/brawler2011/gate/backend/internal/identity"
	notifications "github.com/brawler2011/gate/backend/internal/notifications"
	organizations "github.com/brawler2011/gate/backend/internal/organizations"
	pgstore "github.com/brawler2011/gate/backend/internal/postgres"
	problems "github.com/brawler2011/gate/backend/internal/problems"
	"github.com/brawler2011/gate/backend/internal/ratelimit"
	submissions "github.com/brawler2011/gate/backend/internal/submissions"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	handlers "github.com/brawler2011/gate/backend/internal/transport/rest/core"
	"github.com/brawler2011/gate/backend/pkg/email"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/pkg/storage"
	"github.com/brawler2011/gate/backend/tests/dbfixtures"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/ogen-go/ogen/validate"
	"github.com/stretchr/testify/suite"
)

type contextKey string

const (
	testUserHeaderKey contextKey = "test_user_id"
	testCookieKey     contextKey = "test_cookie"
)

func withTestUser(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, testUserHeaderKey, userID.String())
}

func withTestCookie(ctx context.Context, sessionID uuid.UUID) context.Context {
	return context.WithValue(ctx, testCookieKey, sessionID.String())
}

type testSecuritySource struct{}

func (testSecuritySource) CookieAuth(ctx context.Context, _ corev1.OperationName, req *http.Request) error {
	if sessionID, ok := ctx.Value(testCookieKey).(string); ok && sessionID != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
	}
	return nil
}

func (testSecuritySource) BearerAuth(_ context.Context, _ corev1.OperationName, _ *http.Request) error {
	return nil
}

type IntegrationTestSuite struct {
	suite.Suite
	ctx        context.Context
	dbPool     *pgxpool.Pool
	handler    http.Handler
	transport  *testTransport
	testServer *httptest.Server
	client     *corev1.Client

	usersRepo         *pgstore.UsersRepo
	contestsRepo      *pgstore.ContestsRepo
	organizationsRepo *pgstore.OrganizationsRepo
	teamsRepo         *pgstore.TeamsRepo
	problemsRepo      *pgstore.ProblemsRepo
	encoderErr        error
	storage           storage.Storage
	objectStore       *storage.S3Storage
	bucket            string
	problemDrafts     *pgstore.ProblemDraftsRepo
	booklets          *pgstore.BookletsRepo
	rateClock         *rateClock
	limiter           *ratelimit.Limiter
}

func (s *IntegrationTestSuite) getStatusCode(err error) int {
	if err == nil {
		return http.StatusOK
	}
	var problem *corev1.ProblemStatusCodeWithHeaders
	if errors.As(err, &problem) {
		return problem.StatusCode
	}
	var scErr *validate.UnexpectedStatusCodeError
	if errors.As(err, &scErr) {
		return scErr.StatusCode
	}
	return 0
}

// Separate suite instances allow parallel tests; testify's suite.Run shares one instance.
func TestIntegrationSuite(t *testing.T) {
	typ := reflect.TypeOf(&IntegrationTestSuite{})
	for i := range typ.NumMethod() {
		method := typ.Method(i)
		if !strings.HasPrefix(method.Name, "Test") {
			continue
		}
		if method.Type.NumIn() != 1 || method.Type.NumOut() != 0 {
			t.Errorf("%s has unsupported signature %s; expected func(*IntegrationTestSuite)", method.Name, method.Type)
			continue
		}
		runIsolated(t, method.Name, func(s *IntegrationTestSuite) {
			method.Func.Call([]reflect.Value{reflect.ValueOf(s)})
		})
	}
}

// runIsolated runs fn as a parallel subtest with its own database and app.
func runIsolated(t *testing.T, name string, fn func(*IntegrationTestSuite)) {
	t.Run(name, func(t *testing.T) {
		t.Parallel()
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Errorf("%s panicked: %v\n%s", name, recovered, debug.Stack())
			}
		}()
		s := new(IntegrationTestSuite)
		s.SetT(t)
		s.ctx = context.Background()
		s.dbPool = newTestDB(t)
		s.initApp()
		fn(s)
	})
}

func (s *IntegrationTestSuite) initApp() {
	s.rateClock = &rateClock{}
	s.limiter = ratelimit.New(newValkey(s.T()))
	s.limiter.KeyPrefix = uuid.New().String() + ":"
	s.usersRepo = pgstore.NewUsersRepo(s.dbPool)
	s.contestsRepo = pgstore.NewContestsRepo(s.dbPool)
	s.organizationsRepo = pgstore.NewOrganizationsRepo(s.dbPool)
	s.problemsRepo = pgstore.NewProblemsRepo(s.dbPool)
	s.teamsRepo = pgstore.NewTeamsRepo(s.dbPool)
	submissionsRepo := pgstore.NewSubmissionsRepo(s.dbPool)
	blogsRepo := pgstore.NewBlogsRepo(s.dbPool)
	tempStoragePath := s.T().TempDir()
	testStorage := storage.NewLocalStorage(tempStoragePath)
	s.storage = testStorage

	authRepo := pgstore.NewAuthRepo(s.dbPool)
	emailService := &email.LogEmailService{}

	usersUC := identity.NewUsersUseCase(s.usersRepo, pgstore.NewIdentityTransactions(s.dbPool), emailService)
	authUC := identity.NewAuthUseCase(s.usersRepo, authRepo, pgstore.NewIdentityTransactions(s.dbPool), emailService, s.limiter)
	packagesRepo := pgstore.NewPackagesRepo(s.dbPool)
	loader := pgstore.NewAccess(s.dbPool)
	quotas := problemsmodel.DraftQuotas{FileBytes: 1 << 20, TextBytes: 4 << 20, Files: 100, Tests: 100, Components: 100, Groups: 100}
	problemDrafts := pgstore.NewProblemDraftsRepo(s.dbPool, quotas)
	objectStore, bucket := newSeaweedBackedS3Storage(s.T())
	s.objectStore, s.bucket, s.problemDrafts = objectStore, bucket, problemDrafts
	packageContent := &problems.PackageContent{Repo: problemDrafts, Store: objectStore, Bucket: bucket}
	draftUC := &problems.DraftUseCase{DraftQuotas: quotas, Organizations: s.organizationsRepo, Templates: packagesRepo, PackageContent: packageContent, Repo: problemDrafts, Transactor: pgstore.NewProblemDraftTransactions(s.dbPool, quotas), Problems: s.problemsRepo, Access: loader, Store: objectStore, Bucket: bucket, TempDir: diskTempDir(s.T()), UploadTTL: time.Minute, BuildOptions: testBuildOptions(s.T()), Languages: testLanguages(s.T()), Typeset: dbfixtures.Typesetter(s.T())}
	encode := func(context.Context, string) ([]float32, error) {
		v := make([]float32, 768)
		v[0] = 1
		return v, s.encoderErr
	}
	problemsUC := problems.NewProblemsUseCase(s.problemsRepo, pgstore.NewProblemTransactions(s.dbPool), s.organizationsRepo, loader, packagesRepo, encode)
	packagesUC := &problems.PackageUseCase{Repo: packagesRepo, Content: packageContent, Access: loader}
	contestsUC := contests.NewContestsUseCase(s.contestsRepo, s.organizationsRepo, pgstore.NewContestCommandTransactions(s.dbPool), loader)
	submissionsUC := submissions.NewSubmissionsUseCase(submissionsRepo, s.contestsRepo, pgstore.NewSubmissionTransactions(s.dbPool), loader, submissions.OutputsStore{Store: objectStore, Bucket: bucket})
	notificationsRepo := pgstore.NewNotificationsRepo(s.dbPool)
	notificationsUC := notifications.NewNotificationsUseCase(notificationsRepo, s.usersRepo, emailService)
	contestsUC.SetNotificationsUC(notificationsUC)

	organizationsUC := organizations.NewOrganizationsUseCase(s.organizationsRepo, s.usersRepo, loader, pgstore.NewOrganizationTransactions(s.dbPool), notificationsUC)
	teamsUC := organizations.NewTeamsUseCase(s.teamsRepo, loader, pgstore.NewTeamTransactions(s.dbPool))
	invitationsUC := invitations.NewUseCase(pgstore.NewInvitationsRepo(s.dbPool), loader, pgstore.NewInvitationTransactions(s.dbPool), notificationsUC)
	blogsUC := blogs.NewBlogsUseCase(pgstore.NewBlogTransactions(s.dbPool), nil, "")

	avatarsUC := identity.NewAvatarsUseCase(s.usersRepo, pgstore.NewIdentityTransactions(s.dbPool), testStorage, "avatars")

	draftsUC := contests.NewDraftsUseCase(pgstore.NewDraftTransactions(s.dbPool), pgstore.NewDraftsRepo(s.dbPool), loader)

	announcementsRepo := pgstore.NewAnnouncementsRepo(s.dbPool)
	announcementsUC := contests.NewAnnouncementsUseCase(pgstore.NewContestEventsTransactions(s.dbPool), announcementsRepo, loader)
	clarificationsRepo := pgstore.NewClarificationsRepo(s.dbPool)
	clarificationsUC := contests.NewClarificationsUseCase(pgstore.NewContestEventsTransactions(s.dbPool), clarificationsRepo, loader)
	contestDetails := contests.NewDetailsReader(s.contestsRepo, packageContent, loader)
	s.booklets = pgstore.NewBookletsRepo(s.dbPool)

	coreServer := handlers.NewCoreServer(handlers.Services{
		Auth:              authUC,
		Users:             usersUC,
		UserReads:         s.usersRepo,
		Avatars:           avatarsUC,
		Organizations:     organizationsUC,
		Teams:             teamsUC,
		Invitations:       invitationsUC,
		Contests:          contestsUC,
		Access:            loader,
		ContestDetails:    contestDetails,
		Booklets:          &contests.Booklets{Store: s.booklets, Files: objectStore, Bucket: bucket, Access: loader},
		Drafts:            draftsUC,
		Announcements:     announcementsUC,
		Clarifications:    clarificationsUC,
		Problems:          problemsUC,
		ProblemDrafts:     draftUC,
		Packages:          packagesUC,
		Submissions:       submissionsUC,
		Notifications:     notificationsUC,
		NotificationReads: notificationsRepo,
		Blogs:             blogsUC,
		BlogReads:         blogsRepo,
		Permissions:       access.NewPermissions(loader),
	}, false)
	langs, err := sandbox.LoadConfig("../../../judge/langs.toml", sandbox.VariantMinimal)
	s.Require().NoError(err)
	coreServer.WithLanguages(langs)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server, err := handlers.NewHTTPHandler(coreServer, logger, s.limiter, 16<<20, int64(draftUC.BuildOptions.Limits.ObjectBytes))
	s.Require().NoError(err)

	apiKeysRepo := pgstore.NewAPIKeysRepo(s.dbPool)
	apiKeysUC := identity.NewAPIKeysUseCase(apiKeysRepo, pgstore.NewAPIKeyTransactions(s.dbPool), loader, apiKeysRepo)
	s.transport = &testTransport{}
	s.handler = middleware.RequestLoggerMiddleware(logger, func(r *http.Request) string {
		return "unmatched"
	})(
		middleware.AuthMiddleware(authUC, apiKeysUC, middleware.ResponseErrorHandler(logger))(
			s.testMiddleware(
				middleware.RateLimit(s.limiter, netip.MustParseAddr("192.0.2.254"), middleware.ResponseErrorHandler(logger))(server),
			),
		),
	)
	s.transport.handler = s.handler

	s.client, err = corev1.NewClient("http://test-server", testSecuritySource{}, corev1.WithClient(&http.Client{
		Transport: s.transport,
	}))
	s.Require().NoError(err)
}

type testTransport struct {
	handler      http.Handler
	lastResponse *http.Response
}

func (t *testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil && req.ContentLength == 0 {
		req.ContentLength = -1
	}
	if uid, ok := req.Context().Value(testUserHeaderKey).(string); ok && uid != "" {
		req.Header.Set("X-Test-User-ID", uid)
	}
	w := httptest.NewRecorder()
	t.handler.ServeHTTP(w, req)
	resp := w.Result()
	t.lastResponse = resp
	return resp, nil
}

func (s *IntegrationTestSuite) testMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userIDStr := r.Header.Get("X-Test-User-ID")
		if userIDStr != "" {
			uid, err := uuid.Parse(userIDStr)
			if err == nil {
				user, err := s.usersRepo.GetUserById(r.Context(), uid)
				if err == nil {
					ctx := accessmodel.WithUser(r.Context(), user)
					r = r.WithContext(ctx)
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
