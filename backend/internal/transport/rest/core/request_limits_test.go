package core

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/ratelimit"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
)

type bodyLimitHandler struct {
	corev1.UnimplementedHandler
	calls int
	bytes int64
}

func (*bodyLimitHandler) NewError(ctx context.Context, err error) *corev1.ProblemStatusCodeWithHeaders {
	return middleware.NewProblem(ctx, err)
}

func (h *bodyLimitHandler) Login(context.Context, *corev1.LoginRequestModel) (*corev1.AuthResponseModelHeaders, error) {
	h.calls++
	return nil, pkg.ErrConflict
}

func (h *bodyLimitHandler) AdminSetPassword(context.Context, *corev1.AdminSetPasswordRequestModel, corev1.AdminSetPasswordParams) error {
	h.calls++
	return pkg.ErrConflict
}

func (h *bodyLimitHandler) UploadAvatar(_ context.Context, req *corev1.UploadAvatarReq, _ corev1.UploadAvatarParams) (*corev1.UploadAvatarOK, error) {
	h.calls++
	n, err := io.Copy(io.Discard, req.Avatar.File)
	h.bytes = n
	if err != nil {
		return nil, fmt.Errorf("read avatar: %w", err)
	}
	return nil, pkg.ErrConflict
}

type countedBody struct {
	io.Reader
	read int
}

func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err //nolint:wrapcheck // Preserve io.EOF and reader errors while counting bytes.
}

func (*countedBody) Close() error { return nil }

func limitedHTTPHandler(t *testing.T, handler corev1.Handler, limits map[corev1.OperationName]int64) http.Handler {
	t.Helper()
	onError := middleware.ResponseErrorHandler(slog.New(slog.NewTextHandler(io.Discard, nil)))
	server, err := corev1.NewServer(handler, middleware.NewSecurityHandler(DefaultRequestBodyLimit, limits, nil), corev1.WithErrorHandler(onError), corev1.WithMaxMultipartMemory(1024))
	require.NoError(t, err)
	return server
}

func TestJSONRequestBodyBoundaries(t *testing.T) {
	const jsonBody = `{"identifier":"alice","password":"secret"}`
	for _, unknownLength := range []bool{false, true} {
		for _, size := range []int{DefaultRequestBodyLimit - 1, DefaultRequestBodyLimit, DefaultRequestBodyLimit + 1, 3 << 20} {
			t.Run(fmt.Sprintf("unknown=%t/size=%d", unknownLength, size), func(t *testing.T) {
				stub := &bodyLimitHandler{}
				handler := limitedHTTPHandler(t, stub, nil)
				body := &countedBody{Reader: strings.NewReader(jsonBody + strings.Repeat(" ", size-len(jsonBody)))}
				req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
				req.Body, req.ContentLength = body, int64(size)
				if unknownLength {
					req.ContentLength = -1
					req.TransferEncoding = []string{"chunked"}
				}
				req.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, req)
				if size <= DefaultRequestBodyLimit {
					require.Equal(t, http.StatusConflict, rr.Code, rr.Body.String())
					require.Equal(t, 1, stub.calls)
				} else {
					require.Equal(t, http.StatusRequestEntityTooLarge, rr.Code, rr.Body.String())
					require.Zero(t, stub.calls)
					if !unknownLength {
						require.Zero(t, body.read)
					}
				}
				require.LessOrEqual(t, body.read, DefaultRequestBodyLimit+1)
			})
		}
	}
}

func TestProtectedRequestsRejectBeforeReading(t *testing.T) {
	for _, tc := range []struct {
		path string
		user accessmodel.User
		want int
	}{
		{path: "/admin/users/alice/set-password", user: accessmodel.Guest, want: http.StatusUnauthorized},
		{path: "/admin/users/alice/set-password", user: accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleUser}, want: http.StatusForbidden},
		{path: "/users/alice/avatar", user: accessmodel.Guest, want: http.StatusUnauthorized},
		{path: "/problem-imports", user: accessmodel.Guest, want: http.StatusUnauthorized},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.path, tc.want), func(t *testing.T) {
			stub := &bodyLimitHandler{}
			body := &countedBody{Reader: strings.NewReader("malformed body")}
			req := httptest.NewRequest(http.MethodPost, tc.path, nil)
			req = req.WithContext(accessmodel.WithUser(req.Context(), tc.user))
			req.Body, req.ContentLength = body, -1
			rr := httptest.NewRecorder()
			limitedHTTPHandler(t, stub, nil).ServeHTTP(rr, req)
			require.Equal(t, tc.want, rr.Code, rr.Body.String())
			require.Zero(t, body.read)
			require.Zero(t, stub.calls)
		})
	}
}

func TestAdminRequestBodyLimit(t *testing.T) {
	for _, unknownLength := range []bool{false, true} {
		for _, user := range []accessmodel.User{accessmodel.Guest, {Id: uuid.New(), Role: accessmodel.UserRoleAdmin}} {
			stub := &bodyLimitHandler{}
			req := httptest.NewRequest(http.MethodPost, "/admin/users/alice/set-password", strings.NewReader(`{"password":"`+strings.Repeat("x", 3<<20)+`"}`))
			req = req.WithContext(accessmodel.WithUser(req.Context(), user))
			body := &countedBody{Reader: req.Body}
			req.Body = body
			if unknownLength {
				req.ContentLength = -1
			}
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			limitedHTTPHandler(t, stub, nil).ServeHTTP(rr, req)
			want := http.StatusRequestEntityTooLarge
			if unknownLength && user.IsGuest() {
				want = http.StatusUnauthorized
			}
			require.Equal(t, want, rr.Code, rr.Body.String())
			require.Zero(t, stub.calls)
			if user.IsGuest() || !unknownLength {
				require.Zero(t, body.read)
			}
			require.LessOrEqual(t, body.read, DefaultRequestBodyLimit+1)
		}
	}
}

