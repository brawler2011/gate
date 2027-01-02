package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/config"
	access "github.com/brawler2011/gate/backend/internal/access"
	blogs "github.com/brawler2011/gate/backend/internal/blogs"
	contests "github.com/brawler2011/gate/backend/internal/contests"
	identity "github.com/brawler2011/gate/backend/internal/identity"
	"github.com/brawler2011/gate/backend/internal/integrity"
	"github.com/brawler2011/gate/backend/internal/invitations"
	judging "github.com/brawler2011/gate/backend/internal/judging"
	notifications "github.com/brawler2011/gate/backend/internal/notifications"
	organizations "github.com/brawler2011/gate/backend/internal/organizations"
	pgstore "github.com/brawler2011/gate/backend/internal/postgres"
	problems "github.com/brawler2011/gate/backend/internal/problems"
	"github.com/brawler2011/gate/backend/internal/problems/builder"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/internal/ratelimit"
	submissions "github.com/brawler2011/gate/backend/internal/submissions"
	apidocs "github.com/brawler2011/gate/backend/internal/transport/docs"
	"github.com/brawler2011/gate/backend/internal/transport/mcp"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	handlers "github.com/brawler2011/gate/backend/internal/transport/rest/core"
	wsobserver "github.com/brawler2011/gate/backend/internal/transport/ws/observer"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/calibration"
	"github.com/brawler2011/gate/backend/pkg/diskcache"
	"github.com/brawler2011/gate/backend/pkg/email"
	"github.com/brawler2011/gate/backend/pkg/encoder"
	"github.com/brawler2011/gate/backend/pkg/hostcheck"
	"github.com/brawler2011/gate/backend/pkg/logging"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/pkg/storage"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/sync/errgroup"
)

const serviceShutdownTimeout = 5 * time.Second

const (
	defaultS3ObjectBucket = "problem-objects"
	defaultS3Region       = "us-east-1"
	defaultS3AvatarBucket = "avatars"
	defaultS3BlogBucket   = "blog-images"
)

type appService struct {
	name  string
	start func(ctx context.Context) error
	stop  func(ctx context.Context) error
}

func newHTTPService(name string, server *http.Server) appService {
	return appService{
		name: name,
		start: func(context.Context) error {
			if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("http server ListenAndServe: %w", err)
			}
			return nil
		},
		stop: func(ctx context.Context) error {
			if err := server.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("http server Shutdown: %w", err)
			}
			return nil
		},
	}
}

func runApp(configFile, envFile string, mode config.Mode) error {
	cfg, err := loadConfig(configFile, envFile, mode)
	if err != nil {
		return err
	}

	if level, err := logging.ParseLevel(cfg.LogLevel); err == nil {
		logLevel.Set(level)
	}

	logger := slog.Default().With(slog.String("mode", string(mode)))
	slog.SetDefault(logger)

	logger.Info("connecting to postgres")
	pool, err := pkg.NewPostgresDB(cfg.Secrets.PostgresDSN.Value())
	if err != nil {
		return err
	}
	defer pool.Close()
	logger.Info("successfully connected to postgres")

	store := storage.NewS3Storage(storage.S3Config{
		Endpoint:  cfg.Storage.S3Endpoint,
		AccessKey: cfg.Secrets.S3AccessKey.Value(),
		SecretKey: cfg.Secrets.S3SecretKey.Value(),
		Region:    defaultS3Region,
	})
	if err := store.EnsureBucket(context.Background(), defaultS3ObjectBucket); err != nil {
		return err
	}
	logger.Info("successfully initialized S3 storage client")

	if err := os.MkdirAll(cfg.Problems.WorkDir, 0700); err != nil {
		return fmt.Errorf("create problem work directory: %w", err)
	}

	typesetClient, err := sandbox.NewClient(cfg.Typeset.HTTPURL, &http.Client{})
	if err != nil {
		return fmt.Errorf("initialize typeset client: %w", err)
	}
	shared := sharedDeps{cfg: cfg, logger: logger, pool: pool, store: store, problemDrafts: pgstore.NewProblemDraftsRepo(pool, cfg.Problems.Draft), typeset: sandbox.NewTypesetter(typesetClient, cfg.Problems.Limits.Typeset)}

	var services []appService
	var languages *sandbox.Config
	var localReady func() (bool, []string)
	if mode.Worker() {
		sandboxClient, err := sandbox.NewClient(cfg.GoJudge.HTTPURL, &http.Client{})
		if err != nil {
			return fmt.Errorf("initialize sandbox client: %w", err)
		}

		imageCtx, cancelImage := context.WithTimeout(context.Background(), time.Minute)
		judgeImage, err := sandbox.ReadImage(imageCtx, sandboxClient)
		cancelImage()
		if err != nil {
			return err
		}
		logger.Info("read judge image manifest", slog.String("judge_image_digest", judgeImage.Identity.Digest))
		languages = judgeImage.Config
		workers, ready, err := workerServices(shared, sandboxClient, judgeImage)
		if err != nil {
			return err
		}
		localReady = ready
		services = append(services, workers...)
		if !mode.API() {
			services = append(services, newHTTPService("worker server", &http.Server{Addr: cfg.HTTP.Address, Handler: workerHandler(ready), ReadHeaderTimeout: 10 * time.Second, ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError)}))
		}
	}
	if mode.API() {
		if !mode.Worker() {
			languages, err = sandbox.LoadManifest(cfg.Judge.ManifestDir)
			if err != nil {
				return err
			}
		}
		client, err := ratelimit.OpenValkey(cfg.Valkey.Address, cfg.Secrets.ValkeyPassword.Value())
		if err != nil {
			return err
		}
		defer client.Close()
		api, err := apiServices(shared, languages, ratelimit.New(client), localReady)
		if err != nil {
			return err
		}
		services = append(services, api...)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return runServices(ctx, logger, services)
}

