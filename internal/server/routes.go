package server

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
)

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	A := s.requireAuth
	own := auth.PermPresentationOwn

	// Health & monitoring
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /metrics", s.requireMonitoring(s.handleMetrics))
	mux.HandleFunc("GET /api/v1/info", s.handleInfo)

	// Authentication
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.requireLogin(s.handleLogout))
	mux.HandleFunc("GET /api/v1/auth/me", s.handleMe)
	mux.HandleFunc("POST /api/v1/auth/mfa/verify", s.requireLogin(s.handleMFAVerify))
	mux.HandleFunc("POST /api/v1/auth/mfa/setup", s.requireLogin(s.handleMFASetup))
	mux.HandleFunc("POST /api/v1/auth/mfa/enable", s.requireLogin(s.handleMFAEnable))
	mux.HandleFunc("POST /api/v1/auth/mfa/disable", A("", s.handleMFADisable))
	mux.HandleFunc("POST /api/v1/auth/password", A("", s.handlePasswordChange))
	mux.HandleFunc("GET /api/v1/auth/oidc/login", s.handleOIDCLogin)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.handleOIDCCallback)

	// Presentations & slides
	mux.HandleFunc("GET /api/v1/slide-types", A(own, s.handleSlideTypes))
	mux.HandleFunc("GET /api/v1/presentations", A(own, s.handleListPresentations))
	mux.HandleFunc("POST /api/v1/presentations", A(own, s.handleCreatePresentation))
	mux.HandleFunc("POST /api/v1/presentations/import", A(own, s.handleImportPresentation))
	mux.HandleFunc("GET /api/v1/presentations/{id}", A(own, s.handleGetPresentation))
	mux.HandleFunc("PUT /api/v1/presentations/{id}", A(own, s.handleUpdatePresentation))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}", A(own, s.handleDeletePresentation))
	mux.HandleFunc("POST /api/v1/presentations/{id}/duplicate", A(own, s.handleDuplicatePresentation))
	mux.HandleFunc("GET /api/v1/presentations/{id}/export", A(own, s.handleExportPresentation))
	mux.HandleFunc("POST /api/v1/presentations/{id}/slides", A(own, s.handleCreateSlide))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/slides/{sid}", A(own, s.handleUpdateSlide))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/slides/{sid}", A(own, s.handleDeleteSlide))
	mux.HandleFunc("POST /api/v1/presentations/{id}/slides/{sid}/duplicate", A(own, s.handleDuplicateSlide))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/order", A(own, s.handleReorderSlides))

	// Templates & generators ("slides → questions", "conversation → slides")
	mux.HandleFunc("GET /api/v1/templates", A(own, s.handleTemplates))
	mux.HandleFunc("POST /api/v1/templates/{key}/use", A(own, s.handleUseTemplate))
	mux.HandleFunc("POST /api/v1/generate/outline", A(own, s.handleGenerateOutline))
	mux.HandleFunc("POST /api/v1/generate/pptx", A(own, s.handleGeneratePPTX))
	mux.HandleFunc("POST /api/v1/generate/conversation", A(own, s.handleGenerateConversation))

	// Themes & assets
	mux.HandleFunc("GET /api/v1/themes", A(auth.PermThemeOwn, s.handleListThemes))
	mux.HandleFunc("POST /api/v1/themes", A(auth.PermThemeOwn, s.handleCreateTheme))
	mux.HandleFunc("PUT /api/v1/themes/{id}", A(auth.PermThemeOwn, s.handleUpdateTheme))
	mux.HandleFunc("DELETE /api/v1/themes/{id}", A(auth.PermThemeOwn, s.handleDeleteTheme))
	mux.HandleFunc("GET /api/v1/assets", A(own, s.handleListAssets))
	mux.HandleFunc("POST /api/v1/assets", A(own, s.handleUploadAsset))
	mux.HandleFunc("DELETE /api/v1/assets/{id}", A(own, s.handleDeleteAsset))
	mux.HandleFunc("GET /api/v1/assets/{id}", s.handleGetAsset) // public: shown to audiences

	// Live sessions (presenter)
	mux.HandleFunc("POST /api/v1/presentations/{id}/sessions", A(own, s.handleStartSession))
	mux.HandleFunc("GET /api/v1/sessions", A("", s.handleListSessions))
	mux.HandleFunc("GET /api/v1/sessions/{id}", A("", s.handleGetSession))
	mux.HandleFunc("DELETE /api/v1/sessions/{id}", A(own, s.handleDeleteSession))
	mux.HandleFunc("POST /api/v1/sessions/{id}/control", A(own, s.handleControl))
	mux.HandleFunc("POST /api/v1/sessions/{id}/end", A(own, s.handleEndSession))
	mux.HandleFunc("GET /api/v1/sessions/{id}/stream", A(own, s.handlePresenterStream))
	mux.HandleFunc("GET /api/v1/sessions/{id}/results", A("", s.handleSessionResults))
	mux.HandleFunc("GET /api/v1/sessions/{id}/export", A("", s.handleSessionExport))
	mux.HandleFunc("POST /api/v1/sessions/{id}/to-slides", A(own, s.handleSessionToSlides))

	// Audience (no login — ever)
	mux.HandleFunc("GET /api/v1/join/{code}", s.handleJoinInfo)
	mux.HandleFunc("POST /api/v1/join/{code}", s.handleJoin)
	mux.HandleFunc("GET /api/v1/join/{code}/stream", s.handleAudienceStream)
	mux.HandleFunc("GET /api/v1/join/{code}/state", s.handleAudienceState)
	mux.HandleFunc("GET /api/v1/join/{code}/me", s.handleAudienceMe)
	mux.HandleFunc("GET /api/v1/join/{code}/deck", s.handleAudienceDeck)
	mux.HandleFunc("POST /api/v1/join/{code}/answer", s.handleAnswer)
	mux.HandleFunc("POST /api/v1/join/{code}/questions", s.handleAsk)
	mux.HandleFunc("POST /api/v1/join/{code}/questions/{qid}/upvote", s.handleUpvote)
	mux.HandleFunc("POST /api/v1/join/{code}/react", s.handleReact)
	mux.HandleFunc("POST /api/v1/join/{code}/nickname", s.handleNickname)

	// Administration
	mux.HandleFunc("GET /api/v1/admin/users", A(auth.PermUserManage, s.handleListUsers))
	mux.HandleFunc("POST /api/v1/admin/users", A(auth.PermUserManage, s.handleCreateUser))
	mux.HandleFunc("PUT /api/v1/admin/users/{id}", A(auth.PermUserManage, s.handleUpdateUser))
	mux.HandleFunc("DELETE /api/v1/admin/users/{id}", A(auth.PermUserManage, s.handleDeleteUser))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/reset-mfa", A(auth.PermUserManage, s.handleResetMFA))
	mux.HandleFunc("GET /api/v1/admin/audit", A(auth.PermAuditRead, s.handleAudit))
	mux.HandleFunc("GET /api/v1/admin/audit/verify", A(auth.PermAuditRead, s.handleAuditVerify))
	mux.HandleFunc("GET /api/v1/admin/overview", s.requireMonitoring(s.handleOverview))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no such endpoint")
	})
	mux.HandleFunc("/", s.handleWeb)

	return s.securityHeaders(s.observe(s.authenticate(recordPattern(mux))))
}

// handleWeb serves the embedded single-page app. Unknown paths fall back to
// index.html so client-side routes (/j/123456, /edit/…) work on reload.
func (s *Server) handleWeb(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.web == nil {
		http.Error(w, "web UI not built (run `make web`)", http.StatusNotFound)
		return
	}
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if p != "" && !strings.Contains(p, "..") {
		if b, err := fs.ReadFile(s.web, p); err == nil {
			if strings.HasPrefix(p, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			http.ServeContent(w, r, path.Base(p), time.Time{}, bytes.NewReader(b))
			return
		}
		if strings.HasPrefix(p, "assets/") || path.Ext(p) != "" {
			http.NotFound(w, r)
			return
		}
	}
	b, err := fs.ReadFile(s.web, "index.html")
	if err != nil {
		http.Error(w, "web UI not built (run `make web`)", http.StatusNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}
