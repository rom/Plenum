package mail

import (
	"html"
	"strconv"
	"strings"
)

// Kind selects an e-mail template.
type Kind string

// E-mail kinds.
const (
	KindReset  Kind = "reset"
	KindInvite Kind = "invite"
	KindShared Kind = "shared"
)

// Data fills a template. All values are plain text; Render escapes them
// for HTML.
type Data struct {
	Product string // product name (branding)
	Email   string // the recipient's account
	Link    string // absolute https link built from server.public_url
	Minutes int    // reset link lifetime
	Hours   int    // invitation link lifetime
	Inviter string // who invited or shared
	Title   string // presentation title
	Role    string // share role (viewer, editor, co-owner)
}

type texts struct {
	subject, body, action, expiry, ignore string
}

type language struct {
	greeting, fallback string
	kinds              map[Kind]texts
	roles              map[string]string
}

// Languages lists the languages e-mails are available in.
var Languages = []string{"en", "sv", "nb", "da", "fi"}

var catalog = map[string]language{
	"en": {
		greeting: "Hello,",
		fallback: "If the button does not work, copy this link into your browser:",
		kinds: map[Kind]texts{
			KindReset: {"Reset your {product} password",
				"Someone (hopefully you) asked to reset the password of your {product} account {email}.",
				"Choose a new password", "The link works once and expires in {minutes} minutes.",
				"If you did not ask for this, you can ignore this e-mail. Your password stays the same."},
			KindInvite: {"You have been invited to {product}",
				"{inviter} has created a {product} account for you ({email}).",
				"Set your password", "The link works once and expires in {hours} hours.",
				"If you were not expecting this, you can ignore this e-mail."},
			KindShared: {"{inviter} shared “{title}” with you",
				"{inviter} shared the presentation “{title}” with you in {product}. Your access: {role}.",
				"Open the presentation", "",
				"You are receiving this because a colleague shared a presentation with you."},
		},
		roles: map[string]string{"viewer": "view results", "editor": "edit and present", "co-owner": "co-owner (edit, present, share and delete)"},
	},
	"sv": {
		greeting: "Hej!",
		fallback: "Om knappen inte fungerar kan du kopiera länken till webbläsaren:",
		kinds: map[Kind]texts{
			KindReset: {"Återställ ditt lösenord till {product}",
				"Någon (förhoppningsvis du) har bett om att få återställa lösenordet för ditt {product}-konto {email}.",
				"Välj ett nytt lösenord", "Länken fungerar en gång och slutar gälla om {minutes} minuter.",
				"Om det inte var du kan du bortse från det här mejlet. Ditt lösenord förblir oförändrat."},
			KindInvite: {"Du har bjudits in till {product}",
				"{inviter} har skapat ett {product}-konto åt dig ({email}).",
				"Välj ditt lösenord", "Länken fungerar en gång och slutar gälla om {hours} timmar.",
				"Om du inte väntade dig det här kan du bortse från mejlet."},
			KindShared: {"{inviter} har delat ”{title}” med dig",
				"{inviter} har delat presentationen ”{title}” med dig i {product}. Din behörighet: {role}.",
				"Öppna presentationen", "",
				"Du får det här mejlet eftersom en kollega har delat en presentation med dig."},
		},
		roles: map[string]string{"viewer": "se resultat", "editor": "redigera och presentera", "co-owner": "delägare (redigera, presentera, dela och radera)"},
	},
	"nb": {
		greeting: "Hei!",
		fallback: "Hvis knappen ikke virker, kan du kopiere lenken inn i nettleseren:",
		kinds: map[Kind]texts{
			KindReset: {"Tilbakestill passordet ditt for {product}",
				"Noen (forhåpentligvis du) har bedt om å tilbakestille passordet for {product}-kontoen din, {email}.",
				"Velg et nytt passord", "Lenken kan brukes én gang og utløper om {minutes} minutter.",
				"Hvis det ikke var deg, kan du se bort fra denne e-posten. Passordet ditt forblir uendret."},
			KindInvite: {"Du er invitert til {product}",
				"{inviter} har opprettet en {product}-konto til deg ({email}).",
				"Velg passordet ditt", "Lenken kan brukes én gang og utløper om {hours} timer.",
				"Hvis du ikke ventet dette, kan du se bort fra denne e-posten."},
			KindShared: {"{inviter} har delt «{title}» med deg",
				"{inviter} har delt presentasjonen «{title}» med deg i {product}. Tilgangen din: {role}.",
				"Åpne presentasjonen", "",
				"Du får denne e-posten fordi en kollega har delt en presentasjon med deg."},
		},
		roles: map[string]string{"viewer": "se resultater", "editor": "redigere og presentere", "co-owner": "medeier (redigere, presentere, dele og slette)"},
	},
	"da": {
		greeting: "Hej,",
		fallback: "Hvis knappen ikke virker, kan du kopiere linket ind i din browser:",
		kinds: map[Kind]texts{
			KindReset: {"Nulstil din adgangskode til {product}",
				"Nogen (forhåbentlig dig) har bedt om at nulstille adgangskoden til din {product}-konto {email}.",
				"Vælg en ny adgangskode", "Linket virker én gang og udløber om {minutes} minutter.",
				"Hvis det ikke var dig, kan du se bort fra denne e-mail. Din adgangskode forbliver uændret."},
			KindInvite: {"Du er inviteret til {product}",
				"{inviter} har oprettet en {product}-konto til dig ({email}).",
				"Vælg din adgangskode", "Linket virker én gang og udløber om {hours} timer.",
				"Hvis du ikke ventede dette, kan du se bort fra denne e-mail."},
			KindShared: {"{inviter} har delt »{title}« med dig",
				"{inviter} har delt præsentationen »{title}« med dig i {product}. Din adgang: {role}.",
				"Åbn præsentationen", "",
				"Du modtager denne e-mail, fordi en kollega har delt en præsentation med dig."},
		},
		roles: map[string]string{"viewer": "se resultater", "editor": "redigere og præsentere", "co-owner": "medejer (redigere, præsentere, dele og slette)"},
	},
	"fi": {
		greeting: "Hei,",
		fallback: "Jos painike ei toimi, kopioi linkki selaimeesi:",
		kinds: map[Kind]texts{
			KindReset: {"Aseta uusi salasana {product}-tilillesi",
				"Joku (toivottavasti sinä) pyysi vaihtamaan {product}-tilin {email} salasanan.",
				"Valitse uusi salasana", "Linkkiä voi käyttää kerran, ja se vanhenee {minutes} minuutin kuluttua.",
				"Jos et pyytänyt tätä, voit jättää viestin huomiotta. Salasanasi pysyy ennallaan."},
			KindInvite: {"Sinut on kutsuttu käyttämään {product}-palvelua",
				"{inviter} on luonut sinulle {product}-tilin ({email}).",
				"Valitse salasanasi", "Linkkiä voi käyttää kerran, ja se vanhenee {hours} tunnin kuluttua.",
				"Jos et odottanut tätä viestiä, voit jättää sen huomiotta."},
			KindShared: {"{inviter} jakoi kanssasi esityksen ”{title}”",
				"{inviter} jakoi kanssasi esityksen ”{title}” palvelussa {product}. Käyttöoikeutesi: {role}.",
				"Avaa esitys", "",
				"Saat tämän viestin, koska kollega jakoi kanssasi esityksen."},
		},
		roles: map[string]string{"viewer": "tulosten katselu", "editor": "muokkaus ja esittäminen", "co-owner": "yhteisomistaja (muokkaus, esittäminen, jakaminen ja poistaminen)"},
	},
}