type sharedDeps struct {
	cfg           config.Config
	logger        *slog.Logger
	pool          *pgxpool.Pool
	store         *storage.S3Storage
	problemDrafts *pgstore.ProblemDraftsRepo
	typeset       *sandbox.Typesetter
}

// The returned ready reports whether the worker takes judging and build jobs.
func workerServices(d sharedDeps, sandboxClient *sandbox.Client, judgeImage sandbox.Image) ([]appService, func() (bool, []string), error) {
	problemPolicy := d.cfg.Problems
	fileTransport, err := sandbox.NewFileTransport(d.cfg.GoJudge.HTTPURL, &http.Client{Timeout: problemPolicy.UploadTTL})
	if err != nil {
		return nil, nil, err
	}

	cache, err := diskcache.Open(filepath.Join(problemPolicy.WorkDir, "cache"), int64(problemPolicy.CacheBytes))
	if err != nil {
		return nil, nil, err
	}
	parallelism, err := d.cfg.Parallelism()
	if err != nil {
		return nil, nil, err
	}
	d.logger.Info("go-judge parallelism", slog.Int("parallelism", parallelism), slog.String("judge_mode", string(d.cfg.Judge.Mode)))
	status := func() (bool, []string) { return true, nil }
	var gate interface {
		WaitReady(ctx context.Context) bool
		Admit(ctx context.Context) bool
	} = hostcheck.Open{}
	var hostMonitor *hostcheck.Monitor
	if d.cfg.Judge.Mode == config.JudgeStrict {
		cores, err := d.cfg.Judge.Cores()
		if err != nil {
			return nil, nil, err
		}
		host := hostcheck.Host{Sys: "/sys", Proc: "/proc", Interrupts: func(ctx context.Context) ([]byte, error) { return sandboxClient.ReadFile(ctx, "/proc/interrupts") }}
		calHost := calibration.Host{Sandbox: sandbox.NewSandbox(sandboxClient, judgeImage.Config), Files: fileTransport, Compile: problemPolicy.Limits.Compile, Cores: cores}
		hostMonitor = &hostcheck.Monitor{Host: host, Cores: cores, Probes: sandboxClient.Probes, Logger: d.logger}
		hostMonitor.Calibrate = func(ctx context.Context) []string {
			if reasons := calHost.Calibrate(ctx); len(reasons) > 0 {
				return reasons
			}
			d.logger.InfoContext(ctx, "strict judging calibrated", "cpus", cores)
			return nil
		}
		status, gate = hostMonitor.Status, hostMonitor
	}
	programs := sandbox.NewProgramCache(cache, sandboxClient, fileTransport, judgeImage)
	pipeline := &builder.Pipeline{Repo: d.problemDrafts, Store: d.store, Bucket: defaultS3ObjectBucket, TempDir: problemPolicy.WorkDir, Client: sandboxClient, Typeset: d.typeset, Files: fileTransport, Languages: judgeImage.Config, Programs: programs, Parallelism: parallelism, Strict: d.cfg.Judge.Mode == config.JudgeStrict, Logger: logging.WithComponent(d.logger, "problem_builder")}
	buildWorker := &builder.Worker{Pipeline: pipeline, Parallelism: problemPolicy.Parallelism, Lease: problemPolicy.Lease, Poll: problemPolicy.Poll, Gate: gate}
	problemGC := &builder.GC{Repo: d.problemDrafts, Store: d.store, Bucket: defaultS3ObjectBucket, TempDir: problemPolicy.WorkDir, ObjectRetention: problemPolicy.ObjectRetention, BuildRetention: problemPolicy.BuildRetention, PackageRetention: problemPolicy.PackageRetention, Interval: problemPolicy.GCInterval, Logger: logging.WithComponent(d.logger, "problem_gc")}

	integrityWorker := &integrity.Worker{
		Queue: pgstore.NewIntegrityRepo(d.pool), Poll: problemPolicy.Poll,
		Client: &integrity.Client{URL: d.cfg.IntegrityURL, HTTP: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}, ValidateReport: handlers.ValidateIntegrityReport},
		Logger: logging.WithComponent(d.logger, "integrity_worker"),
	}

	bookletWake := make(chan struct{}, 1)
	bookletWorker := &contests.BookletWorker{Queue: pgstore.NewBookletsRepo(d.pool), Statements: &problems.PackageContent{Repo: d.problemDrafts, Store: d.store, Bucket: defaultS3ObjectBucket},
		Typeset: d.typeset, Store: d.store, Bucket: defaultS3ObjectBucket, Lease: problemPolicy.Limits.Typeset.Wall + time.Minute, MaxAttempts: problemPolicy.Attempts,
		Poll: problemPolicy.Poll, Wake: bookletWake, Logger: logging.WithComponent(d.logger, "booklet_worker")}
	wakeBooklets := func() {
		select {
		case bookletWake <- struct{}{}:
		default:
		}
	}

	judgeJobs := pgstore.NewJudgeJobs(d.pool)
	judgeTransactions := pgstore.NewJudgeTransactions(d.pool)
	packageJudge := &judging.PackageJudge{Client: sandboxClient, Files: fileTransport, Languages: judgeImage.Config, Programs: programs, Limits: problemPolicy.Limits, WorkDir: sandbox.SharedDir{Local: problemPolicy.WorkDir, Sandbox: d.cfg.GoJudge.WorkDir}, Logger: logging.WithComponent(d.logger, "package_judge")}
	judgeUC := judging.NewJudgeUseCase(judgeJobs, judgeTransactions, pgstore.NewSubmissionsRepo(d.pool),
		&judging.PackageLoader{Store: d.store, Bucket: defaultS3ObjectBucket, Cache: cache, Packages: d.problemDrafts, Limits: problemPolicy.Limits},
		packageJudge, pgstore.NewNotifier(d.pool))
	wake := make(chan struct{}, d.cfg.Judge.Workers)
	judgeWorker := &judging.Worker{Jobs: judgeJobs, Judge: judgeUC, Workers: d.cfg.Judge.Workers, Gate: gate, Wake: wake, Logger: logging.WithComponent(d.logger, "judge_worker")}
	wakeWorkers := func(n int) {
		for range n {
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	}
	judgeRecovery := judging.NewJudgeRecovery(
		judgeJobs,
		judgeTransactions,
		judging.DefaultMaxJobAttempts,
		judging.DefaultRecoveryBatchSize,
		judging.DefaultRecoveryInterval,
	)

	services := []appService{
		{name: "problem build worker", start: buildWorker.Run},
		{name: "problem object GC", start: problemGC.Run},
		{name: "booklet worker", start: bookletWorker.Run},
		{name: "integrity worker", start: integrityWorker.Run},
		{name: "booklet listener", start: func(ctx context.Context) error {
			return pgstore.Listen(ctx, d.pool, pgstore.BookletsChannel, wakeBooklets, func(*pgconn.Notification) { wakeBooklets() })
		}},
		{name: "judge worker", start: judgeWorker.Run},
		{name: "judge job listener", start: func(ctx context.Context) error {
			return pgstore.Listen(ctx, d.pool, pgstore.JudgeJobsChannel,
				func() { wakeWorkers(d.cfg.Judge.Workers) }, func(*pgconn.Notification) { wakeWorkers(1) })
		}},
		{name: "judge recovery worker", start: func(ctx context.Context) error {
			judgeRecovery.Start(ctx)
			return nil
		}},
	}
	if hostMonitor != nil {
		services = append(services, appService{name: "judging host monitor", start: hostMonitor.Run})
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "unknown"
	}
	heartbeatWake := make(chan struct{}, 1)
	if hostMonitor != nil {
		hostMonitor.OnChange = func() {
			select {
			case heartbeatWake <- struct{}{}:
			default:
			}
		}
	}
	workerHeartbeat := &judging.WorkerHeartbeat{
		Store:            pgstore.NewWorkersRepo(d.pool),
		ID:               uuid.New(),
		Hostname:         hostname,
		Mode:             string(d.cfg.Judge.Mode),
		JudgeImageDigest: judgeImage.Identity.Digest,
		Concurrency:      int32(d.cfg.Judge.Workers), // #nosec G115 -- validated worker count
		Status:           status,
		Wake:             heartbeatWake,
		Logger:           logging.WithComponent(d.logger, "worker_heartbeat"),
	}
	services = append(services, appService{name: "worker heartbeat", start: workerHeartbeat.Run})
	return services, status, nil
}

