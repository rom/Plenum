package server

// Data subject access requests (GDPR Art. 15 and 20).
//
// Operators download "my data" as a ZIP of JSON files plus a readable
// summary (Markdown and HTML); administrators can generate the same export
// for any user. The export never contains other people's personal data:
// grants and audit entries name other accounts by id only, their e-mail
// addresses and IP addresses are removed, and participant answers are not
// included (participants are pseudonymous and export their own answers
// from their device with the participant token).

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// DSARFormat identifies the export layout.
const DSARFormat = "plenum-dsar-v1"

// maxDSARAudit bounds the audit entries in one export.
const maxDSARAudit = 20000

var errDSARTooLarge = errors.New("export too large")

// capWriter fails once more than max bytes were written.
type capWriter struct {
	buf bytes.Buffer
	max int64
}

func (c *capWriter) Write(p []byte) (int, error) {
	if int64(c.buf.Len()+len(p)) > c.max {
		return 0, errDSARTooLarge
	}
	return c.buf.Write(p)
}

var emailRe = regexp.MustCompile(`[^\s"'<>(),;:\\]+@[^\s"'<>(),;:\\]+\.[A-Za-z]{2,}`)

// redactEmails removes every e-mail address except keep from s.
func redactEmails(s, keep string) string {
	return emailRe.ReplaceAllStringFunc(s, func(m string) string {
		if strings.EqualFold(m, keep) {
			return m
		}
		return "[redacted]"
	})
}

type dsarProfile struct {
	ID          string   `json:"id"`
	Email       string   `json:"email"`
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	MFAEnabled  bool     `json:"mfa_enabled"`
	SSOLinked   bool     `json:"sso_linked"`
	SSOSubject  string   `json:"sso_subject,omitempty"`
	Disabled    bool     `json:"disabled"`
	CreatedAt   int64    `json:"created_at"`
	LastLogin   int64    `json:"last_login"`
}

type dsarMedia struct {
	ID        string `json:"id"`
	MIME      string `json:"mime"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"created_at"`
	File      string `json:"file,omitempty"`
}

