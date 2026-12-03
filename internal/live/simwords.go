package live

// Phrase banks of the simulated audience (rehearsal and demo runs, see
// simulate.go): plausible word-cloud words, open-text answers, Q&A
// questions and nicknames in the five interface languages. Words come
// first in rough order of popularity, so a Zipf-like pick gives a
// natural-looking cloud.

type simBank struct {
	words     []string
	sentences []string
	questions []string
}

var simBanks = map[string]simBank{
	"en": {
		words: []string{"inspiring", "teamwork", "ideas", "clarity", "energy", "learning", "fun", "collaboration",
			"focus", "trust", "growth", "creative", "future", "change", "feedback", "community", "curious", "openness",
			"impact", "together", "quality", "courage", "balance", "simplicity", "customers", "motivation", "speed",
			"data", "coffee", "respect", "innovation", "insight", "progress", "practical", "useful", "exciting"},
		sentences: []string{"More time for questions would be great.", "Really clear examples, thank you!",
			"I would like the slides afterwards.", "The second part was the most useful for me.",
			"Could we do this as a workshop next time?", "Great energy in the room today.",
			"A short break in the middle would help.", "I liked the live polls a lot.",
			"Please share the links you mentioned.", "Interesting, but a bit fast for me.",
			"Good mix of theory and practice.", "Looking forward to the follow-up session."},
		questions: []string{"How do we get started with this in our team?", "Will the slides be shared afterwards?",
			"What was the biggest surprise for you?", "How does this compare with last year?",
			"Which tools do you recommend?", "How much time should we plan for this?",
			"Can you give another example?", "Who do we contact for help?", "What are the next steps?",
			"How do we measure success?", "Is there a recording?", "What would you do differently next time?"},
	},
	"sv": {
		words: []string{"inspirerande", "samarbete", "idéer", "tydlighet", "energi", "lärande", "roligt", "lagarbete",
			"fokus", "förtroende", "utveckling", "kreativ", "framtid", "förändring", "återkoppling", "gemenskap",
			"nyfiken", "öppenhet", "påverkan", "tillsammans", "kvalitet", "mod", "balans", "enkelhet", "kunder",
			"motivation", "fart", "data", "kaffe", "respekt", "innovation", "insikt", "framsteg", "praktiskt",
			"användbart", "spännande"},
		sentences: []string{"Mer tid för frågor vore bra.", "Väldigt tydliga exempel, tack!",
			"Jag vill gärna ha bilderna efteråt.", "Andra delen var mest användbar för mig.",
			"Kan vi köra det här som en workshop nästa gång?", "Bra energi i rummet i dag.",
			"En kort paus i mitten skulle hjälpa.", "Jag gillade omröstningarna.",
			"Dela gärna länkarna du nämnde.", "Intressant, men lite snabbt för mig.",
			"Bra blandning av teori och praktik.", "Ser fram emot uppföljningen."},
		questions: []string{"Hur kommer vi i gång med det här i vårt team?", "Kommer bilderna att delas efteråt?",
			"Vad var den största överraskningen för dig?", "Hur står det sig jämfört med i fjol?",
			"Vilka verktyg rekommenderar du?", "Hur mycket tid ska vi avsätta?", "Kan du ge ett exempel till?",
			"Vem kontaktar vi för hjälp?", "Vilka är nästa steg?", "Hur mäter vi framgång?",
			"Finns det en inspelning?", "Vad skulle du göra annorlunda nästa gång?"},
	},
	"nb": {
		words: []string{"inspirerende", "samarbeid", "ideer", "klarhet", "energi", "læring", "gøy", "lagarbeid",
			"fokus", "tillit", "vekst", "kreativ", "fremtid", "endring", "tilbakemelding", "fellesskap", "nysgjerrig",
			"åpenhet", "påvirkning", "sammen", "kvalitet", "mot", "balanse", "enkelhet", "kunder", "motivasjon",
			"fart", "data", "kaffe", "respekt", "innovasjon", "innsikt", "fremgang", "praktisk", "nyttig", "spennende"},
		sentences: []string{"Mer tid til spørsmål hadde vært fint.", "Veldig tydelige eksempler, takk!",
			"Jeg vil gjerne ha lysbildene etterpå.", "Den andre delen var mest nyttig for meg.",
			"Kan vi ha dette som en workshop neste gang?", "God energi i rommet i dag.",
			"En kort pause midt i hadde hjulpet.", "Jeg likte avstemningene godt.",
			"Del gjerne lenkene du nevnte.", "Interessant, men litt raskt for meg.",
			"God blanding av teori og praksis.", "Gleder meg til oppfølgingen."},
		questions: []string{"Hvordan kommer vi i gang med dette i teamet vårt?", "Blir lysbildene delt etterpå?",
			"Hva var den største overraskelsen for deg?", "Hvordan er dette sammenlignet med i fjor?",
			"Hvilke verktøy anbefaler du?", "Hvor mye tid bør vi sette av?", "Kan du gi et eksempel til?",
			"Hvem kontakter vi for hjelp?", "Hva er de neste stegene?", "Hvordan måler vi suksess?",
			"Finnes det et opptak?", "Hva ville du gjort annerledes neste gang?"},
	},
	"da": {
		words: []string{"inspirerende", "samarbejde", "idéer", "klarhed", "energi", "læring", "sjovt", "holdånd",
			"fokus", "tillid", "vækst", "kreativ", "fremtid", "forandring", "feedback", "fællesskab", "nysgerrig",
			"åbenhed", "betydning", "sammen", "kvalitet", "mod", "balance", "enkelhed", "kunder", "motivation",
			"tempo", "data", "kaffe", "respekt", "innovation", "indsigt", "fremskridt", "praktisk", "brugbart",
			"spændende"},
		sentences: []string{"Mere tid til spørgsmål ville være godt.", "Meget tydelige eksempler, tak!",
			"Jeg vil gerne have slides bagefter.", "Anden del var mest brugbar for mig.",
			"Kan vi gøre det som en workshop næste gang?", "God energi i lokalet i dag.",
			"En kort pause i midten ville hjælpe.", "Jeg kunne godt lide afstemningerne.",
			"Del gerne de links, du nævnte.", "Interessant, men lidt hurtigt for mig.",
			"God blanding af teori og praksis.", "Glæder mig til opfølgningen."},
		questions: []string{"Hvordan kommer vi i gang med det i vores team?", "Bliver slides delt bagefter?",
			"Hvad var den største overraskelse for dig?", "Hvordan er det sammenlignet med sidste år?",
			"Hvilke værktøjer anbefaler du?", "Hvor meget tid skal vi afsætte?", "Kan du give et eksempel mere?",
			"Hvem kontakter vi for hjælp?", "Hvad er de næste skridt?", "Hvordan måler vi succes?",
			"Findes der en optagelse?", "Hvad ville du gøre anderledes næste gang?"},
	},
	"fi": {
		words: []string{"innostava", "yhteistyö", "ideat", "selkeys", "energia", "oppiminen", "hauska", "tiimityö",
			"keskittyminen", "luottamus", "kasvu", "luova", "tulevaisuus", "muutos", "palaute", "yhteisö", "utelias",
			"avoimuus", "vaikutus", "yhdessä", "laatu", "rohkeus", "tasapaino", "yksinkertaisuus", "asiakkaat",
			"motivaatio", "nopeus", "data", "kahvi", "kunnioitus", "innovaatio", "oivallus", "edistys", "käytännöllinen",
			"hyödyllinen", "jännittävä"},
		sentences: []string{"Enemmän aikaa kysymyksille olisi hyvä.", "Todella selkeät esimerkit, kiitos!",
			"Haluaisin diat jälkikäteen.", "Toinen osa oli minulle hyödyllisin.",
			"Voisimmeko tehdä tämän ensi kerralla työpajana?", "Hyvä tunnelma tänään.",
			"Lyhyt tauko puolivälissä auttaisi.", "Pidin kyselyistä paljon.",
			"Jaa ne linkit, joista puhuit.", "Mielenkiintoista, mutta vähän nopeaa minulle.",
			"Hyvä sekoitus teoriaa ja käytäntöä.", "Odotan jatkotilaisuutta."},
		questions: []string{"Miten pääsemme alkuun tämän kanssa tiimissämme?", "Jaetaanko diat jälkikäteen?",
			"Mikä oli sinulle suurin yllätys?", "Miten tämä vertautuu viime vuoteen?",
			"Mitä työkaluja suosittelet?", "Paljonko aikaa tähän kannattaa varata?", "Voitko antaa toisen esimerkin?",
			"Keneen otamme yhteyttä, jos tarvitsemme apua?", "Mitkä ovat seuraavat askeleet?",
			"Miten mittaamme onnistumista?", "Onko tilaisuudesta tallenne?", "Mitä tekisit ensi kerralla toisin?"},
	},
}

// simNames are fictional first names for simulated nicknames.
var simNames = []string{"Alex", "Sam", "Kim", "Robin", "Maja", "Elias", "Aino", "Freja", "Noah", "Ingrid", "Leo",
	"Saga", "Oskar", "Emma", "Mika", "Nora", "Jonas", "Ella", "Lukas", "Sofia", "Emil", "Ida", "Otto", "Alma"}

func simBankFor(lang string) simBank {
	if b, ok := simBanks[lang]; ok {
		return b
	}
	return simBanks["en"]
}