func workerHandler(ready func() (bool, []string)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","message":"Worker is running"}`))
	})
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		ok, reasons := ready()
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ready": ok, "reasons": reasons})
	})
	return mux
}

func apiReadyHandler(localReady func() (bool, []string), checkDB func(context.Context) (bool, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ok := false
		if localReady != nil {
			ok, _ = localReady()
		}
		if !ok {
			if dbOK, err := checkDB(r.Context()); err == nil {
				ok = dbOK
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"ready": ok})
	}
}

func apiServices(d sharedDeps, languages *sandbox.Config, limiter *ratelimit.Limiter, localReady func() (bool, []string)) ([]appService, error) {
	cfg, logger, pool, store := d.cfg, d.logger, d.pool, d.store

	usersRepo := pgstore.NewUsersRepo(pool)
	orgsRepo := pgstore.NewOrganizationsRepo(pool)
	teamsRepo := pgstore.NewTeamsRepo(pool)
	enc := encoder.New(cfg.EncoderURL)
	problemsRepo := pgstore.NewProblemsRepo(pool)
	contestsRepo := pgstore.NewContestsRepo(pool)
	blogsRepo := pgstore.NewBlogsRepo(pool)
	submissionsRepo := pgstore.NewSubmissionsRepo(pool)
	packagesRepo := pgstore.NewPackagesRepo(pool)
	notificationsRepo := pgstore.NewNotificationsRepo(pool)
	announcementsRepo := pgstore.NewAnnouncementsRepo(pool)
	clarificationsRepo := pgstore.NewClarificationsRepo(pool)
	logger.Info("successfully initialized repositories")

	for bucket, name := range map[string]string{
		defaultS3AvatarBucket: "avatar",
		defaultS3BlogBucket:   "blog",
	} {
		if err := store.EnsureBucket(context.Background(), bucket); err != nil {
			return nil, fmt.Errorf("ensure %s bucket %q: %w", name, bucket, err)
		}
	}

	authRepo := pgstore.NewAuthRepo(pool)
	apiKeysRepo := pgstore.NewAPIKeysRepo(pool)
	emailService := email.NewEmailService(cfg.Email.Provider == config.EmailProviderResend, cfg.Secrets.ResendAPIKey.Value(), cfg.Email.From, cfg.Email.AppBaseURL)

	usersUC := identity.NewUsersUseCase(usersRepo, pgstore.NewIdentityTransactions(pool), emailService)
	authUC := identity.NewAuthUseCase(usersRepo, authRepo, pgstore.NewIdentityTransactions(pool), emailService, limiter)
	notificationsUC := notifications.NewNotificationsUseCase(notificationsRepo, usersRepo, emailService)

	avatarsUC := identity.NewAvatarsUseCase(usersRepo, pgstore.NewIdentityTransactions(pool), store, defaultS3AvatarBucket)
	accessLoader := pgstore.NewAccess(pool)
	apiKeysUC := identity.NewAPIKeysUseCase(apiKeysRepo, pgstore.NewAPIKeyTransactions(pool), accessLoader, apiKeysRepo)
	contestsUC := contests.NewContestsUseCase(contestsRepo, pgstore.NewContestCommandTransactions(pool), accessLoader)
	contestsUC.SetNotificationsUC(notificationsUC)
	integrityUC := &integrity.Service{
		Access: accessLoader, Reads: pgstore.NewIntegrityRepo(pool),
		Transactions: pgstore.NewIntegrityTransactions(pool), Enabled: cfg.IntegrityURL != "",
	}

	blogsUC := blogs.NewBlogsUseCase(pgstore.NewBlogTransactions(pool), store, defaultS3BlogBucket)
	orgsUC := organizations.NewOrganizationsUseCase(orgsRepo, accessLoader, pgstore.NewOrganizationTransactions(pool), notificationsUC)
	teamsUC := organizations.NewTeamsUseCase(teamsRepo, accessLoader, pgstore.NewTeamTransactions(pool))
	invitationsUC := invitations.NewUseCase(pgstore.NewInvitationsRepo(pool), accessLoader, pgstore.NewInvitationTransactions(pool), notificationsUC)
	submissionsUC := submissions.NewSubmissionsUseCase(submissionsRepo, contestsRepo, pgstore.NewSubmissionTransactions(pool), accessLoader, submissions.OutputsStore{Store: store, Bucket: defaultS3ObjectBucket})
	draftsUC := contests.NewDraftsUseCase(pgstore.NewDraftTransactions(pool), pgstore.NewDraftsRepo(pool), accessLoader)
	announcementsUC := contests.NewAnnouncementsUseCase(pgstore.NewContestEventsTransactions(pool), announcementsRepo, accessLoader)
	clarificationsUC := contests.NewClarificationsUseCase(pgstore.NewContestEventsTransactions(pool), clarificationsRepo, accessLoader)
	logger.Info("successfully initialized use cases")

	problemPolicy := cfg.Problems
	problemDrafts := d.problemDrafts
	objectStore := store
	buildOptions := problemsmodel.BuildOptions{Languages: languages.Langs, Limits: problemPolicy.Limits, MaxAttempts: problemPolicy.Attempts, Duration: problemPolicy.Duration, Lease: problemPolicy.Lease}
	draftUC := &problems.DraftUseCase{DraftQuotas: problemPolicy.Draft, Organizations: orgsRepo, Templates: packagesRepo, Repo: problemDrafts, Transactor: pgstore.NewProblemDraftTransactions(pool, problemPolicy.Draft), Problems: problemsRepo, Access: accessLoader, Store: objectStore, Bucket: defaultS3ObjectBucket, TempDir: problemPolicy.WorkDir, UploadTTL: problemPolicy.UploadTTL, BuildOptions: buildOptions, Languages: languages, Typeset: d.typeset}
	packageContent := &problems.PackageContent{Repo: problemDrafts, Store: objectStore, Bucket: defaultS3ObjectBucket}
	draftUC.PackageContent = packageContent
	problemsUC := problems.NewProblemsUseCase(problemsRepo, pgstore.NewProblemTransactions(pool), orgsRepo, accessLoader, packagesRepo, enc.Embed)
	packagesUC := &problems.PackageUseCase{Repo: packagesRepo, Content: packageContent, Access: accessLoader}
	contestDetails := contests.NewDetailsReader(contestsRepo, packageContent, accessLoader)
	booklets := &contests.Booklets{Store: pgstore.NewBookletsRepo(pool), Files: objectStore, Bucket: defaultS3ObjectBucket, Access: accessLoader}

	observerHub := wsobserver.NewHub(contestsRepo)
	contestsObserverHub := wsobserver.NewContestsHub()
	importsObserverHub := wsobserver.NewImportsHub()
	feed := &wsobserver.Feed{Hub: observerHub, Contests: contestsObserverHub, Imports: importsObserverHub, Records: struct {
		*pgstore.SubmissionsRepo
		*pgstore.AnnouncementsRepo
		*pgstore.ClarificationsRepo
	}{submissionsRepo, announcementsRepo, clarificationsRepo}}
	httpLogger := logging.WithComponent(logger, "http")
	onError := middleware.ResponseErrorHandler(httpLogger)
	authenticate := middleware.AuthMiddleware(authUC, apiKeysUC, onError)
	observer := wsobserver.NewObserver(observerHub, contestsObserverHub, importsObserverHub, authenticate, authUC, accessLoader, draftUC).WithAPIKeyValidator(apiKeysUC)

	publicMux := http.NewServeMux()
	publicMux.Handle("/ws/", observer.Handler())

	workersRepo := pgstore.NewWorkersRepo(pool)
	coreServer := handlers.NewCoreServer(handlers.Services{
		Auth:              authUC,
		APIKeys:           apiKeysUC,
		Users:             usersUC,
		UserReads:         usersRepo,
		Avatars:           avatarsUC,
		Organizations:     orgsUC,
		Teams:             teamsUC,
		Invitations:       invitationsUC,
		Contests:          contestsUC,
		ContestDetails:    contestDetails,
		Booklets:          booklets,
		Integrity:         integrityUC,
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
		Permissions:       access.NewPermissions(accessLoader),
		SystemStatus:      workersRepo,
	}, cfg.HTTP.SecureCookies).WithLanguages(languages)

	apiServer, err := handlers.NewHTTPHandler(coreServer, httpLogger, limiter, int64(problemPolicy.RequestBytes), int64(problemPolicy.Limits.ObjectBytes))
	if err != nil {
		return nil, fmt.Errorf("create core api server: %w", err)
	}

	rateLimit := middleware.RateLimit(limiter, cfg.HTTP.TrustedProxy, onError)
	apiHandler := authenticate(rateLimit(apiServer))
	mcpHandler := mcp.NewHandler(mcp.Services{
		Drafts: draftUC, Problems: problemsUC, Organizations: orgsUC, Contests: contestsUC, Details: contestDetails,
		Languages: languages, Quotas: problemPolicy.Draft, RequestBytes: int64(problemPolicy.RequestBytes), AppBaseURL: cfg.Email.AppBaseURL,
	})
	publicMux.Handle("/mcp", middleware.APIKeyOnly(apiKeysUC, onError, rateLimit(mcpHandler)))

	docsHandler := apidocs.NewHandler()
	publicMux.Handle("/api/docs", docsHandler)
	publicMux.Handle("/api/docs/", docsHandler)
	publicMux.Handle("/api/", http.StripPrefix("/api", apiHandler))
	publicMux.Handle("/health", apiHandler)
	publicMux.HandleFunc("GET /ready", apiReadyHandler(localReady, workersRepo.HasReadyWorker))
	publicMux.Handle("/", spaHandler("dist"))

	publicServer := &http.Server{
		Addr: cfg.HTTP.Address,
		Handler: middleware.RequestLoggerMiddleware(httpLogger, func(r *http.Request) string {
			switch r.URL.Path {
			case "/health", "/ready", "/mcp":
				return r.URL.Path
			}
			if r.URL.Path == "/api/docs" || strings.HasPrefix(r.URL.Path, "/api/docs/") {
				return "/api/docs"
			}
			if strings.HasPrefix(r.URL.Path, "/ws/") {
				return "/ws/*"
			}
			return "unmatched"
		})(publicMux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       problemPolicy.UploadTTL,
		ErrorLog:          slog.NewLogLogger(httpLogger.Handler(), slog.LevelError),
	}

	services := []appService{
		{name: "problem embeddings", start: problemsUC.RunIndexer},
		{name: "observer access listener", start: func(ctx context.Context) error {
			return pgstore.ListenAccess(ctx, pool,
				func(ready bool) {
					observer.AccessReady(ready)
					contestsUC.ScoreboardCacheReady(ready)
				},
				func(target string) {
					observer.Invalidate(target)
					contestsUC.InvalidateScoreboard(target)
				},
			)
		}},
		{name: "event listener", start: func(ctx context.Context) error {
			return pgstore.Listen(ctx, pool, pgstore.EventsChannel, feed.Resync,
				func(n *pgconn.Notification) { feed.Handle(ctx, n.Payload) })
		}},
		{name: "session cleanup worker", start: func(ctx context.Context) error {
			sessionLogger := logging.WithComponent(logger, "session_cleanup")
			ticker := time.NewTicker(10 * time.Minute)
			defer ticker.Stop()

			if err := authUC.CleanupExpiredSessions(ctx); err != nil && ctx.Err() == nil {
				sessionLogger.ErrorContext(ctx, "failed to cleanup expired sessions", "error", err)
			}

			for {
				select {
				case <-ctx.Done():
					return nil
				case <-ticker.C:
					if err := authUC.CleanupExpiredSessions(ctx); err != nil && ctx.Err() == nil {
						sessionLogger.ErrorContext(ctx, "failed to cleanup expired sessions", "error", err)
					}
				}
			}
		}},
		{name: "system testing", start: func(ctx context.Context) error {
			sysTestLogger := logging.WithComponent(logger, "system_testing")
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				if n, err := judging.SystemTest(ctx, pgstore.NewJudgeTransactions(pool)); err != nil && ctx.Err() == nil {
					sysTestLogger.ErrorContext(ctx, "system testing failed", "error", err)
				} else if n > 0 {
					sysTestLogger.InfoContext(ctx, "system testing started", "submissions", n)
				}
				select {
				case <-ctx.Done():
					return nil
				case <-ticker.C:
				}
			}
		}},
		newHTTPService("public server", publicServer),
	}
	return services, nil
}