// dsarAudit is an audit entry with other people's data removed.
type dsarAudit struct {
	TS         int64  `json:"ts"`
	Action     string `json:"action"`
	ActorID    string `json:"actor_id"`
	Actor      string `json:"actor,omitempty"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	IP         string `json:"ip,omitempty"`
	Outcome    string `json:"outcome"`
	Detail     string `json:"detail,omitempty"`
}

type dsarManifest struct {
	Format        string `json:"format"`
	GeneratedAt   int64  `json:"generated_at"`
	SubjectID     string `json:"subject_id"`
	RequestedBy   string `json:"requested_by"`
	Instance      string `json:"instance"`
	Presentations int    `json:"presentations"`
	Sessions      int    `json:"sessions"`
	Grants        int    `json:"grants"`
	AuditEntries  int    `json:"audit_entries"`
	Media         int    `json:"media"`
	MediaOmitted  int    `json:"media_omitted"`
	Notes         string `json:"notes"`
}

const dsarNotes = "Other people's personal data is not included: accounts appear by id only, and other people's e-mail and IP addresses are removed. " +
	"Participant answers to your presentations belong to the (pseudonymous) participants and are not part of this export. " +
	"Audit entries about legal holds are withheld."

// buildDSAR writes the export of subject into a ZIP of at most max bytes.
func (s *Server) buildDSAR(ctx context.Context, subject *store.User, requestedBy string, max int64) ([]byte, error) {
	cw := &capWriter{max: max}
	zw := zip.NewWriter(cw)
	now := s.now()
	put := func(name string, v any) error {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now.UTC()})
		if err != nil {
			return err
		}
		switch b := v.(type) {
		case []byte:
			_, err = f.Write(b)
		case string:
			_, err = f.Write([]byte(b))
		default:
			enc := json.NewEncoder(f)
			enc.SetIndent("", "  ")
			err = enc.Encode(v)
		}
		return err
	}
	perms := []string{}
	for _, p := range auth.Permissions(subject.Role) {
		perms = append(perms, string(p))
	}
	prof := dsarProfile{ID: subject.ID, Email: subject.Email, Name: subject.Name, Role: subject.Role, Permissions: perms,
		MFAEnabled: subject.MFAEnabled, SSOLinked: subject.OIDCSubject != "", SSOSubject: subject.OIDCSubject,
		Disabled: subject.Disabled, CreatedAt: subject.CreatedAt, LastLogin: subject.LastLogin}
	sessions, err := s.store.ListUserSessions(ctx, subject.ID)
	if err != nil {
		return nil, err
	}
	pres, err := s.store.ListOwnedAll(ctx, subject.ID)
	if err != nil {
		return nil, err
	}
	grants, err := s.store.ListGrantRefs(ctx, subject.ID)
	if err != nil {
		return nil, err
	}
	folders, err := s.store.ListFolders(ctx, subject.ID)
	if err != nil {
		return nil, err
	}
	media, err := s.store.ListMedia(ctx, subject.ID)
	if err != nil {
		return nil, err
	}
	evs, err := s.store.ListAuditAbout(ctx, subject.ID, maxDSARAudit)
	if err != nil {
		return nil, err
	}
	audit := make([]dsarAudit, 0, len(evs))
	for _, e := range evs {
		if strings.HasPrefix(e.Action, "legal_hold.") {
			continue
		}
		a := dsarAudit{TS: e.TS, Action: e.Action, ActorID: e.ActorID, TargetType: e.TargetType, TargetID: e.TargetID,
			Outcome: e.Outcome, Detail: redactEmails(e.Detail, subject.Email)}
		if e.ActorID == subject.ID || strings.EqualFold(e.Actor, subject.Email) {
			a.Actor = e.Actor
		}
		if e.ActorID == subject.ID {
			a.IP = e.IP
		}
		audit = append(audit, a)
	}
	man := dsarManifest{Format: DSARFormat, GeneratedAt: now.UnixMilli(), SubjectID: subject.ID, RequestedBy: requestedBy,
		Instance: s.cfg().Server.PublicURL, Presentations: len(pres), Sessions: len(sessions), Grants: len(grants),
		AuditEntries: len(audit), Notes: dsarNotes}
	for _, p := range pres {
		if err := put("presentations/"+p.ID+".json", p); err != nil {
			return nil, err
		}
	}
	mediaOut := make([]dsarMedia, 0, len(media))
	for _, m := range media {
		dm := dsarMedia{ID: m.ID, MIME: m.MIME, Size: m.Size, CreatedAt: m.CreatedAt}
		// Images are included while they fit comfortably in the budget.
		if int64(cw.buf.Len())+m.Size < max/2 {
			if full, err := s.store.GetMedia(ctx, m.ID); err == nil {
				dm.File = "media/" + m.ID + mediaExt(m.MIME)
				if err := put(dm.File, full.Data); err != nil {
					return nil, err
				}
				man.Media++
			}
		}
		if dm.File == "" {
			man.MediaOmitted++
		}
		mediaOut = append(mediaOut, dm)
	}
	files := []struct {
		name string
		v    any
	}{
		{"manifest.json", man}, {"profile.json", prof}, {"sessions.json", sessions}, {"grants.json", grants},
		{"folders.json", folders}, {"media.json", mediaOut}, {"audit.json", audit},
		{"summary.md", dsarMarkdown(man, prof, sessions, pres, grants, audit)},
		{"summary.html", dsarHTML(man, prof, sessions, pres, grants, audit)},
	}
	for _, f := range files {
		if err := put(f.name, f.v); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return cw.buf.Bytes(), nil
}

func mediaExt(mime string) string {
	switch mime {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	}
	return ".bin"
}

func fmtTS(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	return time.UnixMilli(ms).UTC().Format("2006-01-02 15:04 UTC")
}

func dsarMarkdown(m dsarManifest, p dsarProfile, ss []store.SessionInfo, pres []*model.Presentation, gs []store.GrantRef, au []dsarAudit) string {
	var b strings.Builder
	md := func(s string) string { return strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ").Replace(s) }
	fmt.Fprintf(&b, "# Your data in Plenum\n\nGenerated %s for account `%s`.\n\n%s\n\n", fmtTS(m.GeneratedAt), p.ID, m.Notes)
	fmt.Fprintf(&b, "## Account\n\n| Field | Value |\n|---|---|\n| E-mail | %s |\n| Name | %s |\n| Role | %s |\n| Multi-factor authentication | %v |\n| Single sign-on linked | %v |\n| Disabled | %v |\n| Created | %s |\n| Last sign-in | %s |\n\n",
		md(p.Email), md(p.Name), p.Role, p.MFAEnabled, p.SSOLinked, p.Disabled, fmtTS(p.CreatedAt), fmtTS(p.LastLogin))
	fmt.Fprintf(&b, "## Sessions (%d)\n\n", len(ss))
	for _, s := range ss {
		fmt.Fprintf(&b, "- %s → %s, %s\n", fmtTS(s.CreatedAt), fmtTS(s.ExpiresAt), md(s.UserAgent))
	}
	fmt.Fprintf(&b, "\n## Presentations you own (%d)\n\n", len(pres))
	for _, x := range pres {
		fmt.Fprintf(&b, "- %s — %d slides, created %s (`presentations/%s.json`)\n", md(x.Title), len(x.Slides), fmtTS(x.CreatedAt), x.ID)
	}
	fmt.Fprintf(&b, "\n## Sharing (%d)\n\n", len(gs))
	for _, g := range gs {
		fmt.Fprintf(&b, "- presentation `%s`: account `%s` has role %s\n", g.PresentationID, g.UserID, g.Role)
	}
	fmt.Fprintf(&b, "\n## Audit log entries about you (%d)\n\nSee `audit.json`.\n", len(au))
	return b.String()
}

func dsarHTML(m dsarManifest, p dsarProfile, ss []store.SessionInfo, pres []*model.Presentation, gs []store.GrantRef, au []dsarAudit) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Your data in Plenum</title>` +
		`<style>body{font-family:system-ui,sans-serif;max-width:60rem;margin:2rem auto;padding:0 1rem;line-height:1.5}table{border-collapse:collapse}td,th{border:1px solid #888;padding:.25rem .5rem;text-align:left}</style></head><body>`)
	fmt.Fprintf(&b, "<h1>Your data in Plenum</h1><p>Generated %s for account <code>%s</code>.</p><p>%s</p>", e(fmtTS(m.GeneratedAt)), e(p.ID), e(m.Notes))
	fmt.Fprintf(&b, "<h2>Account</h2><table><tbody><tr><th scope=\"row\">E-mail</th><td>%s</td></tr><tr><th scope=\"row\">Name</th><td>%s</td></tr><tr><th scope=\"row\">Role</th><td>%s</td></tr><tr><th scope=\"row\">Multi-factor authentication</th><td>%v</td></tr><tr><th scope=\"row\">Created</th><td>%s</td></tr><tr><th scope=\"row\">Last sign-in</th><td>%s</td></tr></tbody></table>",
		e(p.Email), e(p.Name), e(p.Role), p.MFAEnabled, e(fmtTS(p.CreatedAt)), e(fmtTS(p.LastLogin)))
	fmt.Fprintf(&b, "<h2>Sessions (%d)</h2><ul>", len(ss))
	for _, s := range ss {
		fmt.Fprintf(&b, "<li>%s – %s, %s</li>", e(fmtTS(s.CreatedAt)), e(fmtTS(s.ExpiresAt)), e(s.UserAgent))
	}
	fmt.Fprintf(&b, "</ul><h2>Presentations you own (%d)</h2><ul>", len(pres))
	for _, x := range pres {
		fmt.Fprintf(&b, "<li>%s — %d slides, created %s</li>", e(x.Title), len(x.Slides), e(fmtTS(x.CreatedAt)))
	}
	fmt.Fprintf(&b, "</ul><h2>Sharing (%d)</h2><ul>", len(gs))
	for _, g := range gs {
		fmt.Fprintf(&b, "<li>presentation <code>%s</code>: account <code>%s</code> has role %s</li>", e(g.PresentationID), e(g.UserID), e(g.Role))
	}
	fmt.Fprintf(&b, "</ul><h2>Audit log entries about you (%d)</h2><table><thead><tr><th>Time</th><th>Action</th><th>Outcome</th></tr></thead><tbody>", len(au))
	for i, a := range au {
		if i >= 500 {
			fmt.Fprintf(&b, "<tr><td colspan=\"3\">… %d more in audit.json</td></tr>", len(au)-i)
			break
		}
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td></tr>", e(fmtTS(a.TS)), e(a.Action), e(a.Outcome))
	}
	b.WriteString("</tbody></table></body></html>\n")
	return b.String()
}

