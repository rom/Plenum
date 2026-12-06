var e=`# Vanlige spørsmål

Korte svar om hvordan du bruker og drifter Plenum. [Brukerveiledningen](USAGE.md) (på engelsk) har detaljene, og veiledningen [Kom i gang](TUTORIAL.md) tar deg gjennom en første presentasjon. Hvert spørsmål har samme id på alle språk.

## Kom i gang
<!-- category: getting-started -->

### Hva er Plenum?
<!-- id: what-is-plenum -->

Plenum er et verktøy for direkte avstemninger, ordskyer, quizer, skalaer, rangeringer, spørreundersøkelser og anonyme spørsmål. Du lager en presentasjon, viser den på storskjermen, og publikum svarer fra sine egne mobiler eller datamaskiner.

### Trenger deltakerne en app eller en konto?
<!-- id: participants-need-app -->

Nei. Deltakerne blir med i en hvilken som helst nettleser med en kode eller ved å skanne en QR-kode. De logger bare inn når du slår på eksamensmodus eller kjører presentasjonen fra en læringsplattform.

### Hvordan lager jeg min første presentasjon?
<!-- id: first-presentation -->

Velg **Ny presentasjon** på forsiden. Du får et flervalgsspørsmål som er klart til å redigeres: skriv spørsmålet, endre alternativene og klikk **Presenter**. Veiledningen [Kom i gang](TUTORIAL.md) går gjennom hvert steg.

### Hvilke visninger har Plenum?
<!-- id: three-views -->

**Redigeringsverktøyet** der du lager lysbilder, **foredragsholderkonsollen** på datamaskinen din med alle kontrollene, **storskjermen** for projektoren eller den delte skjermen, og **deltakervisningen** på mobilene. Se [the three views](USAGE.md#the-three-views).

### Hva er velkomstomvisningen?
<!-- id: welcome-tour -->

Første gang du logger inn, viser forsiden en kort omvisning i de viktigste delene av Plenum. Du kan starte den igjen under **Konto → Velkomstomvisning → Vis velkomstomvisningen igjen**.

### Hvor finner jeg hjelp i Plenum?
<!-- id: where-is-help -->

Trykk \`?\` på hvilken som helst side i appen, eller velg **Hjelp** i toppfeltet eller i menyen bak initialene dine. Hjelpen har hurtigtastene, veiledningen Kom i gang, brukerveiledningen, disse spørsmålene og listen over endringer. I foredragsholderkonsollen åpner \`?\` den også, med konsollens hurtigtaster først.

### Hvilke nettlesere støtter Plenum?
<!-- id: browsers -->

Plenum er en nettapplikasjon for oppdaterte nettlesere på mobiler, nettbrett og datamaskiner. Deltakerne trenger bare en nettleser; foredragsholderkonsollen og storskjermen kjører i nettleseren på datamaskinen din.

### Kan jeg prøve en presentasjon før publikum kommer?
<!-- id: try-before -->

Ja. **Øv** på presentasjonskortet eller i redigeringsverktøyet starter en privat kopi med et simulert publikum som blir med og svarer. Ingenting fra en generalprøve lagres. Se [rehearsal and demo mode](USAGE.md#rehearsal-and-demo-mode).

### Fungerer Plenum uten internettforbindelse?
<!-- id: offline-network -->

Plenum kjører på organisasjonens egen server, så det fungerer på et lokalt nettverk så lenge mobilene og foredragsholderen når serveren. Mobilene tar vare på svar de ikke fikk sendt, og sender dem når forbindelsen er tilbake.

### Hva er forskjellen på en presentasjon og en økt?
<!-- id: presentation-vs-session -->

En presentasjon er selve lysbildeserien. En økt er én gjennomføring av den med et publikum. Hver gjennomføring beholder sine egne svar, så du kan vise den samme presentasjonen mange ganger og sammenligne øktene.

### Kan Plenum installeres som en app?
<!-- id: install-as-app -->

Deltakerne kan legge Plenum til på startskjermen. Etter første besøk tar mobilen vare på deltakersiden, så den viser fortsatt det siste spørsmålet når forbindelsen faller ut. Sider for foredragsholdere og administratorer vises aldri fra denne frakoblede kopien.

### Finnes det en veiledning for administratorer?
<!-- id: admin-guide -->

Ja. Installasjonsveiledningen, konfigurasjonsreferansen og sikkerhetsdokumentasjonen følger med Plenum. Administratoren din finner dem i mappen \`docs\` i utgivelsen; [brukerveiledningen](USAGE.md#administration) beskriver administrasjonssidene.

## Kontoer og pålogging
<!-- category: accounts -->

### Hvem kan logge inn i Plenum?
<!-- id: who-signs-in -->

Personer med konto: foredragsholdere, analytikere og administratorer. Administratorer oppretter kontoer eller inviterer folk på e-post, og kontoer kan også komme fra felles pålogging (SSO) eller en læringsplattform. Deltakere trenger ikke konto.

### Hvilke roller finnes?
<!-- id: roles -->

**Foredragsholder** lager, redigerer og viser sine egne presentasjoner. **Analytiker** leser og eksporterer resultatene fra alle presentasjoner, men kan ikke redigere eller presentere. **Admin** kan gjøre alt. Se [roles](USAGE.md#roles).

### Hvordan bytter jeg passord?
<!-- id: change-password -->

Åpne **Konto** (knappen med initialene dine) og bruk **Bytt passord**. Et passord må ha minst 12 tegn (administratoren kan kreve flere) og kan ikke være et vanlig passord.

### Jeg har glemt passordet. Hva gjør jeg?
<!-- id: forgot-password -->

Når e-post er satt opp, har påloggingssiden **Glemt passordet?**. Du får en lenke som virker én gang innen 30 minutter. Ellers ber du en administrator om å tilbakestille passordet ditt.

### Kontoen min er låst. Hvorfor?
<!-- id: account-locked -->

Etter fem feil passord på rad låses kontoen i 15 minutter. Vent, eller spør en administrator. Mislykkede forsøk vises for deg neste gang du logger inn.

### Hvordan slår jeg på totrinnsbekreftelse?
<!-- id: enable-mfa -->

Under **Konto → Totrinnsbekreftelse** velger du **Sett opp totrinnsbekreftelse**, skanner QR-koden med en autentiseringsapp og skriver inn den sekssifrede koden. Noen roller må slå den på ved neste pålogging hvis administratoren krever det.

### Jeg har mistet mobilen med autentiseringsappen. Hvordan kommer jeg inn?
<!-- id: lost-mfa -->

Be en administrator om å tilbakestille totrinnsbekreftelsen din under **Admin → Brukere**. Du setter den så opp på nytt ved neste pålogging.

### Kan jeg logge inn med organisasjonens konto?
<!-- id: single-sign-on -->

Ja, hvis administratoren har satt opp felles pålogging med OpenID Connect (for eksempel Microsoft Entra ID, Google Workspace, Keycloak eller Okta) eller SAML 2.0. Påloggingssiden viser da en knapp for det.

### Hva er meldingen jeg ser etter påloggingen?
<!-- id: signin-notice -->

Den viser når og hvorfra du logget inn forrige gang, og hvor mange mislykkede forsøk det har vært siden. Hvis det ikke var deg, bytt passord. Se [last sign-in](USAGE.md#last-sign-in-and-recent-sign-ins).

### Hvor ser jeg mine siste pålogginger?
<!-- id: recent-signins -->

Under **Konto → Siste pålogginger**: de ti siste påloggingene dine med tidspunkt, IP-adresse, nettleser og system, og hvordan du logget inn.

### Hvor lenge forblir jeg pålogget?
<!-- id: session-length -->

En pålogging varer i 12 timer som standard; administratoren kan endre det. Å logge ut avslutter den med en gang, og å tilbakestille passordet med en lenke logger deg ut overalt.

### Hvordan endrer jeg språk eller utseende i Plenum for meg selv?
<!-- id: personal-appearance -->

Språkmenyen i toppfeltet bytter språket i grensesnittet. **Konto → Utseende** velger lyst, mørkt, høy kontrast eller et annet tema for appen; valget følger deg til alle datamaskiner.

### Kan jeg laste ned dataene Plenum har om meg?
<!-- id: my-data -->

Ja. **Konto → Dine data** laster ned en ZIP-fil med profilen din, presentasjoner, delinger, mapper, bilder og revisjonsloggens oppføringer om deg.

## Lage presentasjoner
<!-- category: creating -->

### Hvordan legger jeg til et lysbilde?
<!-- id: add-slide -->

Velg **Legg til lysbilde** i redigeringsverktøyet og velg en type. Lysbildelisten til venstre viser alle lysbildene; dra dem eller bruk flytteknappene for å endre rekkefølgen.

### Må jeg lagre?
<!-- id: saving -->

Nei. Redigeringsverktøyet lagrer hver endring automatisk og viser **Alle endringer er lagret** når det er ferdig.

### Kan jeg angre en endring?
<!-- id: undo -->

Ja. \`Ctrl+Z\` (\`Cmd+Z\` på Mac) angrer og \`Ctrl+Shift+Z\` eller \`Ctrl+Y\` gjør om, også med knappene ved siden av lagringsstatusen. De siste 100 stegene tas vare på mens redigeringsverktøyet er åpent. Se [undo and redo](USAGE.md#undo-and-redo-in-the-editor).

### Hva viser forhåndsvisningene i redigeringsverktøyet?
<!-- id: previews -->

Redigeringsverktøyet viser levende forhåndsvisninger av storskjermen og mobilen side om side, så du ser hva publikum vil se mens du redigerer.

### Kan jeg skjule et lysbilde uten å slette det?
<!-- id: hide-slide -->

Kryss av for **Skjul dette lysbildet**. Skjulte lysbilder blir værende i presentasjonen, men **Neste** og **Forrige** hopper over dem; du kan likevel vise ett med vilje fra lysbildelisten i foredragsholderkonsollen.

### Hvordan legger jeg til talernotater?
<!-- id: speaker-notes -->

Hvert lysbilde har feltet **Talernotater** i redigeringsverktøyet. Notatene vises i foredragsholderkonsollen og på mobilfjernkontrollen, aldri på storskjermen eller deltakernes mobiler.

### Kan jeg starte fra en mal?
<!-- id: start-from-template -->

Ja. **Maler** på forsiden viser de innebygde malene og organisasjonens maler, med søk og filtre. **Bruk** lager din egen kopi.

### Kan jeg importere spørsmål fra et regneark?
<!-- id: import-spreadsheet -->

Ja. **Importer fil** leser CSV- og Excel-filer med én rad per lysbilde, et Kahoot-quizregneark og en resultateksport fra Mentimeter. Du ser en forhåndsvisning først, og ingenting lagres før du bekrefter. Se [importing questions](USAGE.md#importing-questions).

### Kan jeg gjøre PowerPoint-lysbildene mine om til spørsmål?
<!-- id: pptx-to-questions -->

Ja. **Lysbilder → spørsmål** på forsiden leser en \`.pptx\`-fil eller en tekstdisposisjon og foreslår et spørsmål for hvert lysbilde. Du velger hva du vil beholde.

### Kan jeg skrive en presentasjon som tekst?
<!-- id: markdown-presentation -->

Ja. Plenum Markdown er en lettlest tekstform av en hel presentasjon. Eksporter den fra innstillingene i redigeringsverktøyet og importer den igjen med **Importer fil**. YAML og JSON fungerer også.

### Hvordan organiserer jeg mange presentasjoner?
<!-- id: folders-tags -->

Bruk mapper og etiketter på forsiden. Mapper er personlige og kan ha en farge; etiketter hører til presentasjonen. Søkefeltet finner titler, deltakerkoder og etiketter. Se [folders and tags](USAGE.md#folders-and-tags-on-the-dashboard).

### Hvordan kopierer jeg en presentasjon?
<!-- id: duplicate -->

Bruk **Dupliser** på presentasjonskortet. Kopien beholder lysbilder, innstillinger, etiketter og mappe, men får en ny deltakerkode og ingen resultater.

### Hva skjer når jeg sletter en presentasjon?
<!-- id: delete-presentation -->

Den slettes sammen med resultatene. Hvis administratoren har slått på papirkurven, ligger den der en stund, og du kan gjenopprette den fra siden **Konto**.

### Kan jeg endre tema og skrift?
<!-- id: theme-font -->

Ja. Fanen **Design** i redigeringsverktøyet har 39 temaer, 21 skrifter, rammer, oppsett og profilfarger. Alle temaer er kontrollert for kontrast etter WCAG 2.1 AA. Se [branding, themes and layouts](USAGE.md#branding-themes-and-layouts).

### Kan jeg legge til logoen min?
<!-- id: logo -->

Ja, i fanen **Design**: last opp et bilde eller velg et fra bildebiblioteket. Administratoren kan også angi en logo for hele organisasjonen.

### Kan en presentasjon åpne seg selv på et bestemt tidspunkt?
<!-- id: schedule -->

Ja. **Planlegg** i redigeringsverktøyet eller på presentasjonskortet åpner presentasjonen på en dato og et klokkeslett, én gang eller gjentatt, med et valgfritt svarvindu. Se [scheduled sessions](USAGE.md#scheduled-and-recurring-sessions).

## Lysbildetyper
<!-- category: slide-types -->

### Hvilke spørsmålstyper finnes?
<!-- id: question-types -->

Flervalg, bildevalg, ordsky, åpen tekst, skala, rangering, 100 poeng, gjett tallet, glidebryter med mål, plassering på to akser, idémyldring i kvadranter, prediksjon, før/etter, best–verst, parvis sammenligning, nål på bilde, skjema, ja/nei, NPS, fyll inn hullene, kategoriser, puslespill, quiz, resultatliste, spørsmål (Q&A) og innholdslysbilder. Se [question types](USAGE.md#question-types).

### Hvor mange alternativer kan et flervalgsspørsmål ha?
<!-- id: mc-options -->

Fra 1 til 30 alternativer, gjerne med bilder. Slå på flervalg for å la folk velge flere, og begrens hvor mange med *maks antall valg*.

### Hvordan teller ordskyen ordene?
<!-- id: word-cloud-count -->

Ordene normaliseres: små bokstaver brukes, tegnsetting i kantene fjernes og usynlige tegn ryddes bort, så "Kaffe!" og "kaffe" teller som ett ord. Gjentatte ord blir større. **Slå sammen like ord** slår også sammen flertallsformer og små skrivefeil.

### Hvor mange ord kan hver deltaker sende til en ordsky?
<!-- id: word-cloud-entries -->

Fra 1 til 10 svar per person (3 som standard), hvert på opptil 50 tegn (25 som standard).

### Hva er forskjellen på en skala og en glidebryter?
<!-- id: scale-vs-slider -->

En **skala** vurderer ett eller flere utsagn på et område som 1–5. En **glidebryter med mål** ber om én verdi på et merket område og kan skjule en riktig verdi som du viser senere, med en toleranse.

### Hva er et innholdslysbilde?
<!-- id: content-slide -->

Et lysbilde uten spørsmål: en overskrift, tekst, et bilde og eventuelt et datadiagram. Bruk det til informasjon, en pause eller en agenda mellom spørsmålene.

### Kan jeg vise mitt eget diagram?
<!-- id: data-charts -->

Ja. Innholdslysbilder kan ha et datadiagram du skriver inn: søyler, liggende søyler, smultring, linje, trakt, måler, foss, radar, stablede søyler eller en tabell. Se [charts on content slides](USAGE.md#charts-on-content-slides).

### Hva er start-, pause- og sluttskjermene?
<!-- id: frame-screens -->

Lysbildetyper som rammer inn en økt: en velkomst med deltakerkode og agenda, en pause med nedtelling og en sluttskjerm med takk og en lenke for tilbakemelding. \`W\`, \`B\` og \`E\` viser dem over et hvilket som helst lysbilde mens du presenterer. Se [start, pause and end screens](USAGE.md#start-pause-and-end-screens).

### Hva er et skjemalysbilde?
<!-- id: form-slide -->

Et lysbilde med 1–30 felt: kort eller lang tekst, tall, e-post, valg, en ja/nei-boks, en dato eller en vurdering. Svar med e-postadresser vises bare i eksporten.

### Hva er plassering på to akser?
<!-- id: positioning -->

Deltakerne plasserer elementer på en tavle med to akser, for eksempel innsats og effekt. Storskjermen viser gjennomsnittlig plassering for hvert element og spredningen. Se [exercises and positioning](USAGE.md#exercises-and-positioning).

### Hvilke puslespill finnes?
<!-- id: puzzles -->

Kryssord, ordleting, sudoku, puslespill, nonogram og bingo. De fylles ut på storskjermen etter hvert som publikum løser dem. Se [puzzles](USAGE.md#puzzles).

### Hvordan fungerer Net Promoter Score?
<!-- id: nps -->

Deltakerne velger 0–10. Poengsummen er andelen ambassadører (9–10) minus andelen kritikere (0–6), fra −100 til +100, og storskjermen viser fordelingen og et histogram.

### Kan deltakerne rangere elementer?
<!-- id: ranking -->

Ja. Et rangeringslysbilde ordner 2–20 elementer, og resultatene sorteres etter poeng med gjennomsnittlig plassering. Best–verst og parvis sammenligning er andre måter å prioritere på.

### Kan alternativene stokkes for hver deltaker?
<!-- id: shuffle -->

Ja. **Bland alternativene for hver deltaker** virker på flervalg, bildevalg og quiz med valg. Hver person får sin egen faste rekkefølge, storskjermen beholder rekkefølgen fra redigeringsverktøyet, og resultatene påvirkes ikke.

### Kan jeg spørre hvor sikre folk er?
<!-- id: confidence -->

Ja. Flervalg, bildevalg, ja/nei og quiz med valg kan be deltakerne oppgi hvor sikre de er sammen med svaret.

### Kan et lysbilde ha nedtelling?
<!-- id: countdown -->

Ja, alle lysbilder unntatt quizspørsmål: 10 sekunder til 30 minutter. Ved null kan den stenge svarene eller bare vise klokken. Se [countdown](USAGE.md#countdown).

## Quiz
<!-- category: quizzes -->

### Hvordan lager jeg en quiz?
<!-- id: make-quiz -->

Legg til et **Quiz**-lysbilde, merk av riktig svar og angi tidsgrense og poeng. Legg til et **Resultatliste**-lysbilde der du vil vise stillingen.

### Hvilke typer quizspørsmål finnes?
<!-- id: quiz-kinds -->

Flervalg, sant eller usant, skriv svaret, riktig rekkefølge, nærmeste tall, finn parene, sorter i grupper, nål på bildet og vurdert fritekst. Se [quiz types](USAGE.md#quiz-types).

### Hvordan regnes quizpoengene ut?
<!-- id: quiz-scoring -->

Et riktig svar gir mellom 100 % av poengene (svart med en gang) og 50 % (ved fristen). Feil svar gir ingenting. Noen typer gir delvis uttelling, for eksempel andelen elementer i riktig rekkefølge.

### Hvor lenge kan et quizspørsmål vare?
<!-- id: quiz-time -->

Fra 5 til 300 sekunder; et vurdert fritekstspørsmål opptil 900 sekunder. Når tiden er ute, vises svaret automatisk, eller du viser det tidligere.

### Kan deltakerne endre et quizsvar?
<!-- id: quiz-final -->

Nei. Quizsvar er endelige. De fleste andre spørsmålstyper kan endres til du stenger avstemningen.

### Kan det riktige svaret lekke ut før det avsløres?
<!-- id: quiz-no-leak -->

Nei. Serveren holder tilbake riktige alternativer, godkjente svar, rekkefølger, par, grupper, tall og forklaringer til avsløringen, så ingenting på mobilene eller storskjermen røper dem.

### Kan jeg forklare svaret?
<!-- id: quiz-explanation -->

Ja. Hvert quizspørsmål kan ha en forklaring på opptil 1000 tegn. Den vises etter avsløringen på storskjermen og mobilene, og i eksportene.

### Godtas skrivefeil i spørsmål der man skriver svaret?
<!-- id: type-answer-typos -->

Store og små bokstaver, aksenter, tegnsetting og ekstra mellomrom ignoreres alltid. Med **omtrentlig samsvar** slått på teller også små skrivefeil: én feil bokstav fra fire bokstaver, to fra åtte.

### Hvordan vurderer jeg fritekstsvar i en quiz?
<!-- id: grade-free-text -->

Svar som stemmer med et godkjent svar, vurderes automatisk. Resten venter i fanen **Vurdering** i foredragsholderkonsollen, der du merker dem som riktige, delvis riktige eller feil, med en valgfri kommentar.

### Kan folk spille i lag?
<!-- id: teams -->

Ja. Slå på **Spill quiz i lag** i innstillingene, med 2–12 lag. Deltakerne velger et lag eller fordeles automatisk, og resultatlisten viser lagenes stilling. Se [team play](USAGE.md#team-play).

### Hvilke navn vises på resultatlisten?
<!-- id: leaderboard-names -->

Kallenavn hvis du lar deltakerne velge et; ellers vennlige pseudonymer som "Modig oter". Ekte navn vises aldri.

### Kan jeg bruke quizspørsmål på nytt?
<!-- id: reuse-quiz -->

Ja. Lagre spørsmål eller hele quizsett i katalogen, eller sett inn ferdige quizsett derfra. Katalogen kan også trekke tilfeldige spørsmål fra et sett.

## Presentere
<!-- category: presenting -->

### Hvordan begynner jeg å presentere?
<!-- id: start-presenting -->

Klikk **Presenter**. Foredragsholderkonsollen åpnes på datamaskinen din, og storskjermen åpnes i et annet vindu eller en annen fane; legg den på projektoren. Trykk **Start** når du er klar.

### Hva ser deltakerne før jeg starter?
<!-- id: before-start -->

De ser "Venter på foredragsholderen" til du starter. Etter at du har stoppet, ser de det igjen.

### Hvilke hurtigtaster har konsollen?
<!-- id: console-shortcuts -->

\`→\`, \`Mellomrom\` eller \`PageDown\` neste, \`←\` eller \`PageUp\` forrige, \`R\` resultater, \`L\` lås avstemningen, \`H\` skjul linjen for å bli med, \`T\` nedtelling, \`F\` fullskjerm, \`Q\` spørsmål, \`C\` projektormodus, \`J\` QR-kode for å bli med, \`W\`, \`B\` og \`E\` start-, pause- og sluttskjerm, \`+\`, \`-\` og \`0\` zoom, og \`?\` for hjelpen. Fanen **Hurtigtaster** i hjelpen viser alle.

### Fungerer en presentasjonsklikker?
<!-- id: clicker -->

Ja. Klikkere som sender PageUp og PageDown, virker uten videre.

### Hvordan skjuler jeg resultatene til jeg er klar?
<!-- id: hide-results -->

Slå på *skjul resultater* for presentasjonen, eller veksle resultatene per lysbilde med \`R\` eller knappen. Deltakerne og storskjermen ser ingenting før du viser dem.

### Hvordan stopper jeg nye svar?
<!-- id: lock-voting -->

Trykk \`L\` eller **Steng avstemningen**. Resultatene blir stående på skjermen mens dere diskuterer dem, og \`L\` åpner avstemningen igjen.

### Hvordan stiller jeg det samme spørsmålet på nytt?
<!-- id: reset-slide -->

**Tilbakestill** starter en ny runde av det gjeldende lysbildet. Tidligere svar arkiveres i stedet for å vises, og blir værende i analysene.

### Kan jeg legge til et spørsmål underveis i økten?
<!-- id: follow-up -->

Ja. **Still oppfølgingsspørsmål** setter inn et flervalgsspørsmål eller et åpent spørsmål etter det gjeldende lysbildet og kan åpne det med en gang. Deltakerne beholder plassen sin. Se [ask a follow-up](USAGE.md#ask-a-follow-up).

### Kan jeg styre presentasjonen fra mobilen?
<!-- id: phone-remote -->

Ja. **Mobilfjernkontroll** i konsollen viser en QR-kode; skann den, så får mobilen store knapper for Forrige og Neste, resultater, avstemning, tidtakere, notater og moderering av spørsmål. Lenken er personlig og gjelder i 12 timer. Se [phone remote](USAGE.md#phone-remote).

### Hva er projektormodus?
<!-- id: projector-mode -->

En variant av temaet med høy kontrast for blasse projektorer: ensfarget bakgrunn, maksimal tekstkontrast og tykkere diagramlinjer. Trykk \`C\` eller bruk kortet **Storskjerm**. Se [projector mode and zoom](USAGE.md#projector-mode-and-zoom).

### Teksten er for liten for bakerste rad. Hva kan jeg gjøre?
<!-- id: zoom -->

Zoom storskjermen fra konsollen med \`+\`, \`-\` og \`0\` (50 til 300 %), eller zoom bare én skjerm fra dens eget vindu.

### Kan jeg vise ett svar stort?
<!-- id: show-answer-large -->

Ja. Klikk på et fritekstsvar eller et spørsmål i konsollens liste, eller på storskjermen, for å vise det stort på alle storskjermer. \`Esc\` lukker det.

### Hvordan viser jeg QR-koden for å bli med igjen underveis i økten?
<!-- id: show-qr -->

Trykk \`J\` eller **Vis QR**: en QR-kode i fullskjerm dekker storskjermen til du trykker igjen. Klikk på en QR-kode du ser som foredragsholder, for å forstørre den bare i det vinduet.

### Kan jeg gå videre til en annen presentasjon i løpet av en økt?
<!-- id: links-between -->

Ja. Lysbilder kan ha lenker til andre presentasjoner, og en presentasjon kan angi den neste. Storskjermen og mobilene følger med, og hver presentasjon beholder sine egne resultater. Se [links between presentations](USAGE.md#links-between-presentations).

### Hvordan avslutter jeg økten?
<!-- id: end-session -->

Trykk **Stopp**. Deltakerne ser "Venter på foredragsholderen", og resultatene er fortsatt tilgjengelige på resultatsiden. Å vise en sluttskjerm først er en vennlig måte å avrunde på.

### Hvordan kjører jeg den samme presentasjonen igjen med tomme resultater?
<!-- id: new-session -->

Bruk **Ny sesjon** på presentasjonskortet eller i konsollen. De tidligere svarene blir lagret som en egen økt.

## Publikum og deltakelse
<!-- category: audience -->

### Hvordan blir deltakerne med?
<!-- id: how-join -->

De skanner QR-koden på storskjermen, eller åpner Plenum-adressen deres og skriver inn koden. Mellomrom og bindestreker i koden spiller ingen rolle, og det gjør heller ikke store og små bokstaver.

### Kan jeg velge min egen deltakerkode?
<!-- id: custom-code -->

Ja. **Endre kode** i konsollens toppfelt eller under **Innstillinger → Hvordan bli med** godtar 4–12 bokstaver eller sifre, for eksempel \`BIOLOGI7\`. Koden må være ledig på serveren og ikke være støtende.

### Kan jeg hindre at koden blir gitt videre?
<!-- id: qr-only -->

Ja. **Bli med bare via QR-kode eller lenke** erstatter koden med en QR-kode og en lenke som bærer en lang tilfeldig nøkkel. Å skrive inn en kode virker da ikke. Se [QR-only joining](USAGE.md#session-code-and-qr-only-joining).

### Hva gjør jeg hvis kameraappen på mobilen ikke leser QR-koder?
<!-- id: qr-in-app -->

Trykk **Bli med via QR-kode** på siden for å bli med: Plenum ber om kameraet og leser koden selv. Det krever en sikker (HTTPS-)forbindelse.

### Er deltakerne anonyme?
<!-- id: anonymous -->

Ja, som standard. En tilfeldig identifikator i nettleseren gjør at en ny innlasting ikke mister stemmen, og hindrer dobbeltstemming. Kallenavn er valgfrie, og eksamensmodus lagrer bare et pseudonym.

### Kan deltakerne endre svaret sitt?
<!-- id: change-answer -->

De fleste svar kan endres til du stenger avstemningen: valg, skalaer, rangeringer, poeng, tall, glidebrytere, matriser, nåler og skjemaer. Quizsvar er endelige.

### Hva skjer ved dårlig wifi?
<!-- id: bad-wifi -->

Mobilen lagrer først hvert svar og sender det når den kan, og serveren teller et svar som sendes på nytt, bare én gang. Mobilen viser *Venter på forbindelse*, *Sendt* eller *Svaret ditt er lagret*.

### Kan deltakerne stille spørsmål?
<!-- id: participants-ask -->

Ja, når spørsmål (Q&A) er slått på. De kan spørre på hvilket som helst lysbilde og stemme opp andres spørsmål. Med moderering slått på venter spørsmålene på godkjenningen din.

### Kan deltakerne sende emoji-reaksjoner?
<!-- id: reactions -->

Ja, med **Innstillinger → Emoji-reaksjoner** slått på. Et trykk på en emoji får den til å sveve opp over storskjermen. Du kan velge ditt eget sett på opptil 8 emoji, eller slå av reaksjoner på et lysbilde. Se [emoji reactions](USAGE.md#emoji-reactions).

### Hvor mange kan bli med?
<!-- id: how-many -->

Opptil 10 000 per presentasjon som standard; administratoren bestemmer grensen. Store arrangementer kan kjøre på flere servere sammen.

### Kan deltakerne gjøre teksten større?
<!-- id: participant-text-size -->

Ja. Knappen **T** øverst på mobilen endrer tekststørrelsen fra 80 til 200 %, uavhengig av nettleserens zoom.

### Kan deltakerne svare i sitt eget tempo?
<!-- id: self-paced -->

Ja. Sett presentasjonen til publikums tempo: deltakerne svarer da på alle spørsmålene når det passer dem, for eksempel i en emneevaluering. Hoppelogikk kan sende dem ulike veier. Se [self-paced surveys](USAGE.md#self-paced-surveys-audience-pace).

### Kan bare bestemte personer delta?
<!-- id: exam-mode -->

Ja. Eksamensmodus ber deltakerne logge inn med organisasjonens konto og kan begrense dem til e-postdomener eller grupper. Plenum lagrer bare et pseudonym. Se [exam mode](USAGE.md#exam-mode-participant-sign-in).

### Kan deltakerne se hvor langt de har kommet i presentasjonen?
<!-- id: progress-meter -->

Ja. **Innstillinger → Fremdrift på deltakernes skjermer** viser en fremdriftsmåler på mobilene, i en av åtte utforminger, for eksempel "Spørsmål 3 av 8".

### Kan deltakerne laste ned sine egne svar?
<!-- id: download-my-answers -->

Ja. **Last ned svarene mine** på mobilen gir dem svarene deres som JSON eller som et dokument.

## Resultater og eksport
<!-- category: results -->

### Hvor ser jeg resultatene?
<!-- id: where-results -->

Åpne **Resultater** på presentasjonskortet eller i redigeringsverktøyet. Resultatsiden viser resultatene for hvert lysbilde og hele listen med spørsmål.

### Hvilke eksportformater finnes?
<!-- id: export-formats -->

CSV, Excel, PDF, PowerPoint og Markdown, og under **Flere formater** også Word, RTF, SVG og JPG. Se [export formats](USAGE.md#export-formats).

### Viser eksportene hvem som svarte hva?
<!-- id: export-identities -->

Nei. Deltakerne vises bare som pseudonymer som \`P-1a2b3c4d\` i CSV og Excel, og dokumentene inneholder ingen identiteter, e-postsvar eller navn fra spørsmålene.

### Hvorfor ser æ, ø og å feil ut i Excel?
<!-- id: csv-letters -->

Det skal de ikke: CSV-eksporten starter med et UTF-8-byte-rekkefølgemerke slik at Excel viser å, ä, ö, æ og ø. Hvis de likevel ser feil ut, bruk Excel-eksporten (XLSX).

### Hvorfor viser PDF-en et spørsmålstegn i stedet for emoji?
<!-- id: pdf-emoji -->

PDF-skriftene har ikke emoji. PowerPoint og Markdown beholder emoji; JPG viser dem som bokser.

### Hvordan sammenligner jeg hvordan ulike grupper svarte?
<!-- id: breakdown -->

Bruk **Del opp etter…** på resultatsiden: del deltakerne etter et enkeltvalgsspørsmål og sammenlign svarene deres på et annet spørsmål. Små grupper slås sammen for å beskytte anonymiteten. Se [break down by](USAGE.md#break-down-by).

### Hva gjør "Vis spredning"?
<!-- id: spread -->

Den viser hvor enige folk var: boksplott, kvartiler og standardavvik for tall og skalaer, og konfidensintervaller for valg. Se [spread of the answers](USAGE.md#spread-of-the-answers).

### Hvordan deler jeg resultater med folk som ikke har konto?
<!-- id: share-results -->

**Del resultater** lager en skrivebeskyttet lenke til de godkjente samlede resultatene, direkte eller som et frosset øyeblikksbilde, med en utløpsdato. Du kan trekke den tilbake når som helst. Se [sharing results](USAGE.md#sharing-results).

### Hvordan sletter jeg resultatene?
<!-- id: erase-results -->

**Slett resultater** sletter alle deltakerdata i presentasjonen permanent, inkludert alle økter. En rettslig sperre eller en godkjenningsregel fra administratoren kan stoppe eller utsette det.

### Hvor lenge tas resultatene vare på?
<!-- id: retention -->

Deltakerdata slettes automatisk etter organisasjonens lagringstid, 180 dager som standard. **Lagringstid** på resultatsiden kan angi en annen periode for én presentasjon hvis administratoren tillater det.

### Hvorfor viser noen like svar et antall?
<!-- id: identical-answers -->

Åpne svar som flere har skrevet likt, vises én gang med et ×N-merke, de vanligste først. Når du modererer et slikt svar, godkjennes eller skjules alle kopiene.

### Kan jeg laste ned selve presentasjonen?
<!-- id: download-presentation -->

Ja. Innstillingene i redigeringsverktøyet laster den ned som YAML, JSON eller Markdown, som kan importeres igjen. **Flere formater** gir lysbildene som PDF, PowerPoint, Word, RTF, SVG eller JPG.

### Kan jeg se resultatene fra en tidligere økt?
<!-- id: earlier-session-results -->

Ja. Listen **Økt** på resultatsiden viser de gjeldende resultatene eller en tidligere økt; alle diagrammer og nedlastinger bruker den da.

## Rapporter og analyse
<!-- category: analytics -->

### Hva er rapportbyggeren?
<!-- id: report-builder -->

Den setter sammen en rapport av delene du velger: sammendrag, resultater, oppdelinger, quiz og resultatliste, spørsmål, temaer og innsikt, for én eller flere økter, som PDF, PowerPoint, Excel, CSV eller Markdown. Se [report builder](USAGE.md#report-builder).

### Kan jeg lagre en rapport?
<!-- id: save-report -->

Ja. **Lagre rapport** lagrer valgene på presentasjonen; en lagret rapport bygges av de gjeldende dataene hver gang noen laster den ned.

### Hva er "Analyse over tid"?
<!-- id: analytics-over-time -->

Den sammenligner svarene på den samme presentasjonen på tvers av økter, runder og kull, for eksempel et emne som gis hvert semester, og viser trender. Se [analytics over time](USAGE.md#analytics-over-time).

### Hva er et kull?
<!-- id: cohort -->

En etikett du gir økter som hører sammen, for eksempel "Kveldsgruppen". Økter med samme kull slås sammen når du sammenligner kull.

### Hva er innsikt i en økt?
<!-- id: session-insights -->

For én økt: svarprosent og frafall per spørsmål, mediantiden for å svare, for quizer hvor mange som svarte riktig og hvor godt hvert spørsmål skiller sterke fra svake deltakere, en tidslinje for deltakelsen og tall for spørsmålene.

### Hvorfor viser noen tall en strek?
<!-- id: small-groups -->

Tall for færre deltakere enn minste gruppestørrelse (5 som standard) skjules, slik at ingens svar kan regnes ut.

### Hvor finner jeg alle øktene?
<!-- id: sessions-tab -->

Fanen **Økter** øverst viser hver gjennomføring av presentasjonene du har lov til å se resultatene for, med filtre. Merk økter for å åpne, laste ned, rapportere eller sammenligne dem. Se [sessions](USAGE.md#sessions).

### Kan jeg laste ned resultatene fra flere økter samtidig?
<!-- id: download-sessions -->

Ja. Merk opptil 20 økter i fanen **Økter** og velg **Last ned resultater** med et format; hver økt blir en egen fil.

### Kan KI oppsummere svarene?
<!-- id: ai-summary -->

Hvis administratoren har koblet til en KI-modell, grupperer **Oppsummer svarene** åpne svar i temaer med sitater, og **Foreslå oppfølgingsspørsmål** foreslår neste spørsmål. Det er slått av som standard. Se [AI assistant](USAGE.md#ai-assistant-optional).

### Hvilke data får KI-assistenten?
<!-- id: ai-data -->

Presentasjonens tittel, spørsmålenes titler og teksten i svarene, med e-postadresser, telefonnumre og fødselsnumre maskert. Aldri deltaker-id-er, kallenavn, e-postsvar eller skjulte oppføringer. Du kan reservere en presentasjon helt.

### Hva er temaer i åpne svar?
<!-- id: open-text-themes -->

Plenum grupperer fritekstsvar etter felles nøkkelord, uten KI. Temaene vises på resultatsiden og i konsollen, aldri på storskjermen eller mobilene.

### Teller en generalprøve med i statistikken?
<!-- id: rehearsal-stats -->

Nei. Ingenting fra en generalprøve eller demo havner i resultater, eksporter, analyser, bruksoversikten eller læringsplattformens karakterbok.

## Deling og samarbeid
<!-- category: sharing -->

### Hvordan deler jeg en presentasjon med en kollega?
<!-- id: share-colleague -->

Åpne **Del** på presentasjonen, skriv kollegaens navn eller adresse og velg en rolle: leser, redaktør eller medeier. Se [sharing with colleagues](USAGE.md#sharing-with-colleagues).

### Hva kan hver delingsrolle gjøre?
<!-- id: share-roles -->

En **leser** ser presentasjonen og resultatene og kan eksportere dem. En **redaktør** kan i tillegg redigere og presentere. En **medeier** kan i tillegg dele, slette resultater og slette presentasjonen.

### Kan jeg dele med en hel gruppe?
<!-- id: share-group -->

Ja. Under **Grupper med tilgang** velger du en gruppe, for eksempel "Matematikklærere", og en rolle. Hvert medlem får den rollen; den sterkeste tilgangen gjelder når noen har flere.

### Kan flere redigere samtidig?
<!-- id: co-editing -->

Ja. Endringer på ulike lysbilder slås sammen automatisk. Bare når to personer endrer det samme lysbildet, velger du **Behold min** eller **Ta deres**. Se [editing together](USAGE.md#editing-together).

### Hvordan ser jeg hvem andre som redigerer?
<!-- id: who-is-here -->

De runde initialene ved siden av tittelen viser hvem som har presentasjonen åpen, og et blyantmerke viser lysbildet noen arbeider med.

### Kan noen andre moderere spørsmålene?
<!-- id: q-and-a-moderators -->

Ja. Del presentasjonen med rollen **Kan moderere spørsmål og se resultater**. Moderatorer arbeider i moderatorvisningen og kan ikke redigere eller presentere. Se [moderating Q&A as a team](USAGE.md#moderating-qa-as-a-team).

### Kan paneldeltakere se bare sine egne spørsmål?
<!-- id: speaker-view -->

Ja. Tildel spørsmål til en taler; talervisningen ("Mine spørsmål") viser bare spørsmålene som er tildelt den personen.

### Hvor er presentasjonene andre har delt med meg?
<!-- id: shared-with-me -->

Under **Delt med meg** på forsiden, med eierens navn og rollen din. **Fjern fra listen min** forlater en delt presentasjon.

### Kan jeg gi kolleger beskjed på e-post?
<!-- id: share-email -->

Kryss av for **Gi beskjed på e-post** når du deler; de får en kort melding med en lenke, hvis e-post er satt opp på serveren.

### Kan analytikere redigere delte presentasjoner?
<!-- id: analyst-share -->

Nei. En deling gir aldri mer enn personens egen rolle, så analytikere kan bare være lesere.

### Hvordan publiserer jeg en mal for organisasjonen min?
<!-- id: publish-template -->

Velg **Publiser som mal** i redigeringsverktøyet, hvis du har lov til å publisere. Malen er et øyeblikksbilde: senere endringer påvirker den ikke, og ingen resultater eller deltakere kopieres.

### Kan jeg flytte en presentasjon til en annen Plenum-server?
<!-- id: move-presentation -->

Ja. Eksporter den som YAML, JSON eller Markdown og importer den på den andre serveren. Lenker til andre presentasjoner beholdes og merkes som brutte hvis målene mangler.

## Katalog og maler
<!-- category: templates -->

### Hva er innholdskatalogen?
<!-- id: catalogue -->

Et felles bibliotek med spørsmål, lysbilder, quizsett og maler som du og kollegene dine bruker på nytt. Åpne **Katalog** i den øverste navigasjonen. Se [content catalogue](USAGE.md#content-catalogue).

### Hvordan setter jeg inn spørsmål fra katalogen?
<!-- id: insert-from-catalogue -->

Velg **Fra katalogen** i lysbildelisten i redigeringsverktøyet, velg innholdet og sett det inn. Versjonen på presentasjonens språk brukes når den finnes.

### Hvordan lagrer jeg et lysbilde i katalogen?
<!-- id: save-to-catalogue -->

Bruk **Lagre i katalogen** under lysbildet i redigeringsverktøyet og velg tittel, etiketter og hvem som kan se det.

### Hva er startinnholdet?
<!-- id: starter-content -->

En ny installasjon fyller katalogen én gang med ferdig innhold: en spørsmålsbank med omkring 320 spørsmål på alle fem språkene, svenske standardspørsmål og de innebygde eksempelspørsmålene.

### Blir innholdet i katalogen gjennomgått?
<!-- id: catalogue-review -->

Hvert element har nummererte versjoner som går fra utkast via gjennomgang til godkjent, og gjennomgåere godkjenner dem. En administrator kan tillate at bare godkjente elementer settes inn i presentasjoner.

### Kan katalogen velge tilfeldige spørsmål?
<!-- id: random-questions -->

Ja. **Tilfeldige spørsmål** i innstillingene i redigeringsverktøyet trekker spørsmål fra katalogen for hver økt, fra et quizsett eller etter etiketter og vanskelighetsgrad. En presentasjon i eget tempo kan også stokke rekkefølgen på spørsmålene for hver deltaker.

### Hvordan finner jeg en mal?
<!-- id: find-template -->

**Maler** på forsiden har et søkefelt og filtre for formål, innhold, lengde, språk og målgruppe. Antall treff leses opp for skjermlesere. Se [finding a template](USAGE.md#finding-a-template).

### Hvilke innebygde maler finnes?
<!-- id: builtin-templates -->

Dusinvis, for møter, klasserom, workshoper, retrospektiver, quizer, spørreundersøkelser, kurs og arrangementer, én per stiltema, og noen på svensk, norsk, dansk og finsk. Se [templates](USAGE.md#templates).

### Hvem kan publisere maler for organisasjonen?
<!-- id: who-publishes -->

Administratorer som standard. En administrator kan la foredragsholdere publisere også. Administratorer kan også fremheve og avpublisere maler.

### Kopierer en mal resultater eller deltakere?
<!-- id: template-contents -->

Nei. En mal inneholder bare lysbilder og innstillinger. En ny presentasjon fra den får sin egen deltakerkode og ingen resultater.

### Kan jeg eksportere elementer fra katalogen?
<!-- id: catalogue-export -->

Ja, som YAML eller JSON, og som dokumenter eller bilder under **Flere formater**. **Importer** på katalogsiden leser en slik fil inn i en annen katalog.

## Bilder, video og lyd
<!-- category: media -->

### Hvilke bildeformater kan jeg laste opp?
<!-- id: image-formats -->

PNG, JPEG, GIF og WebP, opptil 5 MiB som standard.

### Hva er bildebiblioteket?
<!-- id: picture-library -->

Innebygde ikoner, utklipp, animasjoner, avatarer og emoji, alle tegnet for Plenum og søkbare på fem språk. **Fra biblioteket** står ved siden av **Last opp bilde** overalt der et bilde kan settes inn. Se [picture library](USAGE.md#picture-library).

### Trenger bilder alternativ tekst?
<!-- id: alt-text -->

Bilder som bærer mening, bør ha det. Alternativer i bildevalg og bildeelementer trenger alltid alternativ tekst; et bilde på et lysbilde som bare er pynt, kan merkes som **Dekorativt bilde (ingen alternativ tekst)**.

### Spilles animasjoner i det uendelige?
<!-- id: animations -->

Nei. En animasjon spilles i noen sekunder og hviler så på stillbildet sitt. Den blinker aldri, og med redusert bevegelse vises den stille.

### Kan jeg legge til en video?
<!-- id: video -->

Ja. Last opp en MP4- eller WebM-fil (opptil 50 MB som standard) med valgfrie WebVTT-undertekster, eller lim inn en adresse fra YouTube, Vimeo eller PeerTube hvis administratoren har slått på den tjenesten. Se [video on slides](USAGE.md#video-on-slides).

### Spilles en video av på deltakernes mobiler?
<!-- id: video-phones -->

Bare hvis du krysser av for **Tilby også videoen på mobilene**. Selv da lastes ingenting ned før deltakeren trykker på spill av.

### Kan en presentasjon spille lyd?
<!-- id: sound -->

Ja. Lysbilder kan ha en startlyd og et lydspor, presentasjonen et bakgrunnsspor, og hendelser som nedtellingen eller avsløringen sine egne lyder, på storskjermen, mobilene eller begge. Se [sound](USAGE.md#sound).

### Hvilke lydfiler kan jeg laste opp?
<!-- id: audio-formats -->

MP3, M4A/AAC, Ogg (Opus eller Vorbis) og WAV, opptil 20 MB og 30 minutter som standard.

### Hvorfor er det ingen lyd på storskjermen?
<!-- id: no-sound -->

Nettlesere blokkerer lyd til noen klikker på siden. Storskjermen viser da **Denne presentasjonen har lyd**: klikk **Slå på lyden**. Sjekk også at storskjermen ikke er dempet i konsollen.

### Kan deltakerne slå av lyden?
<!-- id: phone-sound -->

Ja. Mobilene er stille til deltakeren trykker **Slå på lyd**, og de kan dempe eller endre volumet når som helst.

### Kan organisasjonen min dele lyder?
<!-- id: org-sounds -->

Ja. Hvis du har lov til å publisere maler, legger **Del med organisasjonen min** en av opplastingene dine til i fanen **Organisasjonen** i lydbiblioteket.

## Tilgjengelighet
<!-- category: accessibility -->

### Er Plenum universelt utformet?
<!-- id: accessible -->

Plenum sikter mot WCAG 2.1 AA. Hver visning testes med automatiske tilgjengelighetskontroller i lyst og mørkt tema, og de kjente begrensningene er dokumentert med løsninger.

### Kan alt gjøres med tastaturet?
<!-- id: keyboard -->

Ja. Hver kontroll kan nås med tastaturet, også å plassere nåler, ordne elementer, rutenettet i bildebiblioteket og hjelpen. Fokus er alltid synlig.

### Leser skjermlesere opp direkte resultater?
<!-- id: screen-readers -->

Diagrammer har tabeller med de samme tallene, ordskyer har en ordtabell, og endringer som nye spørsmål, tidtakere og antall svar annonseres høflig, ikke hvert sekund.

### Finnes det en modus med høy kontrast?
<!-- id: high-contrast -->

Ja. **Konto → Utseende** har et tema med høy kontrast for appen, presentasjoner kan bruke temaet \`contrast\`, og projektormodus gir storskjermen høy kontrast.

### Tar Plenum hensyn til redusert bevegelse?
<!-- id: reduced-motion -->

Ja. Med redusert bevegelse innstilt i operativsystemet vises animasjoner stille, ord i ordskyer vises uten animasjon, og pulsen i nedtellingens siste sekunder stopper.

### Finnes det skrifter for lesere med nedsatt syn eller dysleksi?
<!-- id: legible-fonts -->

Ja. Atkinson Hyperlegible er laget for nedsatt syn og Lexend for lesbarhet; velg dem i fanen **Design** i redigeringsverktøyet.

### Er en tidtaker tilgjengelig for alle?
<!-- id: timers -->

Korte tidsgrenser kan utestenge folk som trenger mer tid. Bruk en romslig grense, **+30 s**, eller *Vis bare klokken*. Skjermlesere hører tiden noen få ganger, ikke hvert sekund.

### Hva er ikke helt tilgjengelig ennå?
<!-- id: limitations -->

Spørsmål med nål på bilde forutsetter at man ser bildet, PDF-rapporter er ikke merket, og lyd har transkripsjoner, men ikke synkroniserte undertekster. Tilby alternativer, for eksempel flervalg i stedet for en nål.

### Bærer farger alene informasjon?
<!-- id: colour-alone -->

Nei. Mappefarger, etiketter, resultater og endringer har alltid tekst, tall eller symboler, og hvert tema oppfyller kontrastkravene.

### Kan jeg sjekke kontrasten i profilfargene mine?
<!-- id: brand-contrast -->

De innebygde temaene er testet, men Plenum kan ikke sjekke alle egne kombinasjoner. Profilfarger ignoreres i projektormodus, og ikonfarger med for lav kontrast får en advarsel i bildevelgeren.

### Hvordan melder jeg et tilgjengelighetsproblem?
<!-- id: report-a11y -->

Kontakt organisasjonens støtteadresse og oppgi visningen, enheten, nettleseren og hjelpemiddelet du bruker.

## Språk
<!-- category: languages -->

### Hvilke språk snakker Plenum?
<!-- id: languages -->

Engelsk, svensk, norsk bokmål, dansk og finsk, for grensesnittet, deltakervisningen og de genererte tekstene.

### Hva er publikumsspråket?
<!-- id: audience-language -->

Hver presentasjon har sitt eget språk for alt publikum ser: mobiler, storskjermen, innbygginger og rapporter. Det er uavhengig av ditt eget grensesnittspråk. Se [the audience language](USAGE.md#the-audience-language).

### Kan jeg vise en finsk økt fra et norsk grensesnitt?
<!-- id: mixed-languages -->

Ja. Sett presentasjonens språk til finsk under **Innstillinger → Språk**. Konsollen din forblir på norsk mens publikum ser finsk.

### Hvilket språk får en ny presentasjon?
<!-- id: new-presentation-language -->

Grensesnittspråket ditt. Endre det under **Innstillinger** før du deler koden.

### Kan deltakerne velge sitt eget språk?
<!-- id: participant-language -->

Siden for å bli med starter på nettleserens språk og har en språkmeny. Etter at de har blitt med, viser mobilene presentasjonens publikumsspråk.

### På hvilket språk er eksportene?
<!-- id: export-language -->

Rapporter som PDF, PowerPoint og Word bruker publikumsspråket. CSV, Excel og JSON beholder engelske arknavn og kolonneoverskrifter slik at skript kan lese dem.

### Er hjelpen og de vanlige spørsmålene oversatt?
<!-- id: help-languages -->

Hjelpen, veiledningen Kom i gang og disse spørsmålene finnes på alle fem språkene. Brukerveiledningen og listen over endringer er på engelsk, og hjelpen sier fra om det.

### Er spørsmålsbanken oversatt?
<!-- id: bank-languages -->

Spørsmålsbanken i katalogen har hvert spørsmål på alle fem språkene, skrevet for hvert språk, og versjonene er koblet sammen.

### Hvordan virker sammenslåing av ord på andre språk?
<!-- id: merge-languages -->

**Slå sammen like ord** fjerner vanlige flertallsendelser på presentasjonens språk, for eksempel svensk *-ar*, *-or* og *-er* eller finsk *-t*, og ignorerer aksenter og store og små bokstaver.

### Kan jeg skrive egne oversettelser av en presentasjon?
<!-- id: translate-presentation -->

En presentasjon har ett publikumsspråk. For flere språk lager du en kopi per språk, eller bruker språkversjonene av spørsmålene i katalogen.

## Integrasjoner
<!-- category: integrations -->

### Kan jeg bruke Plenum med PowerPoint?
<!-- id: powerpoint -->

Ja. Kjør PowerPoint og storskjermen side om side, eller bruk Plenum-tillegget som viser den levende storskjermen på et lysbilde og kan bytte Plenum-lysbilde i takt med PowerPoint-lysbildene dine. Administratoren installerer tillegget.

### Kan jeg bruke Plenum med Google Presentasjoner?
<!-- id: google-slides -->

Ja. Tillegget for Google Presentasjoner setter inn QR-koden for å bli med og åpner foredragsholdervisningen. **Importer fil → Google Presentasjoner** gjør en presentasjon om til en Plenum-presentasjon.

### Kan jeg bruke Plenum i Teams eller Zoom?
<!-- id: teams-zoom -->

Ja. Del storskjermvinduet i møtet, eller bruk Teams-møteappen eller Zoom-appen slik at deltakerne svarer inne i møtet. **Bruk i…** i konsollen har fremgangsmåten for hver av dem.

### Hva er en innbyggingslenke?
<!-- id: embed-link -->

En skrivebeskyttet storskjerm for en intranettside, en læringsplattform eller en møteapp. Den kan ikke bytte lysbilde eller moderere, og den viser ingenting storskjermen ikke viser. Den utløper etter 30 dager som standard og kan trekkes tilbake.

### Kan jeg bruke Plenum i Moodle eller Canvas?
<!-- id: lms -->

Ja, hvis administratoren har koblet til læringsplattformen med LTI 1.3. Du legger til Plenum som en aktivitet, studentene blir med uten kode, og quizpoeng kan sendes til karakterboken. Se [from a course in an LMS](USAGE.md#from-a-course-in-moodle-canvas-or-another-lms).

### Når sendes karakterer til læringsplattformen?
<!-- id: lms-grades -->

Når du stopper økten. **Resultater → Karakterer i læringsplattformen** viser hver students status, og **Send karakterer til LMS** sender dem på nytt etter at du har vurdert fritekstsvar.

### Kan jeg importere fra Kahoot eller Mentimeter?
<!-- id: kahoot-mentimeter -->

Ja. Kahoots regnearkmal for quiz importeres som quizspørsmål. En resultateksport fra Mentimeter importerer spørsmålenes titler, typer og alternativer så godt det lar seg gjøre; quizspørsmål blir flervalg.

### Finnes det et API?
<!-- id: api -->

Ja, Plenum har et dokumentert HTTP-API for presentasjoner, direktestyring og resultater. Skript logger inn med en Plenum-konto og kan for eksempel importere en presentasjon fra YAML, starte den og eksportere resultatene.

### Hvilke integrasjoner har organisasjonen min?
<!-- id: which-integrations -->

**Bruk i…** i konsollen og redigeringsverktøyet viser en fane for PowerPoint, Google Presentasjoner, Teams og Zoom, og sier fra når administratoren har slått av en av dem.

### Hvorfor viser tillegget "lenken er utløpt"?
<!-- id: addin-expired -->

Innbyggingslenken er utløpt eller trukket tilbake. Lag en ny i **Bruk i…** og lim den inn i innstillingene for tillegget.

### Kan PowerPoint-tillegget bytte Plenum-lysbilder?
<!-- id: addin-remote -->

Ja, hvis du limer inn lenken til mobilfjernkontrollen din i tillegget og kobler PowerPoint-lysbilder til Plenum-lysbilder. Fjernkontroll-lenken blir på datamaskinen din, aldri i filen.

## Administrasjon
<!-- category: administration -->

### Hvordan legger jeg til brukere?
<!-- id: add-users -->

Opprett kontoen under **Admin → Brukere**, eller kryss av for å sende en invitasjon på e-post slik at personen velger sitt eget passord. Felles pålogging og SCIM kan opprette kontoer automatisk.

### Hvordan gjør jeg noen til administrator?
<!-- id: make-admin -->

Endre rollen under **Admin → Brukere**. Den siste administratoren kan ikke fjernes eller degraderes.

### Hva er enheter og enhetsadministratorer?
<!-- id: units -->

Enheter danner et tre av skoler eller avdelinger. En enhetsadministrator håndterer brukerne og gruppene i sin enhet og enhetene under den, og ser presentasjonene deres skrivebeskyttet. Se [units, groups and unit admins](USAGE.md#units-groups-and-unit-admins).

### Hvordan endrer jeg serverinnstillinger?
<!-- id: admin-settings -->

**Admin → Innstillinger** viser hele konfigurasjonen med standardverdier og verdier fra filen. Endre innstillinger og velg **Lagre endringer**; noen krever omstart, og noen kan bare angis i konfigurasjonsfilen. Se [server settings](USAGE.md#server-settings).

### Jeg stengte alle ute med en innstilling. Hva nå?
<!-- id: settings-lockout -->

Serveroperatøren kjører \`plenum settings reset\` på serveren, med eller uten nøklene som skal tilbakestilles. Plenum avviser også endringer som ville gjort at ingen administrator kan logge inn.

### Hvor er revisjonsloggen?
<!-- id: audit-log -->

**Admin → Revisjonslogg** viser pålogginger, brukerendringer, presentasjonsendringer, eksporter, slettinger, direktestyring og moderering. **Admin → Revisjonsloggens integritet** kontrollerer at loggen ikke er endret.

### Hvordan ser jeg hvor mye Plenum brukes?
<!-- id: usage-dashboard -->

**Admin → Bruk** viser økter, deltakere og aktive foredragsholdere per enhet og periode, bare som totaler, med nedlasting som CSV og Excel.

### Kan slettede presentasjoner gjenopprettes?
<!-- id: trash -->

Ja, når papirkurven er slått på: slettede presentasjoner og kontoer ligger i **Admin → Papirkurv** i et antall dager. Foredragsholdere kan gjenopprette sine egne fra siden **Konto**.

### Hva er en rettslig sperre?
<!-- id: legal-hold -->

En sperre på en presentasjon eller en konto slik at ingenting den omfatter, kan slettes, tømmes eller fjernes før sperren oppheves. Den settes under **Admin → Rettslige sperrer** med en begrunnelse og en saksreferanse.

### Kan slettinger kreve en ekstra administrator?
<!-- id: four-eyes -->

Ja. Med fireøyneprinsippet slått på sendes sletting av en konto eller av resultater til en annen administrator under **Admin → Godkjenninger**.

### Hvordan sjekker jeg serverens helse?
<!-- id: health -->

**Admin → Oversikt** viser versjon, database, pågående økter, minne og status for sandkassen. \`/healthz\`, \`/readyz\` og \`/metrics\` betjener overvåkingssystemer.

### Kan jeg slå av demokjøringer?
<!-- id: demo-off -->

Ja. **Admin → Innstillinger → Øving og demo** slår av demokjøringer for organisasjonen; generalprøver er fortsatt tilgjengelige.

## Sikkerhet og personvern
<!-- category: security -->

### Hvor lagres dataene?
<!-- id: data-location -->

På organisasjonens egen Plenum-server og databasen dens (SQLite, PostgreSQL eller MariaDB). Plenum sender ingenting til eksterne tjenester med mindre administratoren slår på e-post, felles pålogging, en integrasjon, KI eller videoinnbygging.

### Bruker Plenum informasjonskapsler eller sporing?
<!-- id: cookies -->

Plenum bruker en øktkapsel for påloggede personer og lagrer en deltakernøkkel i nettleseren. Det er ingen reklame eller sporing, og skriftene leveres av Plenum selv, ikke av Google Fonts.

### Hvordan lagres passord?
<!-- id: password-storage -->

Som Argon2id-hasher, aldri i lesbar form. Feil passord begrenses i takt, og gjentatte feil låser kontoen en stund.

### Er forbindelsen kryptert?
<!-- id: encryption -->

Plenum skal alltid leveres over HTTPS, enten av Plenum selv eller av en omvendt mellomtjener foran. Administratoren setter dette opp.

### Kan foredragsholderen se hvem som svarte hva?
<!-- id: presenter-sees-identity -->

Nei. Resultater, eksporter og analyser viser aldri hvem som svarte, med mindre du ber om et navn eller en e-postadresse i et skjemafelt. Kallenavn vises bare der deltakerne har valgt å oppgi et, for eksempel på en resultatliste eller ved et spørsmål.

### Er spørsmålene anonyme?
<!-- id: qa-anonymous -->

Ja, med mindre deltakeren har satt et kallenavn og velger å vise det.

### Kan en deltaker stemme to ganger?
<!-- id: vote-twice -->

Ikke fra samme nettleser: svarene er knyttet til en signert nøkkel, og et nytt svar erstatter det gamle. Den som er bestemt, kan bruke flere enheter, så bruk eksamensmodus for bindende avstemninger.

### Hvordan håndteres støtende ord?
<!-- id: profanity -->

Et filter maskerer støtende ord som standard; det kan i stedet blokkere slike svar eller slås av per presentasjon. Forhåndsmoderering holder svar unna storskjermen til de er godkjent.

### Hvem kan se presentasjonene mine?
<!-- id: who-sees-presentations -->

Du, personene og gruppene du deler dem med, og administratorer. Enhetsadministratorer ser presentasjonene i sine enheter skrivebeskyttet, og analytikere kan lese alle resultater.

### Er lenken til mobilfjernkontrollen trygg?
<!-- id: remote-safety -->

Den opptrer som deg for én presentasjon, utløper etter 12 timer og slutter å virke hvis rettighetene dine endres. **Tilbakekall alle fjernlenker** ugyldiggjør alle lenker på én gang. Den hemmelige delen havner aldri i serverloggene.

### Er det trygt å åpne selve hjelpen?
<!-- id: help-safety -->

Ja. Hjelpen viser dokumentasjonen som følger med Plenum-versjonen din, gjengitt som ren tekst og lenker; den kjører aldri kode fra dokumentene og åpner eksterne lenker i en ny fane.

### Hva logger Plenum om deltakerne?
<!-- id: participant-logs -->

Revisjonsloggen registrerer handlingene til foredragsholdere og administratorer. Den registrerer ikke hva deltakerne svarer, og deltakernøkler holdes utenfor loggene.

## Feilsøking
<!-- category: troubleshooting -->

### Deltakerne får "ingen økt med den koden". Hvorfor?
<!-- id: wrong-code -->

Sjekk koden på storskjermen: når en kode endres, slipper den gamle ikke lenger inn nye personer, og arkiverte eller slettede presentasjoner kan man ikke bli med i. I en presentasjon med bare QR-kode virker koden aldri: deltakerne må skanne QR-koden. Før du starter, ser de som blir med, "Venter på foredragsholderen".

### Storskjermen oppdateres ikke. Hva kan jeg gjøre?
<!-- id: screen-not-updating -->

Last inn storskjermvinduet på nytt. Hvis det fortsetter, kan nettverket eller en mellomtjener blokkere direkte oppdateringer; spør administratoren, som kan sjekke innstillingene for den omvendte mellomtjeneren.

### En deltaker sier at svaret ikke ble sendt. Hvorfor?
<!-- id: answer-not-sent -->

Svar avvises etter at du har gått videre, stengt avstemningen eller stoppet, eller når quiztiden er ute. Mobilen viser da en kort melding. Svar gitt uten nett sendes automatisk når mobilen er på nett igjen.

### Påloggingen virker, men jeg havner på påloggingssiden igjen. Hvorfor?
<!-- id: login-loop -->

Nettleseren forkastet øktkapselen, som regel fordi Plenum åpnes over vanlig \`http://\` mens den forventer HTTPS. Bruk HTTPS-adressen.

### QR-leseren på siden for å bli med starter ikke. Hvorfor?
<!-- id: camera-blocked -->

Kameraet krever en sikker forbindelse og tillatelse. Gi nettleseren tilgang til kameraet, eller skriv inn koden i stedet.

### Det går ikke å kopiere lenken for å bli med. Hva kan jeg gjøre?
<!-- id: clipboard-blocked -->

Noen nettlesere blokkerer utklippstavlen, for eksempel på en vanlig \`http://\`-adresse. Plenum viser da teksten markert i et felt: trykk \`Ctrl+C\` (\`Cmd+C\` på Mac).

### Hvorfor kan jeg ikke laste opp videoen min?
<!-- id: video-upload-fails -->

Videoer må være MP4 eller WebM og høyst 50 MB med mindre administratoren har endret grensen. Plenum konverterer ikke videoer, så bruk MP4 med H.264/AAC.

### Hvorfor ser jeg ikke KI-knappene?
<!-- id: no-ai-buttons -->

KI-assistenten er slått av med mindre administratoren kobler til en KI-modell, og den skjules for presentasjoner som er reservert.

### Hvorfor kan jeg ikke presentere en presentasjon som er delt med meg?
<!-- id: cannot-present -->

Du er sannsynligvis leser. Be eieren om redaktørrollen.

### Redigeringsverktøyet sier at en annen person endret det samme lysbildet. Hva gjør jeg?
<!-- id: edit-conflict -->

Velg **Behold min** eller **Ta deres** for hvert lysbilde i dialogen. Valget er ett steg i angrehistorikken, så du kan angre det.

### En lenke til en annen presentasjon er merket som brutt. Hvorfor?
<!-- id: broken-link -->

Målet er slettet, arkivert eller ikke lenger delt med deg, eller lysbildet det lenkes til, er fjernet. Velg et annet mål eller fjern lenken.

### Hvorfor åpnes ikke en planlagt økt?
<!-- id: schedule-missed -->

En presentasjon i papirkurven eller arkivert åpnes ikke, og en start som ble gått glipp av mens serveren var nede, registreres som tapt med mindre planen er satt til å åpne for sent. Sjekk planens liste over starter.

### Hvor får jeg mer hjelp?
<!-- id: more-help -->

Les [brukerveiledningen](USAGE.md), eller kontakt organisasjonens Plenum-administrator eller støtteadresse.
`;export{e as default};