// writeJudgeArgs lets the go-judge container start with the flags the worker's config implies.
func writeJudgeArgs(configFile, envFile, path string) error {
	cfg, err := loadConfig(configFile, envFile, config.ModeWorker)
	if err != nil {
		return err
	}
	args, err := cfg.GoJudgeArgs()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(strings.Join(args, " ")), 0o600); err != nil {
		return fmt.Errorf("write go-judge args: %w", err)
	}
	return nil
}

func runSweepOrphans(configFile, envFile string, dryRun bool) error {
	cfg, err := loadConfig(configFile, envFile, config.ModeWorker)
	if err != nil {
		return err
	}
	if level, err := logging.ParseLevel(cfg.LogLevel); err == nil {
		logLevel.Set(level)
	}
	logger := logging.Component("problem_gc")
	pool, err := pkg.NewPostgresDB(cfg.Secrets.PostgresDSN.Value())
	if err != nil {
		return err
	}
	defer pool.Close()

	store := storage.NewS3Storage(storage.S3Config{
		Endpoint:  cfg.Storage.S3Endpoint,
		AccessKey: cfg.Secrets.S3AccessKey.Value(),
		SecretKey: cfg.Secrets.S3SecretKey.Value(),
		Region:    defaultS3Region,
	})
	gc := &builder.GC{
		Logger:          logger,
		Repo:            pgstore.NewProblemDraftsRepo(pool, cfg.Problems.Draft),
		Store:           store,
		Bucket:          defaultS3ObjectBucket,
		ObjectRetention: cfg.Problems.ObjectRetention,
	}
	report, err := gc.SweepOrphans(context.Background(), dryRun)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(os.Stdout, "orphan sweep finished: dry_run=%t scanned=%d candidates=%d orphans=%d deleted=%d\n",
		report.DryRun, report.Scanned, report.Candidates, len(report.Orphans), report.Deleted)
	return nil
}