// Render builds the subject and bodies of an e-mail in lang (English when
// lang is unknown). The recipient is left for the caller to set.
func Render(kind Kind, lang string, d Data) Message {
	l, ok := catalog[lang]
	if !ok {
		lang, l = "en", catalog["en"]
	}
	tx := l.kinds[kind]
	role := l.roles[d.Role]
	if role == "" {
		role = d.Role
	}
	vals := []string{"{product}", d.Product, "{email}", d.Email, "{minutes}", strconv.Itoa(d.Minutes),
		"{hours}", strconv.Itoa(d.Hours), "{inviter}", d.Inviter, "{title}", d.Title, "{role}", role}
	plain := strings.NewReplacer(vals...)
	esc := make([]string, len(vals))
	for i, v := range vals {
		if i%2 == 1 {
			v = html.EscapeString(v)
		}
		esc[i] = v
	}
	htm := strings.NewReplacer(esc...)

	subject := oneLine(plain.Replace(tx.subject))
	var t strings.Builder
	t.WriteString(l.greeting + "\n\n" + plain.Replace(tx.body) + "\n\n" + tx.action + ":\n" + d.Link + "\n\n")
	if tx.expiry != "" {
		t.WriteString(plain.Replace(tx.expiry) + "\n")
	}
	t.WriteString(plain.Replace(tx.ignore) + "\n\n-- \n" + d.Product + "\n")

	link := html.EscapeString(d.Link)
	var h strings.Builder
	h.WriteString(`<!DOCTYPE html><html lang="` + lang + `"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>` +
		html.EscapeString(subject) + `</title></head><body style="margin:0;padding:24px;background:#f4f4f8;font-family:system-ui,-apple-system,'Segoe UI',sans-serif;color:#1a1a2e;line-height:1.5">` +
		`<div style="max-width:520px;margin:0 auto;background:#ffffff;border-radius:12px;padding:28px">`)
	h.WriteString(`<p style="margin:0 0 16px">` + html.EscapeString(l.greeting) + `</p>`)
	h.WriteString(`<p style="margin:0 0 24px">` + htm.Replace(tx.body) + `</p>`)
	h.WriteString(`<p style="margin:0 0 24px"><a href="` + link + `" style="display:inline-block;background:#3d3dc4;color:#ffffff;text-decoration:none;font-weight:700;padding:12px 20px;border-radius:8px">` +
		html.EscapeString(tx.action) + `</a></p>`)
	if tx.expiry != "" {
		h.WriteString(`<p style="margin:0 0 8px">` + htm.Replace(tx.expiry) + `</p>`)
	}
	h.WriteString(`<p style="margin:0 0 16px;color:#4a4a5e">` + htm.Replace(tx.ignore) + `</p>`)
	h.WriteString(`<p style="margin:0;font-size:14px;color:#4a4a5e">` + html.EscapeString(l.fallback) + `<br><a href="` + link + `" style="color:#3d3dc4;word-break:break-all">` + link + `</a></p>`)
	h.WriteString(`</div><p style="text-align:center;font-size:13px;color:#4a4a5e">` + html.EscapeString(d.Product) + `</p></body></html>`)
	return Message{Subject: subject, Text: t.String(), HTML: h.String()}
}

// oneLine removes line breaks and other control characters so values like
// presentation titles cannot inject headers.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 {
			return ' '
		}
		return r
	}, s)
	if len([]rune(s)) > 200 {
		s = string([]rune(s)[:200]) + "…"
	}
	return strings.TrimSpace(s)
}
