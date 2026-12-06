package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/store"
)

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	s.mux = mux
	p := func(perm auth.Permission, h http.HandlerFunc) http.HandlerFunc { return s.requirePerm(perm, h) }
	full := func(h http.HandlerFunc) http.HandlerFunc { return s.requireAuth(authFull, h) }
	pre := func(h http.HandlerFunc) http.HandlerFunc { return s.requireAuth(authPreMFA, h) }

	// Health, monitoring, overview.
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	mux.HandleFunc("GET /theme.css", s.handleThemeCSS)
	mux.HandleFunc("GET /api/v1/info", s.handleInfo)
	mux.HandleFunc("GET /api/v1/themes", s.handleThemes)
	mux.HandleFunc("GET /api/v1/qr/{code}", s.handleQR)
	mux.HandleFunc("GET /media/{id}", s.handleMedia)
	mux.HandleFunc("GET /art/bg/{file}", s.handleBackgroundPicture)
	mux.HandleFunc("GET /art/bg/thumb/{file}", s.handleBackgroundPicture)

	// Participants: no login, ever.
	mux.HandleFunc("POST /api/v1/join", s.handleJoin)
	mux.HandleFunc("POST /api/v1/join/qr", s.handleJoinQR)
	mux.HandleFunc("POST /api/v1/qr", s.handleQRImage)
	mux.HandleFunc("GET /api/v1/live/{code}/stream", s.withParticipantSource(s.handleParticipantStream))
	mux.HandleFunc("GET /api/v1/live/{code}/state", s.withParticipant(s.handleState))
	mux.HandleFunc("GET /api/v1/live/{code}/me", s.withParticipant(s.handleMine))
	mux.HandleFunc("POST /api/v1/live/{code}/respond", s.withParticipant(s.handleRespond))
	mux.HandleFunc("POST /api/v1/live/{code}/countdown", s.withParticipant(s.handleCountdown))
	mux.HandleFunc("POST /api/v1/live/{code}/ahead", s.withParticipant(s.handleAhead))
	mux.HandleFunc("POST /api/v1/live/{code}/nickname", s.withParticipant(s.handleNickname))
	mux.HandleFunc("POST /api/v1/live/{code}/avatar", s.withParticipant(s.handleAvatar))
	mux.HandleFunc("POST /api/v1/live/{code}/questions", s.withParticipant(s.handleAsk))
	mux.HandleFunc("POST /api/v1/live/{code}/questions/{qid}/vote", s.withParticipant(s.handleUpvote))
	mux.HandleFunc("POST /api/v1/live/{code}/react", s.withParticipant(s.handleReact))
	mux.HandleFunc("POST /api/v1/live/{code}/team", s.withParticipant(s.handleTeam))
	mux.HandleFunc("GET /api/v1/live/{code}/ws", s.withParticipantSource(s.handleParticipantWS))
	// Exam mode: participant sign-in for presentations with participant_access "sso".
	mux.HandleFunc("GET /api/v1/access/{code}", s.handleParticipantAccess)
	mux.HandleFunc("GET /api/v1/participant/sso/start", s.handleParticipantSSOStart)
	mux.HandleFunc("GET /api/v1/live/{code}/export", s.withParticipant(s.handleParticipantExport))
	mux.HandleFunc("GET /api/v1/live/{code}/schedule", s.withParticipant(s.handleParticipantSchedule))
	// Reminder recipients' links (signed token, no cookie).
	mux.HandleFunc("GET /api/v1/schedule/calendar.ics", s.handleRecipientCalendar)
	mux.HandleFunc("POST /api/v1/schedule/unsubscribe", s.handleUnsubscribe)

	// Phone remote control (signed remote link, no cookie).
	mux.HandleFunc("GET /api/v1/remote", s.withRemote(s.handleRemoteState))
	mux.HandleFunc("GET /api/v1/remote/stream", s.withRemoteStream(s.handleRemoteStream))
	mux.HandleFunc("GET /api/v1/remote/ws", s.withRemoteStream(s.handleRemoteWS))
	mux.HandleFunc("POST /api/v1/remote/control", s.withRemote(s.handleRemoteControl))
	mux.HandleFunc("POST /api/v1/remote/projector", s.withRemote(s.handleRemoteProjector))
	mux.HandleFunc("GET /api/v1/remote/slides", s.withRemote(s.handleRemoteSlides))
	mux.HandleFunc("GET /api/v1/remote/followup", s.withRemote(s.handleRemoteFollowUpInfo))
	mux.HandleFunc("POST /api/v1/remote/followup", s.withRemote(s.handleRemoteFollowUp))

	// Embed links and integrations (signed embed link, no cookie).
	mux.HandleFunc("GET /api/v1/embed", s.withEmbed(s.handleEmbedState))
	mux.HandleFunc("GET /api/v1/embed/stream", s.withEmbedStream(s.handleEmbedStream))
	mux.HandleFunc("GET /api/v1/embed/ws", s.withEmbedStream(s.handleEmbedWS))
	mux.HandleFunc("GET /embed", s.handleEmbedPage)
	mux.HandleFunc("GET /embed/{rest...}", s.handleEmbedPage)
	mux.HandleFunc("GET /integrations/{path...}", s.handleIntegrationFile)
	// Add-in and add-on status probe (public, CORS, no credentials).
	mux.HandleFunc("GET /api/v1/integrations/status", s.handleIntegrationStatus)
	mux.HandleFunc("OPTIONS /api/v1/integrations/status", s.handleIntegrationStatus)

	// LMS integration (LTI 1.3, see lti*.go). Platform-facing endpoints:
	// login initiation, launch, the tool's keys and dynamic registration.
	mux.HandleFunc("GET /lti/login", s.handleLTILogin)
	mux.HandleFunc("POST /lti/login", s.handleLTILogin)
	mux.HandleFunc("POST /lti/launch", s.handleLTILaunch)
	mux.HandleFunc("GET /lti/relogin", s.handleLTIRelogin)
	mux.HandleFunc("GET /lti/jwks", s.handleLTIJWKS)
	mux.HandleFunc("GET /.well-known/jwks.json", s.handleLTIJWKS)
	mux.HandleFunc("GET /lti/register", s.handleLTIRegister)
	mux.HandleFunc("GET /lti/register.js", s.handleLTIRegisterJS)
	// The web app's LTI views (launch tickets and context tokens, no cookies).
	mux.HandleFunc("POST /api/v1/lti/session", s.handleLTISession)
	mux.HandleFunc("POST /api/v1/lti/signin", s.handleLTISignin)
	mux.HandleFunc("GET /api/v1/lti/presentations", s.withLTIContext(s.handleLTIPresentations))
	mux.HandleFunc("POST /api/v1/lti/bind", s.withLTIContext(s.handleLTIBind))
	mux.HandleFunc("POST /api/v1/lti/deeplink", s.withLTIContext(s.handleLTIDeepLink))
	mux.HandleFunc("POST /api/v1/lti/handoff", s.withLTIContext(s.handleLTIHandoff))
	// Result sharing links (token in the X-Share-Token header, no cookie).
	mux.HandleFunc("GET /api/v1/shared/results", s.handleSharedResults)
	mux.HandleFunc("GET /api/v1/shared/results/pdf", s.handleSharedResultsPDF)
	mux.HandleFunc("GET /s/{token}", s.handleSharePage)

	// Operator authentication.
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("GET /api/v1/auth/oidc/start", s.handleOIDCStart)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.handleOIDCCallback)
	mux.HandleFunc("GET /api/v1/auth/saml/metadata", s.handleSAMLMetadata)
	mux.HandleFunc("GET /api/v1/auth/saml/start", s.handleSAMLStart)
	mux.HandleFunc("POST /api/v1/auth/saml/acs", s.handleSAMLACS)
	mux.HandleFunc("GET /api/v1/auth/me", pre(s.handleMe))
	mux.HandleFunc("POST /api/v1/auth/logout", pre(s.handleLogout))
	mux.HandleFunc("POST /api/v1/auth/mfa/verify", pre(s.handleMFAVerify))
	mux.HandleFunc("POST /api/v1/auth/mfa/setup", pre(s.handleMFASetup))
	mux.HandleFunc("POST /api/v1/auth/mfa/enable", pre(s.handleMFAEnable))
	mux.HandleFunc("POST /api/v1/auth/mfa/disable", full(s.handleMFADisable))
	mux.HandleFunc("POST /api/v1/auth/password", full(s.handlePassword))
	mux.HandleFunc("PUT /api/v1/auth/appearance", full(s.handleAppearance))
	mux.HandleFunc("PUT /api/v1/auth/tour", full(s.handleTour))
	mux.HandleFunc("GET /api/v1/auth/signins", full(s.handleSignIns))
	mux.HandleFunc("POST /api/v1/auth/password/forgot", s.handleForgotPassword)
	mux.HandleFunc("POST /api/v1/auth/password/reset", s.handleResetPassword)

	// Presentations (ownership checked per request).
	mux.HandleFunc("GET /api/v1/presentations", p(auth.PermPresentationReadOwn, s.handleListPresentations))
	mux.HandleFunc("POST /api/v1/presentations", p(auth.PermPresentationCreate, s.handleCreatePresentation))
	mux.HandleFunc("POST /api/v1/presentations/import", p(auth.PermPresentationCreate, s.handleImport))
	mux.HandleFunc("GET /api/v1/presentations/{id}", full(s.handleGetPresentation))
	mux.HandleFunc("PUT /api/v1/presentations/{id}", full(s.handleUpdatePresentation))
	mux.HandleFunc("PATCH /api/v1/presentations/{id}", full(s.handlePatchPresentation))
	mux.HandleFunc("GET /api/v1/presentations/{id}/presence", full(s.handlePresenceSnapshot))
	mux.HandleFunc("POST /api/v1/presentations/{id}/presence", full(s.handlePresenceBeat))
	mux.HandleFunc("GET /api/v1/presentations/{id}/presence/stream", full(s.handlePresenceStream))
	mux.HandleFunc("GET /api/v1/presentations/{id}/presence/ws", full(s.handlePresenceWS))
	mux.HandleFunc("POST /api/v1/presentations/{id}/publish", full(s.handlePublishTemplate))
	mux.HandleFunc("GET /api/v1/presentations/{id}/versions", full(s.handleListVersions))
	mux.HandleFunc("POST /api/v1/presentations/{id}/versions", full(s.handleCreateVersion))
	mux.HandleFunc("GET /api/v1/presentations/{id}/versions/{vid}", full(s.handleGetVersion))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/versions/{vid}", full(s.handleRenameVersion))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/versions/{vid}", full(s.handleDeleteVersion))
	mux.HandleFunc("GET /api/v1/presentations/{id}/versions/{vid}/compare", full(s.handleCompareVersion))
	mux.HandleFunc("POST /api/v1/presentations/{id}/versions/{vid}/restore", full(s.handleRestoreVersion))
	mux.HandleFunc("GET /api/v1/presentations/{id}/slides/{sid}/history", full(s.handleSlideHistory))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}", full(s.handleDeletePresentation))
	mux.HandleFunc("POST /api/v1/presentations/{id}/duplicate", p(auth.PermPresentationCreate, s.handleDuplicate))
	mux.HandleFunc("GET /api/v1/presentations/{id}/document", full(s.handleExportDocument))
	mux.HandleFunc("GET /api/v1/presentations/{id}/live", full(s.handleLiveSnapshot))
	mux.HandleFunc("GET /api/v1/presentations/{id}/live/stream", full(s.handlePresenterStream))
	mux.HandleFunc("POST /api/v1/presentations/{id}/live", full(s.handleControl))
	mux.HandleFunc("GET /api/v1/presentations/{id}/live/ws", full(s.handlePresenterWS))
	mux.HandleFunc("POST /api/v1/presentations/{id}/live/followup", full(s.handleFollowUp))
	// Links between presentations (see links.go).
	mux.HandleFunc("POST /api/v1/presentations/{id}/live/enter", full(s.handleLinkEnter))
	mux.HandleFunc("POST /api/v1/presentations/{id}/live/leave", full(s.handleLinkLeave))
	mux.HandleFunc("POST /api/v1/links/resolve", p(auth.PermPresentationReadOwn, s.handleResolveLinks))
	mux.HandleFunc("POST /api/v1/links/chain", p(auth.PermPresentationReadOwn, s.handleChainCheck))
	mux.HandleFunc("POST /api/v1/presentations/{id}/projector", full(s.handleProjector))
	// Rehearsal and demo runs (node-local sandbox, rehearsal.go).
	mux.HandleFunc("POST /api/v1/presentations/{id}/rehearsals", full(s.handleStartRehearsal))
	mux.HandleFunc("GET /api/v1/rehearsal", full(s.handleRehearsalSettings))
	mux.HandleFunc("GET /api/v1/rehearsals", full(s.handleListRehearsals))
	mux.HandleFunc("GET /api/v1/rehearsals/{rid}/live", full(s.handleRehearsalSnapshot))
	mux.HandleFunc("GET /api/v1/rehearsals/{rid}/live/stream", full(s.handleRehearsalStream))
	mux.HandleFunc("GET /api/v1/rehearsals/{rid}/live/ws", full(s.handleRehearsalWS))
	mux.HandleFunc("POST /api/v1/rehearsals/{rid}/live", full(s.handleRehearsalControl))
	mux.HandleFunc("POST /api/v1/rehearsals/{rid}/projector", full(s.handleRehearsalProjector))
	mux.HandleFunc("POST /api/v1/rehearsals/{rid}/qa", full(s.handleRehearsalQA))
	mux.HandleFunc("POST /api/v1/rehearsals/{rid}/sim", full(s.handleRehearsalSim))
	mux.HandleFunc("DELETE /api/v1/rehearsals/{rid}", full(s.handleEndRehearsal))
	mux.HandleFunc("POST /api/v1/presentations/{id}/remote", full(s.handleRemoteCreate))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/remote", full(s.handleRemoteRevoke))
	mux.HandleFunc("POST /api/v1/presentations/{id}/embed", full(s.handleEmbedCreate))
	// Join code and QR join link (present access, see joincode.go).
	mux.HandleFunc("GET /api/v1/presentations/{id}/join", full(s.handleJoinInfo))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/join/code", full(s.handleSetCode))
	mux.HandleFunc("POST /api/v1/presentations/{id}/join/qr", full(s.handleRotateQR))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/embed", full(s.handleEmbedRevoke))
	mux.HandleFunc("GET /api/v1/presentations/{id}/result-links", full(s.handleListResultShares))
	mux.HandleFunc("POST /api/v1/presentations/{id}/result-links", full(s.handleCreateResultShare))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/result-links/{sid}", full(s.handleRevokeResultShare))
	// Q&A moderation (moderate access: owner, editor, co-owner, moderator).
	mux.HandleFunc("GET /api/v1/presentations/{id}/qa", full(s.handleQASnapshot))
	mux.HandleFunc("POST /api/v1/presentations/{id}/qa", full(s.handleQAAction))
	mux.HandleFunc("GET /api/v1/presentations/{id}/qa/stream", full(s.handleQAStream))
	mux.HandleFunc("GET /api/v1/presentations/{id}/qa/ws", full(s.handleQAWS))
	mux.HandleFunc("GET /api/v1/presentations/{id}/qa/assignees", full(s.handleQAAssignees))
	mux.HandleFunc("GET /api/v1/presentations/{id}/qa/followup", full(s.handleQAFollowup))
	// Co-host console (cohost.go).
	mux.HandleFunc("GET /api/v1/presentations/{id}/cohost", full(s.handleCohostSnapshot))
	mux.HandleFunc("POST /api/v1/presentations/{id}/cohost", full(s.handleCohostControl))
	mux.HandleFunc("GET /api/v1/presentations/{id}/cohost/stream", full(s.handleCohostStream))
	mux.HandleFunc("GET /api/v1/presentations/{id}/cohost/ws", full(s.handleCohostWS))
	mux.HandleFunc("POST /api/v1/presentations/{id}/cohost/presence", full(s.handleCohostPresence))
	mux.HandleFunc("GET /api/v1/presentations/{id}/qa/followup/export/{format}", full(s.handleQAFollowupExport))
	// LMS links and grade passback (present access).
	mux.HandleFunc("GET /api/v1/presentations/{id}/lti", full(s.handleLTIStatus))
	mux.HandleFunc("POST /api/v1/presentations/{id}/lti/grades", full(s.handleLTISendGrades))
	mux.HandleFunc("POST /api/v1/presentations/{id}/lti/grades/retry", full(s.handleLTIRetryGrades))
	mux.HandleFunc("GET /api/v1/presentations/{id}/lti/roster", full(s.handleLTIRoster))
	mux.HandleFunc("GET /api/v1/presentations/{id}/results", full(s.handleResults))
	mux.HandleFunc("GET /api/v1/presentations/{id}/results/export/{format}", full(s.handleExportResults))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/results", full(s.handleEraseResults))
	mux.HandleFunc("POST /api/v1/presentations/{id}/recap", full(s.handleRecap))
	mux.HandleFunc("POST /api/v1/presentations/{id}/ai/summary", full(s.handleAISummary))
	mux.HandleFunc("POST /api/v1/presentations/{id}/ai/followups", full(s.handleAIFollowUps))
	mux.HandleFunc("GET /api/v1/presentations/{id}/analytics", full(s.handleAnalytics))
	mux.HandleFunc("GET /api/v1/presentations/{id}/analytics/compare", full(s.handleAnalyticsCompare))
	mux.HandleFunc("GET /api/v1/presentations/{id}/analytics/trend", full(s.handleAnalyticsTrend))
	mux.HandleFunc("GET /api/v1/presentations/{id}/analytics/export/{format}", full(s.handleAnalyticsExport))
	mux.HandleFunc("GET /api/v1/presentations/{id}/breakdown/options", full(s.handleBreakdownOptions))
	mux.HandleFunc("GET /api/v1/presentations/{id}/breakdown", full(s.handleBreakdown))
	mux.HandleFunc("GET /api/v1/presentations/{id}/breakdown/export/{format}", full(s.handleBreakdownExport))
	mux.HandleFunc("POST /api/v1/presentations/{id}/live/breakdown", full(s.handleScreenBreakdown))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/live/breakdown", full(s.handleScreenBreakdown))
	mux.HandleFunc("GET /api/v1/presentations/{id}/insights", full(s.handleInsights))
	mux.HandleFunc("GET /api/v1/presentations/{id}/insights/export/{format}", full(s.handleInsightsExport))
	mux.HandleFunc("GET /api/v1/presentations/{id}/reports", full(s.handleListReports))
	mux.HandleFunc("POST /api/v1/presentations/{id}/reports", full(s.handleCreateReport))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/reports/{rid}", full(s.handleUpdateReport))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/reports/{rid}", full(s.handleDeleteReport))
	mux.HandleFunc("POST /api/v1/presentations/{id}/reports/build", full(s.handleBuildReport))
	mux.HandleFunc("GET /api/v1/presentations/{id}/reports/{rid}/download", full(s.handleDownloadReport))
	// Scheduled and recurring sessions (schedule.go, scheduler.go).
	mux.HandleFunc("GET /api/v1/presentations/{id}/schedule", full(s.handleGetSchedule))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/schedule", full(s.handlePutSchedule))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/schedule", full(s.handleDeleteSchedule))
	mux.HandleFunc("POST /api/v1/presentations/{id}/schedule/pause", full(s.handlePauseSchedule))
	mux.HandleFunc("POST /api/v1/presentations/{id}/schedule/resume", full(s.handlePauseSchedule))
	mux.HandleFunc("POST /api/v1/presentations/{id}/schedule/occurrences/{key}/skip", full(s.handleSkipOccurrence))
	mux.HandleFunc("POST /api/v1/presentations/{id}/schedule/occurrences/{key}/restore", full(s.handleSkipOccurrence))
	mux.HandleFunc("GET /api/v1/presentations/{id}/schedule/calendar.ics", full(s.handleScheduleICS))
	mux.HandleFunc("GET /api/v1/presentations/{id}/schedule/recipients", full(s.handleListRecipients))
	mux.HandleFunc("POST /api/v1/presentations/{id}/schedule/recipients", full(s.handleAddRecipients))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/schedule/recipients/{rid}", full(s.handleDeleteRecipient))
	// Every run the caller may see results of (runs.go).
	mux.HandleFunc("GET /api/v1/sessions", p(auth.PermResultsOwn, s.handleListRuns))
	mux.HandleFunc("POST /api/v1/presentations/{id}/sessions", full(s.handleNewRun))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/sessions/{sid}", full(s.handleUpdateRun))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/folder", full(s.handleMovePresentation))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/tags", full(s.handleSetTags))
	mux.HandleFunc("GET /api/v1/presentations/{id}/permissions", full(s.handlePermissions))
	mux.HandleFunc("GET /api/v1/presentations/{id}/access", full(s.handleListAccess))
	mux.HandleFunc("POST /api/v1/presentations/{id}/access", full(s.handleGrantAccess))
	mux.HandleFunc("POST /api/v1/presentations/{id}/access/bulk", full(s.handleBulkGrantAccess))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/access/{user}", full(s.handleUpdateAccess))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/access/{user}", full(s.handleRevokeAccess))
	mux.HandleFunc("POST /api/v1/presentations/{id}/access/groups", full(s.handleGrantGroupAccess))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/access/groups/{gid}", full(s.handleUpdateGroupAccess))
	mux.HandleFunc("DELETE /api/v1/presentations/{id}/access/groups/{gid}", full(s.handleRevokeGroupAccess))
	mux.HandleFunc("GET /api/v1/groups/search", p(auth.PermPresentationWriteOwn, s.handleGroupSearch))
	mux.HandleFunc("GET /api/v1/users/search", p(auth.PermPresentationWriteOwn, s.handleUserSearch))
	mux.HandleFunc("GET /api/v1/templates", full(s.handleTemplates))
	mux.HandleFunc("GET /api/v1/gallery", p(auth.PermPresentationCreate, s.handleListGallery))
	mux.HandleFunc("POST /api/v1/gallery/{tid}/use", p(auth.PermPresentationCreate, s.handleUseTemplate))
	mux.HandleFunc("PUT /api/v1/gallery/{tid}", p(auth.PermTemplateManage, s.handleFeatureTemplate))
	mux.HandleFunc("DELETE /api/v1/gallery/{tid}", full(s.handleUnpublishTemplate))

	// Content catalogue (access per item, see catalogue.go).
	pc := func(h http.HandlerFunc) http.HandlerFunc { return p(auth.PermPresentationCreate, h) }
	mux.HandleFunc("GET /api/v1/catalogue", pc(s.handleSearchCatalogue))
	mux.HandleFunc("GET /api/v1/catalogue/export", pc(s.handleExportCatalogue))
	mux.HandleFunc("POST /api/v1/catalogue/import", pc(s.handleImportCatalogue))
	mux.HandleFunc("POST /api/v1/catalogue/starter", pc(s.handleAddStarterContent))
	mux.HandleFunc("DELETE /api/v1/catalogue/starter", pc(s.handleRemoveStarterContent))
	mux.HandleFunc("GET /api/v1/catalogue/{cid}", pc(s.handleGetCatalogue))
	mux.HandleFunc("PUT /api/v1/catalogue/{cid}", pc(s.handleUpdateCatalogue))
	mux.HandleFunc("DELETE /api/v1/catalogue/{cid}", pc(s.handleDeleteCatalogue))
	mux.HandleFunc("POST /api/v1/catalogue/{cid}/status", pc(s.handleCatalogueStatus))
	mux.HandleFunc("GET /api/v1/catalogue/{cid}/versions/{v}", pc(s.handleGetCatalogueVersion))
	mux.HandleFunc("GET /api/v1/catalogue/{cid}/stats", pc(s.handleCatalogueStats))
	mux.HandleFunc("POST /api/v1/catalogue/{cid}/use", pc(s.handleUseCatalogueTemplate))
	mux.HandleFunc("POST /api/v1/presentations/{id}/catalogue", pc(s.handleSaveToCatalogue))
	mux.HandleFunc("POST /api/v1/presentations/{id}/catalogue/insert", pc(s.handleInsertCatalogue))
	mux.HandleFunc("GET /api/v1/presentations/{id}/catalogue/updates", full(s.handleCatalogueUpdates))
	// Quiz generator (see quizgen.go).
	mux.HandleFunc("GET /api/v1/quizgen/topics", pc(s.handleQuizgenTopics))
	mux.HandleFunc("POST /api/v1/quizgen/questions", pc(s.handleQuizgenQuestions))
	mux.HandleFunc("POST /api/v1/quizgen", pc(s.handleQuizgenCreate))
	mux.HandleFunc("POST /api/v1/presentations/{id}/quizgen/questions", pc(s.handlePresQuizgenQuestions))
	mux.HandleFunc("POST /api/v1/presentations/{id}/quizgen", pc(s.handlePresQuizgen))
	mux.HandleFunc("POST /api/v1/presentations/{id}/draw", full(s.handleDraw))
	mux.HandleFunc("GET /api/v1/presentations/{id}/draws", full(s.handleListDraws))
	// Admin settings (settings.go): the server's configuration.
	mux.HandleFunc("GET /api/v1/admin/settings", p(auth.PermSystemSettings, s.handleGetSettings))
	mux.HandleFunc("PUT /api/v1/admin/settings", p(auth.PermSystemSettings, s.handlePutSettings))
	mux.HandleFunc("GET /api/v1/admin/settings/export", p(auth.PermSystemSettings, s.handleExportSettings))
	mux.HandleFunc("DELETE /api/v1/admin/settings/{key}", p(auth.PermSystemSettings, s.handleResetSetting))
	mux.HandleFunc("GET /api/v1/admin/catalogue/settings", p(auth.PermUsersManage, s.handleGetCatalogueSettings))
	mux.HandleFunc("PUT /api/v1/admin/catalogue/settings", p(auth.PermUsersManage, s.handlePutCatalogueSettings))
	mux.HandleFunc("GET /api/v1/admin/rehearsal/settings", p(auth.PermUsersManage, s.handleGetDemoSettings))
	mux.HandleFunc("PUT /api/v1/admin/rehearsal/settings", p(auth.PermUsersManage, s.handlePutDemoSettings))

	// Dashboard organisation (personal folders, tags).
	mux.HandleFunc("GET /api/v1/folders", p(auth.PermPresentationReadOwn, s.handleListFolders))
	mux.HandleFunc("POST /api/v1/folders", p(auth.PermPresentationReadOwn, s.handleCreateFolder))
	mux.HandleFunc("PUT /api/v1/folders/{fid}", p(auth.PermPresentationReadOwn, s.handleRenameFolder))
	mux.HandleFunc("DELETE /api/v1/folders/{fid}", p(auth.PermPresentationReadOwn, s.handleDeleteFolder))
	mux.HandleFunc("GET /api/v1/tags", p(auth.PermPresentationReadOwn, s.handleListTags))
	mux.HandleFunc("POST /api/v1/convert/slides", p(auth.PermPresentationCreate, s.handleConvertSlides))
	mux.HandleFunc("POST /api/v1/convert/transcript", p(auth.PermPresentationCreate, s.handleConvertTranscript))
	mux.HandleFunc("POST /api/v1/convert/questions", p(auth.PermPresentationCreate, s.handleConvertQuestions))
	mux.HandleFunc("GET /api/v1/ai", full(s.handleAIStatus))
	mux.HandleFunc("POST /api/v1/ai/questions", p(auth.PermPresentationCreate, s.handleAIQuestions))
	mux.HandleFunc("POST /api/v1/present-from", p(auth.PermPresentationCreate, s.handlePresentFrom))
	mux.HandleFunc("POST /api/v1/integrations/google/start", p(auth.PermPresentationCreate, s.handleGoogleImportStart))
	mux.HandleFunc("POST /api/v1/integrations/google/finish", p(auth.PermPresentationCreate, s.handleGoogleImportFinish))

	// Media.
	mux.HandleFunc("POST /api/v1/media", p(auth.PermMediaUpload, s.handleUpload))
	mux.HandleFunc("POST /api/v1/media/video", p(auth.PermMediaUpload, s.handleVideoUpload))
	mux.HandleFunc("POST /api/v1/media/captions", p(auth.PermMediaUpload, s.handleCaptionsUpload))
	mux.HandleFunc("POST /api/v1/media/audio", p(auth.PermMediaUpload, s.handleAudioUpload))
	mux.HandleFunc("GET /api/v1/media", p(auth.PermMediaUpload, s.handleListMedia))
	mux.HandleFunc("DELETE /api/v1/media/{id}", p(auth.PermMediaUpload, s.handleDeleteMedia))
	mux.HandleFunc("GET /api/v1/sounds/org", p(auth.PermMediaUpload, s.handleListOrgSounds))
	mux.HandleFunc("POST /api/v1/sounds/org", p(auth.PermMediaUpload, s.handleShareOrgSound))
	mux.HandleFunc("DELETE /api/v1/sounds/org/{id}", p(auth.PermMediaUpload, s.handleUnshareOrgSound))

	// Administration.
	// Global admins and unit admins (scope checked per object, see org.go).
	ua := s.requireUserAdmin
	mux.HandleFunc("GET /api/v1/admin/users", ua(s.handleListUsers))
	mux.HandleFunc("POST /api/v1/admin/users", ua(s.handleCreateUser))
	mux.HandleFunc("PUT /api/v1/admin/users/{id}", ua(s.handleUpdateUser))
	mux.HandleFunc("DELETE /api/v1/admin/users/{id}", p(auth.PermUsersManage, s.handleDeleteUser))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/reset-mfa", ua(s.handleResetMFA))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/invite", ua(s.handleInviteUser))
	mux.HandleFunc("PUT /api/v1/admin/users/{id}/unit", ua(s.handleSetUserUnit))
	mux.HandleFunc("GET /api/v1/admin/units", ua(s.handleListUnits))
	mux.HandleFunc("POST /api/v1/admin/units", ua(s.handleCreateUnit))
	mux.HandleFunc("PUT /api/v1/admin/units/{uid}", ua(s.handleUpdateUnit))
	mux.HandleFunc("DELETE /api/v1/admin/units/{uid}", ua(s.handleDeleteUnit))
	mux.HandleFunc("GET /api/v1/admin/unit-admins", ua(s.handleListUnitAdmins))
	mux.HandleFunc("POST /api/v1/admin/unit-admins", ua(s.handleAddUnitAdmin))
	mux.HandleFunc("DELETE /api/v1/admin/units/{uid}/admins/{user}", ua(s.handleRemoveUnitAdmin))
	mux.HandleFunc("GET /api/v1/admin/groups", ua(s.handleListGroups))
	mux.HandleFunc("POST /api/v1/admin/groups", ua(s.handleCreateGroup))
	mux.HandleFunc("PUT /api/v1/admin/groups/{gid}", ua(s.handleUpdateGroup))
	mux.HandleFunc("DELETE /api/v1/admin/groups/{gid}", ua(s.handleDeleteGroup))
	mux.HandleFunc("GET /api/v1/admin/groups/{gid}/members", ua(s.handleListGroupMembers))
	mux.HandleFunc("POST /api/v1/admin/groups/{gid}/members", ua(s.handleAddGroupMember))
	mux.HandleFunc("DELETE /api/v1/admin/groups/{gid}/members/{user}", ua(s.handleRemoveGroupMember))
	mux.HandleFunc("GET /api/v1/admin/presentations", ua(s.handleUnitPresentations))
	mux.HandleFunc("GET /api/v1/admin/usage", ua(s.handleUsage))
	mux.HandleFunc("GET /api/v1/admin/usage/export/{format}", ua(s.handleUsageExport))
	mux.HandleFunc("GET /api/v1/admin/audit", p(auth.PermAuditRead, s.handleAudit))
	mux.HandleFunc("GET /api/v1/admin/overview", p(auth.PermSystemOverview, s.handleOverview))
	mux.HandleFunc("GET /api/v1/admin/integrations", p(auth.PermSystemOverview, s.handleIntegrations))
	mux.HandleFunc("GET /api/v1/admin/integrations/checks", p(auth.PermSystemOverview, s.handleIntegrationChecks))
	mux.HandleFunc("POST /api/v1/admin/integrations/checks/{check}/test", p(auth.PermSystemOverview, s.handleIntegrationCheckTest))
	// LMS platform registrations and the tool's keys (global admins).
	mux.HandleFunc("GET /api/v1/admin/lti", p(auth.PermUsersManage, s.handleLTITool))
	mux.HandleFunc("GET /api/v1/admin/lti/platforms", p(auth.PermUsersManage, s.handleLTIListPlatforms))
	mux.HandleFunc("POST /api/v1/admin/lti/platforms", p(auth.PermUsersManage, s.handleLTICreatePlatform))
	mux.HandleFunc("PUT /api/v1/admin/lti/platforms/{pid}", p(auth.PermUsersManage, s.handleLTIUpdatePlatform))
	mux.HandleFunc("DELETE /api/v1/admin/lti/platforms/{pid}", p(auth.PermUsersManage, s.handleLTIDeletePlatform))
	mux.HandleFunc("POST /api/v1/admin/lti/keys/rotate", p(auth.PermUsersManage, s.handleLTIRotateKey))
	mux.HandleFunc("POST /api/v1/admin/lti/registrations", p(auth.PermUsersManage, s.handleLTICreateRegistration))

	// SCIM 2.0 provisioning (bearer token, no cookies).
	mux.HandleFunc("/scim/v2/", s.handleSCIM)

	// Compliance: data subject access, retention, legal holds, trash,
	// four-eyes approvals, signed audit export.
	mux.HandleFunc("GET /api/v1/account/export", full(s.handleMyData))
	mux.HandleFunc("GET /api/v1/admin/users/{id}/export", p(auth.PermUsersManage, s.handleUserData))
	mux.HandleFunc("GET /api/v1/presentations/{id}/retention", full(s.handleGetRetention))
	mux.HandleFunc("PUT /api/v1/presentations/{id}/retention", full(s.handleSetRetention))
	mux.HandleFunc("GET /api/v1/trash", full(s.handleListTrash))
	mux.HandleFunc("POST /api/v1/trash/{tid}/restore", full(s.handleRestoreTrash))
	mux.HandleFunc("DELETE /api/v1/admin/trash/{tid}", p(auth.PermUsersManage, s.handlePurgeTrash))
	mux.HandleFunc("GET /api/v1/admin/holds", p(auth.PermLegalHold, s.handleListHolds))
	mux.HandleFunc("POST /api/v1/admin/holds", p(auth.PermLegalHold, s.handleCreateHold))
	mux.HandleFunc("POST /api/v1/admin/holds/{hid}/release", p(auth.PermLegalHold, s.handleReleaseHold))
	mux.HandleFunc("GET /api/v1/admin/approvals", p(auth.PermUsersManage, s.handleListApprovals))
	mux.HandleFunc("POST /api/v1/admin/approvals/{rid}/approve", p(auth.PermUsersManage, s.handleDecideApproval(store.RequestApproved)))
	mux.HandleFunc("POST /api/v1/admin/approvals/{rid}/reject", p(auth.PermUsersManage, s.handleDecideApproval(store.RequestRejected)))
	mux.HandleFunc("POST /api/v1/approvals/{rid}/cancel", full(s.handleDecideApproval(store.RequestCancelled)))
	mux.HandleFunc("GET /api/v1/admin/audit/export", p(auth.PermAuditRead, s.handleAuditExport))
	mux.HandleFunc("GET /api/v1/admin/audit/verify", p(auth.PermAuditRead, s.handleAuditVerify))
	mux.HandleFunc("GET /api/v1/admin/audit/pubkey", p(auth.PermAuditRead, s.handleAuditPublicKey))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"):
			writeErr(w, http.StatusNotFound, "not_found", "unknown endpoint")
		case r.Method != http.MethodGet && r.Method != http.MethodHead:
			w.Header().Set("Allow", "GET, HEAD")
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		default:
			s.handleStatic(w, r)
		}
	})
	return s.middleware(mux)
}

// handleStatic serves the embedded single page app. Hashed assets are
// cached forever; every other path falls back to index.html so client side
// routes (/j/123456, /present/...) work on reload.
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "q" || name == "import/google" {
		// /import/google receives Google's authorization code in the query.
		// The QR join page carries its token in the fragment; never let
		// the page's own requests or links tell anyone where it was.
		w.Header().Set("Referrer-Policy", "no-referrer")
	}
	if s.web == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("Plenum API is running. The web app was not built into this binary (run `make web`)."))
		return
	}
	if name == "" {
		name = "index.html"
	}
	if st, err := fs.Stat(s.web, name); err == nil && !st.IsDir() {
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if name != "index.html" {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		if name == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		pwaHeaders(name, w.Header())
		http.ServeFileFS(w, r, s.web, name)
		return
	}
	if strings.Contains(path.Base(name), ".") && !strings.HasPrefix(name, "j/") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.web, "index.html")
}
