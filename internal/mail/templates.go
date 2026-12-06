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
	// Scheduled sessions: an invitation when a recipient is added, a
	// reminder before each start, and the presenter's notice that a
	// presenter-paced occurrence opened.
	KindScheduleInvite   Kind = "schedule_invite"
	KindScheduleReminder Kind = "schedule_reminder"
	KindScheduleStart    Kind = "schedule_start"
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
	When    string // start time of a scheduled session (formatted)
	// Calendar and Unsubscribe are optional extra links (absolute https)
	// shown under the main one: an ICS download and an unsubscribe page.
	Calendar    string
	Unsubscribe string
}

type texts struct {
	subject, body, action, expiry, ignore string
}

type language struct {
	greeting, fallback    string
	calendar, unsubscribe string
	kinds                 map[Kind]texts
	roles                 map[string]string
}

// Languages lists the languages e-mails are available in.
var Languages = []string{"en", "sv", "nb", "da", "fi"}

var catalog = map[string]language{
	"en": {
		greeting: "Hello,",
		fallback: "If the button does not work, copy this link into your browser:",
		calendar: "Add it to your calendar:", unsubscribe: "Stop these e-mails:",
		kinds: map[Kind]texts{
			KindScheduleInvite: {"Invitation: “{title}”",
				"You are invited to take part in “{title}” in {product}. It starts {when}. No account is needed.",
				"Open the join page", "",
				"You receive this because the organiser added your address. You can unsubscribe at any time."},
			KindScheduleReminder: {"Reminder: “{title}” starts {when}",
				"“{title}” starts {when}. Join with the link below; no account is needed.",
				"Join", "",
				"You receive this because the organiser added your address to this schedule."},
			KindScheduleStart: {"“{title}” has opened",
				"The scheduled session of “{title}” opened at {when}. Participants who open the join link are waiting: open the presentation to start.",
				"Open the presentation", "",
				"You receive this because you scheduled this presentation."},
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
		roles: map[string]string{"viewer": "view results", "co-host": "co-host (help the presenter during live sessions)", "editor": "edit and present", "co-owner": "co-owner (edit, present, share and delete)"},
	},
	"sv": {
		greeting: "Hej!",
		fallback: "Om knappen inte fungerar kan du kopiera länken till webbläsaren:",
		calendar: "Lägg till i kalendern:", unsubscribe: "Sluta få de här mejlen:",
		kinds: map[Kind]texts{
			KindScheduleInvite: {"Inbjudan: ”{title}”",
				"Du är inbjuden att delta i ”{title}” i {product}. Det börjar {when}. Du behöver inget konto.",
				"Öppna sidan för att delta", "",
				"Du får det här mejlet eftersom arrangören har lagt till din adress. Du kan avregistrera dig när som helst."},
			KindScheduleReminder: {"Påminnelse: ”{title}” börjar {when}",
				"”{title}” börjar {when}. Delta via länken nedan; du behöver inget konto.",
				"Delta", "",
				"Du får det här mejlet eftersom arrangören har lagt till din adress i schemat."},
			KindScheduleStart: {"”{title}” har öppnat",
				"Det schemalagda tillfället för ”{title}” öppnade {when}. Deltagare som öppnar länken väntar: öppna presentationen för att starta.",
				"Öppna presentationen", "",
				"Du får det här mejlet eftersom du har schemalagt presentationen."},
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
		roles: map[string]string{"viewer": "se resultat", "co-host": "medvärd (hjälpa presentatören under livesessioner)", "editor": "redigera och presentera", "co-owner": "delägare (redigera, presentera, dela och radera)"},
	},
	"nb": {
		greeting: "Hei!",
		fallback: "Hvis knappen ikke virker, kan du kopiere lenken inn i nettleseren:",
		calendar: "Legg til i kalenderen:", unsubscribe: "Slutt å få disse e-postene:",
		kinds: map[Kind]texts{
			KindScheduleInvite: {"Invitasjon: «{title}»",
				"Du er invitert til å delta i «{title}» i {product}. Det starter {when}. Du trenger ingen konto.",
				"Åpne siden for å delta", "",
				"Du får denne e-posten fordi arrangøren har lagt til adressen din. Du kan melde deg av når som helst."},
			KindScheduleReminder: {"Påminnelse: «{title}» starter {when}",
				"«{title}» starter {when}. Bli med via lenken nedenfor; du trenger ingen konto.",
				"Bli med", "",
				"Du får denne e-posten fordi arrangøren har lagt til adressen din i timeplanen."},
			KindScheduleStart: {"«{title}» har åpnet",
				"Den planlagte økten for «{title}» åpnet {when}. Deltakere som åpner lenken, venter: åpne presentasjonen for å starte.",
				"Åpne presentasjonen", "",
				"Du får denne e-posten fordi du har planlagt presentasjonen."},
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
		roles: map[string]string{"viewer": "se resultater", "co-host": "medvert (hjelpe presentatøren under direktesesjoner)", "editor": "redigere og presentere", "co-owner": "medeier (redigere, presentere, dele og slette)"},
	},
	"da": {
		greeting: "Hej,",
		fallback: "Hvis knappen ikke virker, kan du kopiere linket ind i din browser:",
		calendar: "Føj til din kalender:", unsubscribe: "Stop disse e-mails:",
		kinds: map[Kind]texts{
			KindScheduleInvite: {"Invitation: »{title}«",
				"Du er inviteret til at deltage i »{title}« i {product}. Det starter {when}. Du behøver ingen konto.",
				"Åbn siden for at deltage", "",
				"Du modtager denne e-mail, fordi arrangøren har tilføjet din adresse. Du kan til enhver tid afmelde dig."},
			KindScheduleReminder: {"Påmindelse: »{title}« starter {when}",
				"»{title}« starter {when}. Deltag via linket nedenfor; du behøver ingen konto.",
				"Deltag", "",
				"Du modtager denne e-mail, fordi arrangøren har tilføjet din adresse til planen."},
			KindScheduleStart: {"»{title}« er åbnet",
				"Den planlagte session for »{title}« åbnede {when}. Deltagere, der åbner linket, venter: åbn præsentationen for at starte.",
				"Åbn præsentationen", "",
				"Du modtager denne e-mail, fordi du har planlagt præsentationen."},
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
		roles: map[string]string{"viewer": "se resultater", "co-host": "medvært (hjælpe præsentationsholderen under livesessioner)", "editor": "redigere og præsentere", "co-owner": "medejer (redigere, præsentere, dele og slette)"},
	},
	"fi": {
		greeting: "Hei,",
		fallback: "Jos painike ei toimi, kopioi linkki selaimeesi:",
		calendar: "Lisää kalenteriisi:", unsubscribe: "Lopeta näiden viestien tilaus:",
		kinds: map[Kind]texts{
			KindScheduleInvite: {"Kutsu: ”{title}”",
				"Sinut on kutsuttu osallistumaan esitykseen ”{title}” palvelussa {product}. Se alkaa {when}. Tiliä ei tarvita.",
				"Avaa osallistumissivu", "",
				"Saat tämän viestin, koska järjestäjä lisäsi osoitteesi. Voit perua tilauksen milloin tahansa."},
			KindScheduleReminder: {"Muistutus: ”{title}” alkaa {when}",
				"”{title}” alkaa {when}. Osallistu alla olevalla linkillä; tiliä ei tarvita.",
				"Osallistu", "",
				"Saat tämän viestin, koska järjestäjä lisäsi osoitteesi aikatauluun."},
			KindScheduleStart: {"”{title}” on avattu",
				"Esityksen ”{title}” ajastettu istunto avautui {when}. Linkin avanneet osallistujat odottavat: avaa esitys aloittaaksesi.",
				"Avaa esitys", "",
				"Saat tämän viestin, koska ajastit tämän esityksen."},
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
		roles: map[string]string{"viewer": "tulosten katselu", "co-host": "apujuontaja (esittäjän auttaminen live-istunnoissa)", "editor": "muokkaus ja esittäminen", "co-owner": "yhteisomistaja (muokkaus, esittäminen, jakaminen ja poistaminen)"},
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
		"{hours}", strconv.Itoa(d.Hours), "{inviter}", d.Inviter, "{title}", d.Title, "{role}", role, "{when}", d.When}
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
	if d.Calendar != "" {
		t.WriteString(l.calendar + "\n" + d.Calendar + "\n")
	}
	t.WriteString(plain.Replace(tx.ignore) + "\n")
	if d.Unsubscribe != "" {
		t.WriteString(l.unsubscribe + "\n" + d.Unsubscribe + "\n")
	}
	t.WriteString("\n-- \n" + d.Product + "\n")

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
	if d.Calendar != "" {
		cal := html.EscapeString(d.Calendar)
		h.WriteString(`<p style="margin:0 0 16px">` + html.EscapeString(l.calendar) + ` <a href="` + cal + `" style="color:#3d3dc4">` + cal + `</a></p>`)
	}
	h.WriteString(`<p style="margin:0 0 16px;color:#4a4a5e">` + htm.Replace(tx.ignore) + `</p>`)
	if d.Unsubscribe != "" {
		un := html.EscapeString(d.Unsubscribe)
		h.WriteString(`<p style="margin:0 0 16px;font-size:14px;color:#4a4a5e">` + html.EscapeString(l.unsubscribe) + ` <a href="` + un + `" style="color:#3d3dc4;word-break:break-all">` + un + `</a></p>`)
	}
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