func loadConfig(configFile, envFile string, mode config.Mode) (config.Config, error) {
	if envFile != "" {
		if err := godotenv.Load(envFile); err != nil {
			return config.Config{}, fmt.Errorf("load env file %s: %w", envFile, err)
		}
	}
	return config.Load(configFile, mode)
}

func runServices(ctx context.Context, logger *slog.Logger, services []appService) error {
	g, runCtx := errgroup.WithContext(ctx)
	shutdownErrCh := make(chan error, 1)

	for _, svc := range services {
		svc := svc
		g.Go(func() error {
			logger.Info("starting service", slog.String("service", svc.name))
			if err := svc.start(runCtx); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("%s: %w", svc.name, err)
			}
			return nil
		})
	}

	go func() {
		<-runCtx.Done()
		if errors.Is(ctx.Err(), context.Canceled) {
			logger.Info("shutdown signal received")
		}
		shutdownErrCh <- stopServices(logger, services)
	}()

	runErr := g.Wait()
	shutdownErr := <-shutdownErrCh

	logger.Info("shutdown complete")
	return errors.Join(runErr, shutdownErr)
}

func stopServices(logger *slog.Logger, services []appService) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), serviceShutdownTimeout)
	defer cancel()

	var shutdownErrs []error
	for i := len(services) - 1; i >= 0; i-- {
		svc := services[i]
		if svc.stop == nil {
			continue
		}
		logger.Info("stopping service", slog.String("service", svc.name))
		if err := svc.stop(shutdownCtx); err != nil && !errors.Is(err, context.Canceled) {
			shutdownErrs = append(shutdownErrs, fmt.Errorf("%s: %w", svc.name, err))
		}
	}

	return errors.Join(shutdownErrs...)
}