func TestMultipartTotalBodyLimit(t *testing.T) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("avatar", "avatar.png")
	require.NoError(t, err)
	_, err = io.WriteString(part, strings.Repeat("x", DefaultRequestBodyLimit+1))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	for _, unknownLength := range []bool{false, true} {
		for _, overLimit := range []bool{false, true} {
			t.Run(fmt.Sprintf("unknown=%t/over=%t", unknownLength, overLimit), func(t *testing.T) {
				stub := &bodyLimitHandler{}
				limit := int64(buf.Len())
				if overLimit {
					limit--
				}
				body := &countedBody{Reader: bytes.NewReader(buf.Bytes())}
				req := httptest.NewRequest(http.MethodPost, "/users/alice/avatar", nil)
				req = req.WithContext(accessmodel.WithUser(req.Context(), accessmodel.User{Id: uuid.New(), Username: "alice", Role: accessmodel.UserRoleUser}))
				req.Body, req.ContentLength = body, int64(buf.Len())
				if unknownLength {
					req.ContentLength = -1
				}
				req.Header.Set("Content-Type", writer.FormDataContentType())
				rr := httptest.NewRecorder()
				limitedHTTPHandler(t, stub, map[corev1.OperationName]int64{corev1.UploadAvatarOperation: limit}).ServeHTTP(rr, req)
				if overLimit {
					require.Equal(t, http.StatusRequestEntityTooLarge, rr.Code, rr.Body.String())
					require.Zero(t, stub.calls)
				} else {
					require.Equal(t, http.StatusConflict, rr.Code, rr.Body.String())
					require.EqualValues(t, DefaultRequestBodyLimit+1, stub.bytes)
				}
				require.LessOrEqual(t, int64(body.read), limit+1)
			})
		}
	}
}

func TestRequestLimitRouting(t *testing.T) {
	for _, tc := range []struct {
		method, path, pattern string
		size                  int64
		status                int
	}{
		{http.MethodPost, "/admin/users/private-name/set-password", "/admin/users/{username}/set-password", 12, http.StatusUnauthorized},
		{http.MethodPut, "/problems/private-name/draft", "/problems/{id}/draft", 513, http.StatusRequestEntityTooLarge},
		{http.MethodPost, "/auth/login", "/auth/login", DefaultRequestBodyLimit + 1, http.StatusRequestEntityTooLarge},
		{http.MethodPost, "/private-name", "unmatched", DefaultRequestBodyLimit + 1, http.StatusNotFound},
		{http.MethodGet, "/auth/login", "unmatched", -1, http.StatusMethodNotAllowed},
	} {
		t.Run(tc.path+http.StatusText(tc.status), func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, nil))
			server, err := NewHTTPHandler(&bodyLimitHandler{}, logger, nil, 512, 1<<20)
			require.NoError(t, err)
			mux := http.NewServeMux()
			mux.Handle("/api/", http.StripPrefix("/api", server))
			handler := middleware.RequestLoggerMiddleware(logger, func(*http.Request) string { return "unmatched" })(mux)
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, "/api"+tc.path, nil)
			body := &countedBody{Reader: strings.NewReader("invalid body")}
			req.Body, req.ContentLength = body, tc.size
			handler.ServeHTTP(rr, req)
			require.Equal(t, tc.status, rr.Code, rr.Body.String())
			require.Zero(t, body.read)
			require.Contains(t, buf.String(), `"route":"`+tc.pattern+`"`)
			require.NotContains(t, buf.String(), "private-name")
			if tc.status == http.StatusUnauthorized {
				require.Contains(t, rr.Body.String(), string(pkg.CodeUnauthenticated))
				require.NotContains(t, rr.Body.String(), "security")
			}
		})
	}
}

func TestSubmissionQuotaBeforeDecode(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	limiter := ratelimit.New(nil)
	server, err := NewHTTPHandler(&bodyLimitHandler{}, logger, limiter, 512, 1<<20)
	require.NoError(t, err)
	handler := middleware.RateLimit(limiter, "", middleware.ResponseErrorHandler(logger))(server)
	ctx := accessmodel.WithUser(t.Context(), accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleUser})
	query := "?problem_id=" + uuid.New().String() + "&contest_id=" + uuid.New().String()
	for pair := range 31 {
		for _, endpoint := range []struct{ path, contentType string }{
			{"/submissions" + query + "&language=python3", "application/json"},
			{"/submissions/outputs" + query, "multipart/form-data; boundary=test"},
		} {
			body := &countedBody{Reader: strings.NewReader("{")}
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, endpoint.path, body)
			req.Header.Set("Content-Type", endpoint.contentType)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if pair < 30 {
				require.Equal(t, http.StatusBadRequest, rr.Code)
				require.Positive(t, body.read)
				continue
			}
			require.Equal(t, http.StatusTooManyRequests, rr.Code)
			require.NotEmpty(t, rr.Header().Get("Retry-After"))
			require.Zero(t, body.read)
		}
	}
}