func (s *Server) serveDSAR(w http.ResponseWriter, r *http.Request, subject *store.User) {
	me := principalFrom(r.Context()).user
	if !s.d().comp.dsar.Allow(me.ID) {
		w.Header().Set("Retry-After", "600")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many data exports, please try again later")
		return
	}
	data, err := s.buildDSAR(r.Context(), subject, me.ID, s.cfg().Compliance.DSAR.MaxBytes)
	if errors.Is(err, errDSARTooLarge) {
		s.audit(r.Context(), r, "", "dsar.export", "user", subject.ID, "failure", map[string]any{"reason": "too_large"})
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "the export is larger than the configured limit; ask an administrator")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "dsar.export", "user", subject.ID, "success", map[string]any{"bytes": len(data), "self": subject.ID == me.ID})
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="plenum-my-data-`+s.now().UTC().Format("20060102")+`.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// handleMyData exports the caller's own data.
func (s *Server) handleMyData(w http.ResponseWriter, r *http.Request) {
	s.serveDSAR(w, r, principalFrom(r.Context()).user)
}

// handleUserData exports any user's data (administrators).
func (s *Server) handleUserData(w http.ResponseWriter, r *http.Request) {
	u, err := s.store.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.serveDSAR(w, r, u)
}

// ---- participants ----

