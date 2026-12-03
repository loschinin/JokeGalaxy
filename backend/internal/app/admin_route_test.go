package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminPageRequiresAdminRole(t *testing.T) {
	frontendDist := t.TempDir()
	if err := os.WriteFile(filepath.Join(frontendDist, "index.html"), []byte("admin app"), 0o600); err != nil {
		t.Fatalf("write SPA entrypoint: %v", err)
	}
	server, err := New(Config{JWTSecret: "test-secret", FrontendDist: frontendDist})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	defer server.Close()
	server.users[1] = User{ID: 1, Username: "Пользователь", Role: "user"}
	server.users[2] = User{ID: 2, Username: "Администратор", Role: "admin"}

	for _, path := range []string{"/admin", "/admin/", "/admin/import"} {
		t.Run(path, func(t *testing.T) {
			for _, test := range []struct {
				name   string
				userID int64
				want   int
			}{
				{name: "anonymous", want: http.StatusSeeOther},
				{name: "regular user", userID: 1, want: http.StatusSeeOther},
				{name: "admin", userID: 2, want: http.StatusOK},
			} {
				t.Run(test.name, func(t *testing.T) {
					request := httptest.NewRequest(http.MethodGet, path, nil)
					if test.userID > 0 {
						request.AddCookie(&http.Cookie{Name: "jg_session", Value: server.signToken(server.users[test.userID])})
					}
					response := httptest.NewRecorder()
					server.Handler().ServeHTTP(response, request)
					if response.Code != test.want {
						t.Fatalf("status = %d, want %d; body: %s", response.Code, test.want, response.Body.String())
					}
					if test.want == http.StatusSeeOther && response.Header().Get("Location") != "/" {
						t.Errorf("redirect location = %q, want /", response.Header().Get("Location"))
					}
					if test.want == http.StatusOK && !strings.Contains(response.Body.String(), "admin app") {
						t.Errorf("admin did not receive the SPA entrypoint: %q", response.Body.String())
					}
				})
			}
		})
	}
}