type participantExport struct {
	Format       string           `json:"format"`
	GeneratedAt  int64            `json:"generated_at"`
	Notice       string           `json:"notice"`
	Presentation map[string]any   `json:"presentation"`
	Participant  map[string]any   `json:"participant"`
	Responses    []map[string]any `json:"responses"`
	Texts        []map[string]any `json:"texts"`
	Questions    []map[string]any `json:"questions"`
	Upvoted      []string         `json:"upvoted_question_ids"`
}

const participantNotice = "Plenum does not know who you are: you are identified only by a random token stored in this browser. " +
	"This file contains everything stored under that token for this presentation. Without the token nobody, " +
	"including the organiser, can link these answers to you, so requests to access or delete them must be made from this device."

// handleParticipantExport lets a participant download their own answers.
func (s *Server) handleParticipantExport(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if !s.d().comp.partExport.Allow(pid) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "please wait a moment")
		return
	}
	if sess.Rehearsal() != "" {
		// Nothing of a rehearsal is kept, so there is nothing to export.
		writeErr(w, http.StatusNotFound, "rehearsal", "answers in a rehearsal are not kept")
		return
	}
	s.live.Flush()
	p := sess.Presentation()
	d, err := s.store.LoadParticipantData(r.Context(), p.ID, pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	titles := map[string]string{}
	for _, sl := range p.Slides {
		titles[sl.ID] = sl.Title
	}
	out := participantExport{Format: "plenum-participant-export-v1", GeneratedAt: s.now().UnixMilli(), Notice: participantNotice,
		Presentation: map[string]any{"title": p.Title, "code": p.Code},
		Participant:  map[string]any{"id": pid, "nickname": d.Nickname, "joined_at": d.JoinedAt},
		Responses:    []map[string]any{}, Texts: []map[string]any{}, Questions: []map[string]any{}, Upvoted: d.Votes}
	for _, x := range d.Responses {
		out.Responses = append(out.Responses, map[string]any{"slide_id": x.SlideID, "slide_title": titles[x.SlideID], "round": x.Round,
			"answer": x.Answer, "score": x.Score, "created_at": x.CreatedAt})
	}
	for _, x := range d.Entries {
		out.Texts = append(out.Texts, map[string]any{"slide_id": x.SlideID, "slide_title": titles[x.SlideID], "round": x.Round,
			"text": x.Body, "status": x.Status, "created_at": x.CreatedAt})
	}
	for _, x := range d.Questions {
		out.Questions = append(out.Questions, map[string]any{"question": x.Body, "status": x.Status, "created_at": x.CreatedAt})
	}
	sort.Strings(out.Upvoted)
	if f := r.URL.Query().Get("format"); f != "" && f != "json" {
		// A readable copy (document or pictures) of the same answers.
		if !export.IsExtraFormat(f) {
			writeErr(w, http.StatusNotFound, "not_found", "unknown format")
			return
		}
		meta := export.TableMeta{Title: p.Title, Subtitle: export.TableSubtitle(p.Settings.Language, "answers"), Settings: p.Settings, Now: s.now()}
		rendered, ok := s.renderDocument(w, r, export.TableReport(meta, export.ParticipantSheets(&p, d)), f)
		if !ok {
			return
		}
		s.audit(r.Context(), r, "participant", "dsar.participant_export", "presentation", p.ID, "success", map[string]any{"format": f})
		sendRendered(w, rendered, "plenum-my-answers-"+safeFilename(p.Code))
		return
	}
	s.audit(r.Context(), r, "participant", "dsar.participant_export", "presentation", p.ID, "success", nil)
	w.Header().Set("Content-Disposition", `attachment; filename="plenum-my-answers-`+p.Code+`.json"`)
	writeJSON(w, http.StatusOK, out)
}
