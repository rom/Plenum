var e=`# Ofte stillede spørgsmål

Korte svar om, hvordan du bruger og driver Plenum. [Brugervejledningen](USAGE.md) (på engelsk) har detaljerne, og vejledningen [Kom i gang](TUTORIAL.md) fører dig gennem en første præsentation. Hvert spørgsmål har samme id på alle sprog.

## Kom i gang
<!-- category: getting-started -->

### Hvad er Plenum?
<!-- id: what-is-plenum -->

Plenum er et værktøj til live-afstemninger, ordskyer, quizzer, skalaer, rangordninger, spørgeskemaer og anonyme spørgsmål. Du bygger en præsentation, viser den på storskærmen, og publikum svarer fra deres egne mobiler eller computere.

### Skal deltagerne have en app eller en konto?
<!-- id: participants-need-app -->

Nej. Deltagerne kommer med i en hvilken som helst browser med en kode eller ved at scanne en QR-kode. De logger kun ind, når du slår eksamenstilstand til eller kører præsentationen fra en læringsplatform.

### Hvordan laver jeg min første præsentation?
<!-- id: first-presentation -->

Vælg **Ny præsentation** på forsiden. Du får et multiple choice-spørgsmål, der er klar til at blive redigeret: skriv spørgsmålet, ret mulighederne og klik på **Præsentér**. Vejledningen [Kom i gang](TUTORIAL.md) gennemgår hvert trin.

### Hvilke visninger har Plenum?
<!-- id: three-views -->

**Editoren**, hvor du bygger slides, **oplægsholderkonsollen** på din computer med alle knapperne, **storskærmen** til projektoren eller den delte skærm og **deltagervisningen** på mobilerne. Se [the three views](USAGE.md#the-three-views).

### Hvad er velkomstrundvisningen?
<!-- id: welcome-tour -->

Første gang du logger ind, viser forsiden en kort guidet rundvisning i de vigtigste dele af Plenum. Du kan starte den igen under **Konto → Velkomstrundvisning → Vis velkomstrundvisningen igen**.

### Hvor finder jeg hjælp i Plenum?
<!-- id: where-is-help -->

Tryk \`?\` på en hvilken som helst side i appen, eller vælg **Hjælp** i topbjælken eller i menuen bag dine initialer. Hjælpen har tastaturgenvejene, vejledningen Kom i gang, brugervejledningen, disse spørgsmål og listen over ændringer. I oplægsholderkonsollen åbner \`?\` den også, med konsollens genveje først.

### Hvilke browsere understøtter Plenum?
<!-- id: browsers -->

Plenum er en webapplikation til opdaterede browsere på mobiler, tablets og computere. Deltagerne skal kun bruge en browser; oplægsholderkonsollen og storskærmen kører i browseren på din computer.

### Kan jeg prøve en præsentation, før publikum kommer?
<!-- id: try-before -->

Ja. **Øv** på præsentationskortet eller i editoren starter en privat kopi med et simuleret publikum, der kommer med og svarer. Intet fra en generalprøve gemmes. Se [rehearsal and demo mode](USAGE.md#rehearsal-and-demo-mode).

### Virker Plenum uden internetforbindelse?
<!-- id: offline-network -->

Plenum kører på din organisations egen server, så det virker på et lokalt netværk, så længe mobilerne og oplægsholderen kan nå serveren. Mobilerne gemmer svar, de ikke kunne sende, og sender dem, når forbindelsen er tilbage.

### Hvad er forskellen på en præsentation og en session?
<!-- id: presentation-vs-session -->

En præsentation er selve rækken af slides. En session er én afvikling af den med et publikum. Hver afvikling beholder sine egne svar, så du kan vise den samme præsentation mange gange og sammenligne sessionerne.

### Kan Plenum installeres som en app?
<!-- id: install-as-app -->

Deltagerne kan føje Plenum til hjemmeskærmen. Efter første besøg gemmer mobilen deltagersiden, så den stadig viser det seneste spørgsmål, når forbindelsen falder ud. Sider for oplægsholdere og administratorer vises aldrig fra denne offlinekopi.

### Findes der en vejledning til administratorer?
<!-- id: admin-guide -->

Ja. Installationsvejledningen, konfigurationsreferencen og sikkerhedsdokumentationen følger med Plenum. Din administrator finder dem i mappen \`docs\` i udgivelsen; [brugervejledningen](USAGE.md#administration) beskriver administrationssiderne.

## Konti og login
<!-- category: accounts -->

### Hvem kan logge ind i Plenum?
<!-- id: who-signs-in -->

Personer med en konto: oplægsholdere, analytikere og administratorer. Administratorer opretter konti eller inviterer folk via e-mail, og konti kan også komme fra fælles login (SSO) eller en læringsplatform. Deltagere skal ikke have konti.

### Hvilke roller findes der?
<!-- id: roles -->

**Oplægsholder** opretter, redigerer og præsenterer sine egne præsentationer. **Analytiker** læser og eksporterer resultaterne af alle præsentationer, men kan ikke redigere eller præsentere. **Admin** kan alt. Se [roles](USAGE.md#roles).

### Hvordan skifter jeg adgangskode?
<!-- id: change-password -->

Åbn **Konto** (knappen med dine initialer) og brug **Skift adgangskode**. En adgangskode skal have mindst 12 tegn (din administrator kan kræve flere) og må ikke være en almindelig adgangskode.

### Jeg har glemt min adgangskode. Hvad gør jeg?
<!-- id: forgot-password -->

Når e-mail er sat op, har login-siden **Glemt adgangskoden?**. Du får et link, der virker én gang inden for 30 minutter. Ellers beder du en administrator om at nulstille din adgangskode.

### Min konto er låst. Hvorfor?
<!-- id: account-locked -->

Efter fem forkerte adgangskoder i træk låses kontoen i 15 minutter. Vent, eller spørg en administrator. Mislykkede forsøg vises for dig, næste gang du logger ind.

### Hvordan slår jeg totrinsbekræftelse til?
<!-- id: enable-mfa -->

Under **Konto → Totrinsbekræftelse** vælger du **Opsæt totrinsbekræftelse**, scanner QR-koden med en godkendelsesapp og indtaster den sekscifrede kode. Nogle roller skal slå den til ved næste login, hvis administratoren kræver det.

### Jeg har mistet telefonen med godkendelsesappen. Hvordan kommer jeg ind?
<!-- id: lost-mfa -->

Bed en administrator om at nulstille din totrinsbekræftelse under **Admin → Brugere**. Du sætter den så op igen ved næste login.

### Kan jeg logge ind med min organisations konto?
<!-- id: single-sign-on -->

Ja, hvis din administrator har sat fælles login op med OpenID Connect (for eksempel Microsoft Entra ID, Google Workspace, Keycloak eller Okta) eller SAML 2.0. Login-siden viser så en knap til det.

### Hvad er den besked, jeg ser efter login?
<!-- id: signin-notice -->

Den viser, hvornår og hvorfra du loggede ind sidste gang, og hvor mange mislykkede forsøg der har været siden. Hvis det ikke var dig, så skift adgangskode. Se [last sign-in](USAGE.md#last-sign-in-and-recent-sign-ins).

### Hvor kan jeg se mine seneste logins?
<!-- id: recent-signins -->

Under **Konto → Seneste logins**: dine ti seneste logins med tidspunkt, IP-adresse, browser og system, og hvordan du loggede ind.

### Hvor længe forbliver jeg logget ind?
<!-- id: session-length -->

Et login varer som standard 12 timer; din administrator kan ændre det. Når du logger ud, slutter det med det samme, og nulstilling af adgangskoden via et link logger dig ud overalt.

### Hvordan ændrer jeg sprog eller udseende i Plenum for mig selv?
<!-- id: personal-appearance -->

Sprogmenuen i topbjælken skifter brugerfladens sprog. **Konto → Udseende** vælger lyst, mørkt, høj kontrast eller et andet tema til appen; valget følger dig til alle computere.

### Kan jeg downloade de data, Plenum har om mig?
<!-- id: my-data -->

Ja. **Konto → Dine data** downloader en ZIP-fil med din profil, dine præsentationer, delinger, mapper, billeder og revisionslogens poster om dig.

## Lav præsentationer
<!-- category: creating -->

### Hvordan tilføjer jeg et slide?
<!-- id: add-slide -->

Vælg **Tilføj slide** i editoren og vælg en type. Listen over slides til venstre viser alle slides; træk dem, eller brug flytteknapperne til at ændre rækkefølgen.

### Skal jeg gemme?
<!-- id: saving -->

Nej. Editoren gemmer hver ændring automatisk og viser **Alle ændringer er gemt**, når den er færdig.

### Kan jeg fortryde en ændring?
<!-- id: undo -->

Ja. \`Ctrl+Z\` (\`Cmd+Z\` på Mac) fortryder, og \`Ctrl+Shift+Z\` eller \`Ctrl+Y\` gentager, også med knapperne ved siden af gemmestatussen. De seneste 100 trin gemmes, mens editoren er åben. Se [undo and redo](USAGE.md#undo-and-redo-in-the-editor).

### Hvad viser forhåndsvisningerne i editoren?
<!-- id: previews -->

Editoren viser levende forhåndsvisninger af storskærmen og mobilen side om side, så du ser, hvad publikum vil se, mens du redigerer.

### Kan jeg skjule et slide uden at slette det?
<!-- id: hide-slide -->

Sæt flueben i **Skjul dette dias**. Skjulte slides bliver i præsentationen, men **Næste** og **Forrige** springer dem over; du kan stadig vise et med vilje fra listen over slides i oplægsholderkonsollen.

### Hvordan tilføjer jeg talernoter?
<!-- id: speaker-notes -->

Hvert slide har feltet **Talernoter** i editoren. Noterne vises i oplægsholderkonsollen og på mobilfjernbetjeningen, aldrig på storskærmen eller deltagernes mobiler.

### Kan jeg starte fra en skabelon?
<!-- id: start-from-template -->

Ja. **Skabeloner** på forsiden viser de indbyggede skabeloner og organisationens skabeloner, med søgning og filtre. **Brug** opretter din egen kopi.

### Kan jeg importere spørgsmål fra et regneark?
<!-- id: import-spreadsheet -->

Ja. **Importér fil** læser CSV- og Excel-filer med én række per slide, et Kahoot-quizregneark og en resultateksport fra Mentimeter. Du ser først en forhåndsvisning, og intet gemmes, før du bekræfter. Se [importing questions](USAGE.md#importing-questions).

### Kan jeg gøre mine PowerPoint-slides til spørgsmål?
<!-- id: pptx-to-questions -->

Ja. **Slides → spørgsmål** på forsiden læser en \`.pptx\`-fil eller en tekstdisposition og foreslår et spørgsmål til hvert slide. Du vælger, hvad du vil beholde.

### Kan jeg skrive en præsentation som tekst?
<!-- id: markdown-presentation -->

Ja. Plenum Markdown er en letlæst tekstform af en hel præsentation. Eksportér den fra editorens indstillinger og importér den igen med **Importér fil**. YAML og JSON virker også.

### Hvordan organiserer jeg mange præsentationer?
<!-- id: folders-tags -->

Brug mapper og tags på forsiden. Mapper er personlige og kan have en farve; tags hører til præsentationen. Søgefeltet finder titler, deltagerkoder og tags. Se [folders and tags](USAGE.md#folders-and-tags-on-the-dashboard).

### Hvordan kopierer jeg en præsentation?
<!-- id: duplicate -->

Brug **Duplikér** på præsentationskortet. Kopien beholder slides, indstillinger, tags og mappe, men får en ny deltagerkode og ingen resultater.

### Hvad sker der, når jeg sletter en præsentation?
<!-- id: delete-presentation -->

Den slettes sammen med sine resultater. Hvis din administrator har slået papirkurven til, ligger den der et stykke tid, og du kan gendanne den fra siden **Konto**.

### Kan jeg ændre tema og skrifttype?
<!-- id: theme-font -->

Ja. Fanen **Design** i editoren har 39 temaer, 21 skrifttyper, rammer, layouts og brandfarver. Alle temaer er kontrolleret for kontrast efter WCAG 2.1 AA. Se [branding, themes and layouts](USAGE.md#branding-themes-and-layouts).

### Kan jeg tilføje mit logo?
<!-- id: logo -->

Ja, i fanen **Design**: upload et billede eller vælg et fra billedbiblioteket. Din administrator kan også angive et logo for hele organisationen.

### Kan en præsentation åbne af sig selv på et bestemt tidspunkt?
<!-- id: schedule -->

Ja. **Planlæg** i editoren eller på præsentationskortet åbner præsentationen på en dato og et klokkeslæt, én gang eller gentaget, med et valgfrit svarvindue. Se [scheduled sessions](USAGE.md#scheduled-and-recurring-sessions).

## Slidetyper
<!-- category: slide-types -->

### Hvilke spørgsmålstyper findes der?
<!-- id: question-types -->

Multiple choice, billedvalg, ordsky, åben tekst, skala, rangordning, 100 point, gæt tallet, skyder med mål, placering på to akser, brainstorm i kvadranter, forudsigelse, før/efter, bedst–værst, parvis sammenligning, nål på billede, formular, ja/nej, NPS, udfyld hullerne, kategorisér, puslespil, quiz, resultatliste, spørgsmål (Q&A) og indholdsslides. Se [question types](USAGE.md#question-types).

### Hvor mange muligheder kan et multiple choice-spørgsmål have?
<!-- id: mc-options -->

Fra 1 til 30 muligheder, eventuelt med billeder. Slå flervalg til for at lade folk vælge flere, og begræns hvor mange med *maks. antal valg*.

### Hvordan tæller ordskyen ordene?
<!-- id: word-cloud-count -->

Ordene normaliseres: der bruges små bogstaver, tegnsætning i kanterne fjernes, og usynlige tegn ryddes væk, så "Hygge!" og "hygge" tæller som ét ord. Gentagne ord bliver større. **Slå ens ord sammen** slår også flertalsformer og små stavefejl sammen.

### Hvor mange ord kan hver deltager sende til en ordsky?
<!-- id: word-cloud-entries -->

Fra 1 til 10 svar per person (3 som standard), hvert på op til 50 tegn (25 som standard).

### Hvad er forskellen på en skala og en skyder?
<!-- id: scale-vs-slider -->

En **skala** vurderer et eller flere udsagn på et interval som 1–5. En **skyder med mål** beder om én værdi på et mærket interval og kan skjule en korrekt værdi, som du afslører senere, med en tolerance.

### Hvad er et indholdsslide?
<!-- id: content-slide -->

Et slide uden spørgsmål: en overskrift, tekst, et billede og eventuelt et datadiagram. Brug det til information, en pause eller en dagsorden mellem spørgsmålene.

### Kan jeg vise mit eget diagram?
<!-- id: data-charts -->

Ja. Indholdsslides kan have et datadiagram, som du skriver ind: søjler, bjælker, donut, linje, tragt, måler, vandfald, radar, stablede søjler eller en tabel. Se [charts on content slides](USAGE.md#charts-on-content-slides).

### Hvad er start-, pause- og slutskærmene?
<!-- id: frame-screens -->

Slidetyper, der rammer en session ind: en velkomst med deltagerkode og dagsorden, en pause med nedtælling og en slutskærm med tak og et link til feedback. \`W\`, \`B\` og \`E\` viser dem oven på et hvilket som helst slide, mens du præsenterer. Se [start, pause and end screens](USAGE.md#start-pause-and-end-screens).

### Hvad er et formularslide?
<!-- id: form-slide -->

Et slide med 1–30 felter: kort eller lang tekst, tal, e-mail, valg, en ja/nej-boks, en dato eller en bedømmelse. Svar med e-mailadresser vises kun i eksporten.

### Hvad er placering på to akser?
<!-- id: positioning -->

Deltagerne placerer elementer på en tavle med to akser, for eksempel indsats og effekt. Storskærmen viser hvert elements gennemsnitlige placering og spredningen. Se [exercises and positioning](USAGE.md#exercises-and-positioning).

### Hvilke puslespil findes der?
<!-- id: puzzles -->

Krydsord, ordsøgning, sudoku, puslespil, nonogram og bingo. De udfyldes på storskærmen, efterhånden som publikum løser dem. Se [puzzles](USAGE.md#puzzles).

### Hvordan virker Net Promoter Score?
<!-- id: nps -->

Deltagerne vælger 0–10. Scoren er andelen af ambassadører (9–10) minus andelen af kritikere (0–6), fra −100 til +100, og storskærmen viser fordelingen og et histogram.

### Kan deltagerne rangordne elementer?
<!-- id: ranking -->

Ja. Et rangordningsslide ordner 2–20 elementer, og resultaterne sorteres efter point med den gennemsnitlige placering. Bedst–værst og parvis sammenligning er andre måder at prioritere på.

### Kan mulighederne blandes for hver deltager?
<!-- id: shuffle -->

Ja. **Bland mulighederne for hver deltager** virker på multiple choice, billedvalg og quizzer med valg. Hver person får sin egen faste rækkefølge, storskærmen beholder editorens rækkefølge, og resultaterne påvirkes ikke.

### Kan jeg spørge, hvor sikre folk er?
<!-- id: confidence -->

Ja. Multiple choice, billedvalg, ja/nej og quizzer med valg kan bede deltagerne angive, hvor sikre de er, sammen med deres svar.

### Kan et slide have en nedtælling?
<!-- id: countdown -->

Ja, alle slides undtagen quizspørgsmål: 10 sekunder til 30 minutter. Ved nul kan den lukke for svar eller bare vise uret. Se [countdown](USAGE.md#countdown).

## Quizzer
<!-- category: quizzes -->

### Hvordan laver jeg en quiz?
<!-- id: make-quiz -->

Tilføj et **Quiz**-slide, markér det rigtige svar og angiv en tidsgrænse og point. Tilføj et **Resultatliste**-slide, hvor du vil vise stillingen.

### Hvilke slags quizspørgsmål findes der?
<!-- id: quiz-kinds -->

Multiple choice, sandt eller falsk, skriv svaret, korrekt rækkefølge, nærmeste tal, find parrene, sortér i grupper, nål på billedet og bedømt fritekst. Se [quiz types](USAGE.md#quiz-types).

### Hvordan beregnes quizpoint?
<!-- id: quiz-scoring -->

Et rigtigt svar giver mellem 100 % af pointene (svaret med det samme) og 50 % (ved fristen). Forkerte svar giver intet. Nogle typer giver delpoint, for eksempel andelen af elementer i den rigtige rækkefølge.

### Hvor længe kan et quizspørgsmål vare?
<!-- id: quiz-time -->

Fra 5 til 300 sekunder; et bedømt fritekstspørgsmål op til 900 sekunder. Når tiden er gået, afsløres svaret automatisk, eller du afslører det tidligere.

### Kan deltagerne ændre et quizsvar?
<!-- id: quiz-final -->

Nej. Quizsvar er endelige. De fleste andre spørgsmålstyper kan ændres, indtil du lukker afstemningen.

### Kan det rigtige svar slippe ud før afsløringen?
<!-- id: quiz-no-leak -->

Nej. Serveren holder rigtige muligheder, godkendte svar, rækkefølger, par, grupper, tal og forklaringer tilbage indtil afsløringen, så intet på mobilerne eller storskærmen røber dem.

### Kan jeg forklare svaret?
<!-- id: quiz-explanation -->

Ja. Hvert quizspørgsmål kan have en forklaring på op til 1000 tegn. Den vises efter afsløringen på storskærmen og mobilerne og i eksporterne.

### Godtages stavefejl i spørgsmål, hvor man skriver svaret?
<!-- id: type-answer-typos -->

Store og små bogstaver, accenter, tegnsætning og ekstra mellemrum ignoreres altid. Med **omtrentlig match** slået til tæller små stavefejl også: ét forkert bogstav fra fire bogstaver, to fra otte.

### Hvordan bedømmer jeg fritekstsvar i en quiz?
<!-- id: grade-free-text -->

Svar, der passer med et godkendt svar, bedømmes automatisk. Resten venter i fanen **Bedømmelse** i oplægsholderkonsollen, hvor du markerer dem som rigtige, delvist rigtige eller forkerte, med en valgfri kommentar.

### Kan folk spille på hold?
<!-- id: teams -->

Ja. Slå **Spil quiz på hold** til i indstillingerne, med 2–12 hold. Deltagerne vælger et hold eller fordeles automatisk, og resultatlisten viser holdenes stilling. Se [team play](USAGE.md#team-play).

### Hvilke navne vises på resultatlisten?
<!-- id: leaderboard-names -->

Kaldenavne, hvis du lader deltagerne vælge et; ellers venlige pseudonymer som "Modig odder". Rigtige navne vises aldrig.

### Kan jeg genbruge quizspørgsmål?
<!-- id: reuse-quiz -->

Ja. Gem spørgsmål eller hele quizsæt i kataloget, eller indsæt færdige quizsæt derfra. Kataloget kan også trække tilfældige spørgsmål fra et sæt.

## Præsentér
<!-- category: presenting -->

### Hvordan begynder jeg at præsentere?
<!-- id: start-presenting -->

Klik på **Præsentér**. Oplægsholderkonsollen åbner på din computer, og storskærmen åbner i et andet vindue eller en anden fane; læg den på projektoren. Tryk på **Start**, når du er klar.

### Hvad ser deltagerne, før jeg starter?
<!-- id: before-start -->

De ser "Venter på oplægsholderen", indtil du starter. Når du har stoppet, ser de det igen.

### Hvilke tastaturgenveje har konsollen?
<!-- id: console-shortcuts -->

\`→\`, \`Mellemrum\` eller \`PageDown\` næste, \`←\` eller \`PageUp\` forrige, \`R\` resultater, \`L\` lås afstemningen, \`H\` skjul deltagerlinjen, \`T\` nedtælling, \`F\` fuld skærm, \`Q\` spørgsmål, \`C\` projektortilstand, \`J\` QR-kode til deltagelse, \`W\`, \`B\` og \`E\` start-, pause- og slutskærm, \`+\`, \`-\` og \`0\` zoom, og \`?\` til hjælpen. Fanen **Tastaturgenveje** i hjælpen viser dem alle.

### Virker en præsentationsklikker?
<!-- id: clicker -->

Ja. Klikkere, der sender PageUp og PageDown, virker uden videre.

### Hvordan skjuler jeg resultaterne, indtil jeg er klar?
<!-- id: hide-results -->

Slå *skjul resultater* til for præsentationen, eller slå resultaterne til og fra per slide med \`R\` eller knappen. Deltagerne og storskærmen ser intet, før du viser dem.

### Hvordan stopper jeg nye svar?
<!-- id: lock-voting -->

Tryk \`L\` eller **Luk afstemningen**. Resultaterne bliver på skærmen, mens I diskuterer dem, og \`L\` åbner afstemningen igen.

### Hvordan stiller jeg det samme spørgsmål igen?
<!-- id: reset-slide -->

**Nulstil** starter en ny runde af det aktuelle slide. Tidligere svar arkiveres i stedet for at blive vist og bliver i analyserne.

### Kan jeg tilføje et spørgsmål under sessionen?
<!-- id: follow-up -->

Ja. **Stil opfølgende spørgsmål** indsætter et multiple choice- eller åbent spørgsmål efter det aktuelle slide og kan åbne det med det samme. Deltagerne beholder deres plads. Se [ask a follow-up](USAGE.md#ask-a-follow-up).

### Kan jeg styre præsentationen fra min telefon?
<!-- id: phone-remote -->

Ja. **Mobilfjernbetjening** i konsollen viser en QR-kode; scan den, så får telefonen store knapper til Forrige og Næste, resultater, afstemning, timere, noter og moderering af spørgsmål. Linket er personligt og gælder i 12 timer. Se [phone remote](USAGE.md#phone-remote).

### Hvad er projektortilstand?
<!-- id: projector-mode -->

En variant af temaet med høj kontrast til blege projektorer: ensfarvet baggrund, maksimal tekstkontrast og tykkere diagramlinjer. Tryk \`C\` eller brug kortet **Storskærm**. Se [projector mode and zoom](USAGE.md#projector-mode-and-zoom).

### Teksten er for lille til bageste række. Hvad kan jeg gøre?
<!-- id: zoom -->

Zoom storskærmen fra konsollen med \`+\`, \`-\` og \`0\` (50 til 300 %), eller zoom kun én skærm fra dens eget vindue.

### Kan jeg vise ét svar i stort format?
<!-- id: show-answer-large -->

Ja. Klik på et fritekstsvar eller et spørgsmål i konsollens liste eller på storskærmen for at vise det stort på alle storskærme. \`Esc\` lukker det.

### Hvordan viser jeg QR-koden til deltagelse igen under sessionen?
<!-- id: show-qr -->

Tryk \`J\` eller **Vis QR**: en QR-kode i fuld skærm dækker storskærmen, indtil du trykker igen. Klik på en QR-kode, du ser som oplægsholder, for at forstørre den kun i det vindue.

### Kan jeg gå videre til en anden præsentation under en session?
<!-- id: links-between -->

Ja. Slides kan have links til andre præsentationer, og en præsentation kan angive den næste. Storskærmen og mobilerne følger med, og hver præsentation beholder sine egne resultater. Se [links between presentations](USAGE.md#links-between-presentations).

### Hvordan afslutter jeg sessionen?
<!-- id: end-session -->

Tryk på **Stop**. Deltagerne ser "Venter på oplægsholderen", og resultaterne er stadig tilgængelige på resultatsiden. At vise en slutskærm først er en venlig måde at runde af på.

### Hvordan kører jeg den samme præsentation igen med tomme resultater?
<!-- id: new-session -->

Brug **Ny session** på præsentationskortet eller i konsollen. De tidligere svar gemmes som deres egen session.

## Publikum og deltagelse
<!-- category: audience -->

### Hvordan kommer deltagerne med?
<!-- id: how-join -->

De scanner QR-koden på storskærmen eller åbner jeres Plenum-adresse og skriver koden. Mellemrum og bindestreger i koden er ligegyldige, og det samme er store og små bogstaver.

### Kan jeg vælge min egen deltagerkode?
<!-- id: custom-code -->

Ja. **Skift kode** i konsollens topbjælke eller under **Indstillinger → Deltagelse** godtager 4–12 bogstaver eller cifre, for eksempel \`BIOLOGI7\`. Koden skal være ledig på serveren og må ikke være stødende.

### Kan jeg forhindre, at koden bliver givet videre?
<!-- id: qr-only -->

Ja. **Deltag kun via QR-kode eller link** erstatter koden med en QR-kode og et link, der bærer en lang tilfældig nøgle. At skrive en kode virker så ikke. Se [QR-only joining](USAGE.md#session-code-and-qr-only-joining).

### Hvad gør jeg, hvis telefonens kameraapp ikke læser QR-koder?
<!-- id: qr-in-app -->

Tryk på **Deltag med QR-kode** på deltagersiden: Plenum beder om kameraet og læser selv koden. Det kræver en sikker (HTTPS-)forbindelse.

### Er deltagerne anonyme?
<!-- id: anonymous -->

Ja, som standard. En tilfældig identifikator i browseren sørger for, at en genindlæsning ikke mister stemmen, og forhindrer dobbeltstemmer. Kaldenavne er valgfrie, og eksamenstilstand gemmer kun et pseudonym.

### Kan deltagerne ændre deres svar?
<!-- id: change-answer -->

De fleste svar kan ændres, indtil du lukker afstemningen: valg, skalaer, rangordninger, point, tal, skydere, matricer, nåle og formularer. Quizsvar er endelige.

### Hvad sker der ved dårlig wi-fi?
<!-- id: bad-wifi -->

Telefonen gemmer først hvert svar og sender det, når den kan, og serveren tæller et gensendt svar kun én gang. Telefonen viser *Venter på forbindelse*, *Sendt* eller *Dit svar er gemt*.

### Kan deltagerne stille spørgsmål?
<!-- id: participants-ask -->

Ja, når spørgsmål (Q&A) er slået til. De kan spørge på ethvert slide og stemme andres spørgsmål op. Med moderering slået til venter spørgsmålene på din godkendelse.

### Kan deltagerne sende emoji-reaktioner?
<!-- id: reactions -->

Ja, med **Indstillinger → Emoji-reaktioner** slået til. Et tryk på en emoji får den til at svæve op over storskærmen. Du kan vælge dit eget sæt på op til 8 emoji eller slå reaktioner fra på et slide. Se [emoji reactions](USAGE.md#emoji-reactions).

### Hvor mange kan deltage?
<!-- id: how-many -->

Op til 10.000 per præsentation som standard; din administrator fastsætter grænsen. Store arrangementer kan køre på flere servere sammen.

### Kan deltagerne gøre teksten større?
<!-- id: participant-text-size -->

Ja. Knappen **T** øverst på telefonen ændrer tekststørrelsen fra 80 til 200 %, uafhængigt af browserens zoom.

### Kan deltagerne svare i deres eget tempo?
<!-- id: self-paced -->

Ja. Sæt præsentationen til publikums tempo: deltagerne svarer så på alle spørgsmål, når det passer dem, for eksempel i en kursusevaluering. Springlogik kan sende dem ad forskellige veje. Se [self-paced surveys](USAGE.md#self-paced-surveys-audience-pace).

### Kan kun bestemte personer deltage?
<!-- id: exam-mode -->

Ja. Eksamenstilstand beder deltagerne logge ind med organisationens konto og kan begrænse dem til bestemte e-maildomæner eller grupper. Plenum gemmer kun et pseudonym. Se [exam mode](USAGE.md#exam-mode-participant-sign-in).

### Kan deltagerne se, hvor langt de er i præsentationen?
<!-- id: progress-meter -->

Ja. **Indstillinger → Fremskridt på deltagernes skærme** viser en statuslinje på mobilerne, i et af otte designs, for eksempel "Spørgsmål 3 af 8".

### Kan deltagerne downloade deres egne svar?
<!-- id: download-my-answers -->

Ja. **Download mine svar** på telefonen giver dem deres svar som JSON eller som et dokument.

## Resultater og eksport
<!-- category: results -->

### Hvor ser jeg resultaterne?
<!-- id: where-results -->

Åbn **Resultater** på præsentationskortet eller i editoren. Resultatsiden viser hvert slides resultater og hele listen med spørgsmål.

### Hvilke eksportformater findes der?
<!-- id: export-formats -->

CSV, Excel, PDF, PowerPoint og Markdown, og under **Flere formater** også Word, RTF, SVG og JPG. Se [export formats](USAGE.md#export-formats).

### Viser eksporterne, hvem der svarede hvad?
<!-- id: export-identities -->

Nej. Deltagerne vises kun som pseudonymer som \`P-1a2b3c4d\` i CSV og Excel, og dokumenterne indeholder ingen identiteter, e-mailsvar eller navne fra spørgsmålene.

### Hvorfor ser æ, ø og å forkerte ud i Excel?
<!-- id: csv-letters -->

Det burde de ikke: CSV-eksporten begynder med et UTF-8-byterækkefølgemærke, så Excel viser å, ä, ö, æ og ø. Hvis de alligevel ser forkerte ud, så brug Excel-eksporten (XLSX).

### Hvorfor viser PDF'en et spørgsmålstegn i stedet for emoji?
<!-- id: pdf-emoji -->

PDF-skrifttyperne har ingen emoji. PowerPoint og Markdown beholder emoji; JPG viser dem som firkanter.

### Hvordan sammenligner jeg, hvordan forskellige grupper svarede?
<!-- id: breakdown -->

Brug **Opdel efter…** på resultatsiden: opdel deltagerne efter et spørgsmål med ét valg og sammenlign deres svar på et andet spørgsmål. Små grupper slås sammen for at beskytte anonymiteten. Se [break down by](USAGE.md#break-down-by).

### Hvad gør "Vis spredning"?
<!-- id: spread -->

Den viser, hvor enige folk var: boksplot, kvartiler og standardafvigelse for tal og skalaer og konfidensintervaller for valg. Se [spread of the answers](USAGE.md#spread-of-the-answers).

### Hvordan deler jeg resultater med folk uden konto?
<!-- id: share-results -->

**Del resultater** opretter et skrivebeskyttet link til de godkendte samlede resultater, live eller som et frosset øjebliksbillede, med en udløbsdato. Du kan tilbagekalde det når som helst. Se [sharing results](USAGE.md#sharing-results).

### Hvordan sletter jeg resultaterne?
<!-- id: erase-results -->

**Slet resultater** sletter permanent alle deltagerdata i præsentationen, inklusive alle sessioner. En retlig spærring eller en godkendelsesregel fra din administrator kan stoppe eller udsætte det.

### Hvor længe gemmes resultaterne?
<!-- id: retention -->

Deltagerdata slettes automatisk efter organisationens opbevaringstid, som standard 180 dage. **Opbevaringstid** på resultatsiden kan angive en anden periode for én præsentation, hvis din administrator tillader det.

### Hvorfor viser nogle ens svar et antal?
<!-- id: identical-answers -->

Åbne svar, som flere har skrevet på samme måde, vises én gang med et ×N-mærke, de hyppigste først. Når du modererer et sådant svar, godkendes eller skjules alle dets kopier.

### Kan jeg downloade selve præsentationen?
<!-- id: download-presentation -->

Ja. Editorens indstillinger downloader den som YAML, JSON eller Markdown, som kan importeres igen. **Flere formater** giver dig slides som PDF, PowerPoint, Word, RTF, SVG eller JPG.

### Kan jeg se resultaterne fra en tidligere session?
<!-- id: earlier-session-results -->

Ja. Listen **Session** på resultatsiden viser de aktuelle resultater eller en tidligere session; alle diagrammer og downloads bruger den så.

## Rapporter og analyse
<!-- category: analytics -->

### Hvad er rapportværktøjet?
<!-- id: report-builder -->

Det sammensætter en rapport af de dele, du vælger: resumé, resultater, opdelinger, quiz og resultatliste, spørgsmål, temaer og indsigter, for én eller flere sessioner, som PDF, PowerPoint, Excel, CSV eller Markdown. Se [report builder](USAGE.md#report-builder).

### Kan jeg gemme en rapport?
<!-- id: save-report -->

Ja. **Gem rapport** gemmer valgene på præsentationen; en gemt rapport bygges af de aktuelle data, hver gang nogen downloader den.

### Hvad er "Analyse over tid"?
<!-- id: analytics-over-time -->

Den sammenligner svarene på den samme præsentation på tværs af sessioner, runder og årgange, for eksempel et kursus, der gives hvert semester, og viser tendenser. Se [analytics over time](USAGE.md#analytics-over-time).

### Hvad er en årgang?
<!-- id: cohort -->

En etiket, du giver sessioner, der hører sammen, for eksempel "Aftenholdet". Sessioner med samme årgang lægges sammen, når du sammenligner årgange.

### Hvad er indsigter om en session?
<!-- id: session-insights -->

For én session: svarprocent og frafald per spørgsmål, mediantiden for at svare, for quizzer hvor mange der svarede rigtigt, og hvor godt hvert spørgsmål skiller stærke fra svage deltagere, en tidslinje for deltagelsen og tal om spørgsmålene.

### Hvorfor viser nogle tal en streg?
<!-- id: small-groups -->

Tal for færre deltagere end den mindste gruppestørrelse (5 som standard) skjules, så ingens svar kan regnes ud.

### Hvor finder jeg alle sessioner?
<!-- id: sessions-tab -->

Fanen **Sessioner** øverst viser hver afvikling af de præsentationer, hvis resultater du må se, med filtre. Markér sessioner for at åbne, downloade, rapportere eller sammenligne dem. Se [sessions](USAGE.md#sessions).

### Kan jeg downloade resultaterne fra flere sessioner på én gang?
<!-- id: download-sessions -->

Ja. Markér op til 20 sessioner i fanen **Sessioner** og vælg **Download resultater** med et format; hver session bliver sin egen fil.

### Kan AI opsummere svarene?
<!-- id: ai-summary -->

Hvis din administrator har tilsluttet en AI-model, grupperer **Opsummér svarene** åbne svar i temaer med citater, og **Foreslå opfølgende spørgsmål** foreslår næste spørgsmål. Det er slået fra som standard. Se [AI assistant](USAGE.md#ai-assistant-optional).

### Hvilke data får AI-assistenten?
<!-- id: ai-data -->

Præsentationens titel, spørgsmålenes titler og svarenes tekst, med e-mailadresser, telefonnumre og CPR-numre maskeret. Aldrig deltager-id'er, kaldenavne, e-mailsvar eller skjulte poster. Du kan fravælge en præsentation helt.

### Hvad er temaer i åbne svar?
<!-- id: open-text-themes -->

Plenum grupperer fritekstsvar efter fælles nøgleord, uden AI. Temaer vises på resultatsiden og i konsollen, aldrig på storskærmen eller mobilerne.

### Tæller en generalprøve med i statistikken?
<!-- id: rehearsal-stats -->

Nej. Intet fra en generalprøve eller demo når frem til resultater, eksporter, analyser, brugsoversigten eller læringsplatformens karakterbog.

## Deling og samarbejde
<!-- category: sharing -->

### Hvordan deler jeg en præsentation med en kollega?
<!-- id: share-colleague -->

Åbn **Del** på præsentationen, skriv kollegaens navn eller adresse og vælg en rolle: læser, redaktør eller medejer. Se [sharing with colleagues](USAGE.md#sharing-with-colleagues).

### Hvad kan hver delingsrolle?
<!-- id: share-roles -->

En **læser** ser præsentationen og dens resultater og kan eksportere dem. En **redaktør** kan desuden redigere og præsentere. En **medejer** kan desuden dele, slette resultater og slette præsentationen.

### Kan jeg dele med en hel gruppe?
<!-- id: share-group -->

Ja. Under **Grupper med adgang** vælger du en gruppe, for eksempel "Matematiklærere", og en rolle. Hvert medlem får den rolle; den stærkeste adgang gælder, når nogen har flere.

### Kan flere redigere på samme tid?
<!-- id: co-editing -->

Ja. Ændringer på forskellige slides flettes automatisk. Kun når to personer ændrer det samme slide, vælger du **Behold min** eller **Tag deres**. Se [editing together](USAGE.md#editing-together).

### Hvordan ser jeg, hvem der ellers redigerer?
<!-- id: who-is-here -->

De runde initialer ved siden af titlen viser, hvem der har præsentationen åben, og et blyantmærke markerer det slide, nogen arbejder på.

### Kan en anden moderere spørgsmålene?
<!-- id: q-and-a-moderators -->

Ja. Del præsentationen med rollen **Kan moderere spørgsmål og se resultater**. Moderatorer arbejder i moderatorvisningen og kan ikke redigere eller præsentere. Se [moderating Q&A as a team](USAGE.md#moderating-qa-as-a-team).

### Kan paneldeltagere kun se deres egne spørgsmål?
<!-- id: speaker-view -->

Ja. Tildel spørgsmål til en taler; talervisningen ("Mine spørgsmål") viser kun de spørgsmål, der er tildelt vedkommende.

### Hvor er de præsentationer, andre har delt med mig?
<!-- id: shared-with-me -->

Under **Delt med mig** på forsiden, med ejerens navn og din rolle. **Fjern fra min liste** forlader en delt præsentation.

### Kan jeg give kolleger besked via e-mail?
<!-- id: share-email -->

Sæt flueben i **Giv besked pr. e-mail**, når du deler; de får en kort besked med et link, hvis e-mail er sat op på serveren.

### Kan analytikere redigere delte præsentationer?
<!-- id: analyst-share -->

Nej. En deling giver aldrig mere end personens egen rolle, så analytikere kan kun være læsere.

### Hvordan udgiver jeg en skabelon til min organisation?
<!-- id: publish-template -->

Vælg **Udgiv som skabelon** i editoren, hvis du må udgive. Skabelonen er et øjebliksbillede: senere ændringer påvirker den ikke, og ingen resultater eller deltagere kopieres.

### Kan jeg flytte en præsentation til en anden Plenum-server?
<!-- id: move-presentation -->

Ja. Eksportér den som YAML, JSON eller Markdown og importér den på den anden server. Links til andre præsentationer bevares og markeres som brudte, hvis målene mangler.

## Katalog og skabeloner
<!-- category: templates -->

### Hvad er indholdskataloget?
<!-- id: catalogue -->

Et fælles bibliotek med spørgsmål, slides, quizsæt og skabeloner, som du og dine kolleger genbruger. Åbn **Katalog** i den øverste navigation. Se [content catalogue](USAGE.md#content-catalogue).

### Hvordan indsætter jeg spørgsmål fra kataloget?
<!-- id: insert-from-catalogue -->

Vælg **Fra kataloget** i listen over slides i editoren, vælg elementerne og indsæt dem. Versionen på præsentationens sprog bruges, når den findes.

### Hvordan gemmer jeg et slide i kataloget?
<!-- id: save-to-catalogue -->

Brug **Gem i kataloget** under slidet i editoren og vælg en titel, tags og hvem der må se det.

### Hvad er startindholdet?
<!-- id: starter-content -->

En ny installation fylder kataloget én gang med færdigt indhold: en spørgsmålsbank med omkring 320 spørgsmål på alle fem sprog, svenske standardspørgsmål og de indbyggede eksempelspørgsmål.

### Bliver katalogets indhold gennemgået?
<!-- id: catalogue-review -->

Hvert element har nummererede versioner, der går fra kladde via gennemgang til godkendt, og korrekturlæsere godkender dem. En administrator kan tillade, at kun godkendte elementer indsættes i præsentationer.

### Kan kataloget vælge tilfældige spørgsmål?
<!-- id: random-questions -->

Ja. **Tilfældige spørgsmål** i editorens indstillinger trækker spørgsmål fra kataloget til hver session, fra et quizsæt eller efter tags og sværhedsgrad. En præsentation i eget tempo kan også blande rækkefølgen af spørgsmål for hver deltager.

### Hvordan finder jeg en skabelon?
<!-- id: find-template -->

**Skabeloner** på forsiden har et søgefelt og filtre for formål, indhold, længde, sprog og målgruppe. Antallet af resultater oplæses for skærmlæsere. Se [finding a template](USAGE.md#finding-a-template).

### Hvilke indbyggede skabeloner findes der?
<!-- id: builtin-templates -->

Snesevis, til møder, klasseværelser, workshops, retrospektiver, quizzer, spørgeskemaer, kurser og arrangementer, én per stiltema, og nogle på svensk, norsk, dansk og finsk. Se [templates](USAGE.md#templates).

### Hvem må udgive skabeloner for organisationen?
<!-- id: who-publishes -->

Administratorer som standard. En administrator kan også lade oplægsholdere udgive. Administratorer kan desuden fremhæve skabeloner og trække dem tilbage.

### Kopierer en skabelon resultater eller deltagere?
<!-- id: template-contents -->

Nej. En skabelon indeholder kun slides og indstillinger. En ny præsentation ud fra den får sin egen deltagerkode og ingen resultater.

### Kan jeg eksportere elementer fra kataloget?
<!-- id: catalogue-export -->

Ja, som YAML eller JSON og som dokumenter eller billeder under **Flere formater**. **Importér** på katalogsiden læser en sådan fil ind i et andet katalog.

## Billeder, video og lyd
<!-- category: media -->

### Hvilke billedformater kan jeg uploade?
<!-- id: image-formats -->

PNG, JPEG, GIF og WebP, op til 5 MiB som standard.

### Hvad er billedbiblioteket?
<!-- id: picture-library -->

Indbyggede ikoner, clipart, animationer, avatarer og emoji, alle tegnet til Plenum og søgbare på fem sprog. **Fra biblioteket** står ved siden af **Upload billede** overalt, hvor der kan indsættes et billede. Se [picture library](USAGE.md#picture-library).

### Skal billeder have alternativ tekst?
<!-- id: alt-text -->

Billeder, der bærer betydning, bør have det. Muligheder i billedvalg og billedelementer skal altid have alternativ tekst; et billede på et slide, der kun pynter, kan markeres som **Dekorativt billede (ingen alternativ tekst)**.

### Afspilles animationer i det uendelige?
<!-- id: animations -->

Nej. En animation afspilles i nogle sekunder og hviler så på sit stillbillede. Den blinker aldrig, og med reduceret bevægelse vises den stille.

### Kan jeg tilføje en video?
<!-- id: video -->

Ja. Upload en MP4- eller WebM-fil (op til 50 MB som standard) med valgfrie WebVTT-undertekster, eller indsæt en adresse fra YouTube, Vimeo eller PeerTube, hvis din administrator har slået den tjeneste til. Se [video on slides](USAGE.md#video-on-slides).

### Afspilles en video på deltagernes mobiler?
<!-- id: video-phones -->

Kun hvis du sætter flueben i **Tilbyd også videoen på mobilerne**. Selv da downloades intet, før deltageren trykker på afspil.

### Kan en præsentation afspille lyd?
<!-- id: sound -->

Ja. Slides kan have en startlyd og et lydspor, præsentationen et baggrundsspor, og begivenheder som nedtællingen eller afsløringen deres egne lyde, på storskærmen, mobilerne eller begge dele. Se [sound](USAGE.md#sound).

### Hvilke lydfiler kan jeg uploade?
<!-- id: audio-formats -->

MP3, M4A/AAC, Ogg (Opus eller Vorbis) og WAV, op til 20 MB og 30 minutter som standard.

### Hvorfor er der ingen lyd på storskærmen?
<!-- id: no-sound -->

Browsere blokerer lyd, indtil nogen klikker på siden. Storskærmen viser så **Denne præsentation har lyd**: klik på **Slå lyden til**. Tjek også, at storskærmen ikke er slået på lydløs i konsollen.

### Kan deltagerne slå lyden fra?
<!-- id: phone-sound -->

Ja. Mobilerne er stille, indtil deltageren trykker på **Slå lyd til**, og de kan slå lyden fra eller ændre lydstyrken når som helst.

### Kan min organisation dele lyde?
<!-- id: org-sounds -->

Ja. Hvis du må udgive skabeloner, føjer **Del med min organisation** en af dine uploads til fanen **Organisationen** i lydbiblioteket.

## Tilgængelighed
<!-- category: accessibility -->

### Er Plenum tilgængeligt?
<!-- id: accessible -->

Plenum sigter mod WCAG 2.1 AA. Hver visning testes med automatiske tilgængelighedstjek i lyst og mørkt tema, og de kendte begrænsninger er dokumenteret med løsninger.

### Kan alt gøres med tastaturet?
<!-- id: keyboard -->

Ja. Alle knapper og felter kan nås med tastaturet, også placering af nåle, ordning af elementer, gitteret i billedbiblioteket og hjælpen. Fokus er altid synligt.

### Oplæser skærmlæsere live-resultater?
<!-- id: screen-readers -->

Diagrammer har tabeller med de samme tal, ordskyer har en ordtabel, og ændringer som nye spørgsmål, timere og antal svar annonceres høfligt, ikke hvert sekund.

### Findes der en tilstand med høj kontrast?
<!-- id: high-contrast -->

Ja. **Konto → Udseende** har et tema med høj kontrast til appen, præsentationer kan bruge temaet \`contrast\`, og projektortilstand giver storskærmen høj kontrast.

### Respekterer Plenum reduceret bevægelse?
<!-- id: reduced-motion -->

Ja. Med reduceret bevægelse slået til i styresystemet vises animationer stille, ord i ordskyer vises uden animation, og pulsen i nedtællingens sidste sekunder stopper.

### Findes der skrifttyper til læsere med nedsat syn eller ordblindhed?
<!-- id: legible-fonts -->

Ja. Atkinson Hyperlegible er designet til nedsat syn og Lexend til læsbarhed; vælg dem i fanen **Design** i editoren.

### Er en timer tilgængelig for alle?
<!-- id: timers -->

Korte tidsgrænser kan udelukke folk, der har brug for mere tid. Brug en rummelig grænse, **+30 s**, eller *Vis kun uret*. Skærmlæsere hører tiden på nogle få tidspunkter, ikke hvert sekund.

### Hvad er endnu ikke helt tilgængeligt?
<!-- id: limitations -->

Spørgsmål med nål på billede forudsætter, at man kan se billedet, PDF-rapporter er ikke tagget, og lyd har transskriptioner, men ingen synkroniserede undertekster. Tilbyd alternativer, for eksempel multiple choice i stedet for en nål.

### Bærer farver alene information?
<!-- id: colour-alone -->

Nej. Mappefarver, etiketter, resultater og ændringer har altid tekst, tal eller symboler, og hvert tema opfylder kontrastkravene.

### Kan jeg tjekke kontrasten i mine brandfarver?
<!-- id: brand-contrast -->

De indbyggede temaer er testet, men Plenum kan ikke tjekke alle egne kombinationer. Brandfarver ignoreres i projektortilstand, og ikonfarver med for lav kontrast får en advarsel i billedvælgeren.

### Hvordan rapporterer jeg et tilgængelighedsproblem?
<!-- id: report-a11y -->

Kontakt din organisations supportadresse, og nævn visningen, enheden, browseren og det hjælpemiddel, du bruger.

## Sprog
<!-- category: languages -->

### Hvilke sprog taler Plenum?
<!-- id: languages -->

Engelsk, svensk, norsk bokmål, dansk og finsk, til brugerfladen, deltagervisningen og de genererede tekster.

### Hvad er publikumssproget?
<!-- id: audience-language -->

Hver præsentation har sit eget sprog for alt, hvad publikum ser: mobiler, storskærmen, indlejringer og rapporter. Det er uafhængigt af dit eget brugerfladesprog. Se [the audience language](USAGE.md#the-audience-language).

### Kan jeg vise en finsk session fra en dansk brugerflade?
<!-- id: mixed-languages -->

Ja. Sæt præsentationens sprog til finsk under **Indstillinger → Sprog**. Din konsol forbliver på dansk, mens publikum ser finsk.

### Hvilket sprog får en ny præsentation?
<!-- id: new-presentation-language -->

Dit brugerfladesprog. Skift det under **Indstillinger**, før du deler koden.

### Kan deltagerne vælge deres eget sprog?
<!-- id: participant-language -->

Deltagersiden starter på browserens sprog og har en sprogmenu. Efter deltagelsen viser mobilerne præsentationens publikumssprog.

### På hvilket sprog er eksporterne?
<!-- id: export-language -->

Rapporter som PDF, PowerPoint og Word bruger publikumssproget. CSV, Excel og JSON beholder engelske arknavne og kolonneoverskrifter, så scripts kan læse dem.

### Er hjælpen og de ofte stillede spørgsmål oversat?
<!-- id: help-languages -->

Hjælpen, vejledningen Kom i gang og disse spørgsmål findes på alle fem sprog. Brugervejledningen og listen over ændringer er på engelsk, og det står der i hjælpen.

### Er spørgsmålsbanken oversat?
<!-- id: bank-languages -->

Spørgsmålsbanken i kataloget har hvert spørgsmål på alle fem sprog, skrevet til hvert sprog, og versionerne er forbundet.

### Hvordan virker sammenslåning af ord på andre sprog?
<!-- id: merge-languages -->

**Slå ens ord sammen** fjerner almindelige flertalsendelser på præsentationens sprog, for eksempel svensk *-ar*, *-or* og *-er* eller finsk *-t*, og ignorerer accenter og store og små bogstaver.

### Kan jeg skrive mine egne oversættelser af en præsentation?
<!-- id: translate-presentation -->

En præsentation har ét publikumssprog. Til flere sprog laver du en kopi per sprog eller bruger sprogversionerne af katalogets spørgsmål.

## Integrationer
<!-- category: integrations -->

### Kan jeg bruge Plenum med PowerPoint?
<!-- id: powerpoint -->

Ja. Kør PowerPoint og storskærmen side om side, eller brug Plenum-tilføjelsesprogrammet, der viser den levende storskærm på et slide og kan skifte Plenum-slide i takt med dine PowerPoint-slides. Din administrator installerer tilføjelsesprogrammet.

### Kan jeg bruge Plenum med Google Slides?
<!-- id: google-slides -->

Ja. Tilføjelsen til Google Slides indsætter QR-koden til deltagelse og åbner oplægsholdervisningen. **Importér fil → Google Slides** gør en præsentation til en Plenum-præsentation.

### Kan jeg bruge Plenum i Teams eller Zoom?
<!-- id: teams-zoom -->

Ja. Del storskærmsvinduet i mødet, eller brug Teams-mødeappen eller Zoom-appen, så deltagerne svarer inde i mødet. **Brug i…** i konsollen har trinene for hver af dem.

### Hvad er et indlejringslink?
<!-- id: embed-link -->

En skrivebeskyttet storskærm til en intranetside, en læringsplatform eller en mødeapp. Den kan ikke skifte slide eller moderere, og den viser intet, som storskærmen ikke viser. Den udløber efter 30 dage som standard og kan tilbagekaldes.

### Kan jeg bruge Plenum i Moodle eller Canvas?
<!-- id: lms -->

Ja, hvis din administrator har tilsluttet læringsplatformen med LTI 1.3. Du tilføjer Plenum som en aktivitet, de studerende deltager uden kode, og quizpoint kan sendes til karakterbogen. Se [from a course in an LMS](USAGE.md#from-a-course-in-moodle-canvas-or-another-lms).

### Hvornår sendes karakterer til læringsplatformen?
<!-- id: lms-grades -->

Når du stopper sessionen. **Resultater → Karakterer i læringsplatformen** viser hver studerendes status, og **Send karakterer til LMS** sender dem igen, efter at du har bedømt fritekstsvar.

### Kan jeg importere fra Kahoot eller Mentimeter?
<!-- id: kahoot-mentimeter -->

Ja. Kahoots regnearksskabelon til quizzer importeres som quizspørgsmål. En resultateksport fra Mentimeter importerer spørgsmålenes titler, typer og muligheder så godt som muligt; quizspørgsmål bliver til multiple choice.

### Findes der et API?
<!-- id: api -->

Ja, Plenum har et dokumenteret HTTP-API til præsentationer, livestyring og resultater. Scripts logger ind med en Plenum-konto og kan for eksempel importere en præsentation fra YAML, starte den og eksportere resultaterne.

### Hvilke integrationer har min organisation?
<!-- id: which-integrations -->

**Brug i…** i konsollen og editoren viser en fane for PowerPoint, Google Slides, Teams og Zoom og fortæller, når din administrator har slået en af dem fra.

### Hvorfor viser tilføjelsesprogrammet "linket er udløbet"?
<!-- id: addin-expired -->

Indlejringslinket er udløbet eller tilbagekaldt. Opret et nyt i **Brug i…** og indsæt det i tilføjelsesprogrammets indstillinger.

### Kan PowerPoint-tilføjelsesprogrammet skifte Plenum-slides?
<!-- id: addin-remote -->

Ja, hvis du indsætter linket til din mobilfjernbetjening i tilføjelsesprogrammet og knytter PowerPoint-slides til Plenum-slides. Fjernbetjeningslinket bliver på din computer, aldrig i filen.

## Administration
<!-- category: administration -->

### Hvordan tilføjer jeg brugere?
<!-- id: add-users -->

Opret kontoen under **Admin → Brugere**, eller sæt flueben ved at sende en invitation pr. e-mail, så personen selv vælger sin adgangskode. Fælles login og SCIM kan oprette konti automatisk.

### Hvordan gør jeg en person til administrator?
<!-- id: make-admin -->

Skift rollen under **Admin → Brugere**. Den sidste administrator kan ikke fjernes eller degraderes.

### Hvad er enheder og enhedsadministratorer?
<!-- id: units -->

Enheder danner et træ af skoler eller afdelinger. En enhedsadministrator håndterer brugerne og grupperne i sin enhed og enhederne under den og ser deres præsentationer skrivebeskyttet. Se [units, groups and unit admins](USAGE.md#units-groups-and-unit-admins).

### Hvordan ændrer jeg serverindstillinger?
<!-- id: admin-settings -->

**Admin → Indstillinger** viser hele konfigurationen med standardværdier og værdier fra filen. Ændr indstillinger og vælg **Gem ændringer**; nogle kræver genstart, og nogle kan kun angives i konfigurationsfilen. Se [server settings](USAGE.md#server-settings).

### Jeg lukkede alle ude med en indstilling. Hvad nu?
<!-- id: settings-lockout -->

Serverens operatør kører \`plenum settings reset\` på serveren, med eller uden de nøgler, der skal nulstilles. Plenum afviser også ændringer, der ville betyde, at ingen administrator kan logge ind.

### Hvor er revisionsloggen?
<!-- id: audit-log -->

**Admin → Revisionslog** viser logins, brugerændringer, præsentationsændringer, eksporter, sletninger, livestyring og moderering. **Admin → Revisionslogens integritet** tjekker, at loggen ikke er blevet ændret.

### Hvordan ser jeg, hvor meget Plenum bruges?
<!-- id: usage-dashboard -->

**Admin → Brug** viser sessioner, deltagere og aktive oplægsholdere per enhed og periode, kun som totaler, med download som CSV og Excel.

### Kan slettede præsentationer gendannes?
<!-- id: trash -->

Ja, når papirkurven er slået til: slettede præsentationer og konti ligger i **Admin → Papirkurv** i et antal dage. Oplægsholdere kan gendanne deres egne fra siden **Konto**.

### Hvad er en retlig spærring?
<!-- id: legal-hold -->

En spærring på en præsentation eller en konto, så intet af det, den dækker, kan slettes, ryddes eller fjernes, før spærringen ophæves. Den sættes under **Admin → Retlige spærringer** med en begrundelse og en sagsreference.

### Kan sletninger kræve en ekstra administrator?
<!-- id: four-eyes -->

Ja. Med firøjneprincippet slået til sendes sletning af en konto eller af resultater til en anden administrator under **Admin → Godkendelser**.

### Hvordan tjekker jeg serverens helbred?
<!-- id: health -->

**Admin → Oversigt** viser version, database, igangværende sessioner, hukommelse og sandkassens status. \`/healthz\`, \`/readyz\` og \`/metrics\` betjener overvågningssystemer.

### Kan jeg slå demokørsler fra?
<!-- id: demo-off -->

Ja. **Admin → Indstillinger → Prøvekørsel og demo** slår demokørsler fra for organisationen; generalprøver er stadig tilgængelige.

## Sikkerhed og privatliv
<!-- category: security -->

### Hvor gemmes data?
<!-- id: data-location -->

På din organisations egen Plenum-server og dens database (SQLite, PostgreSQL eller MariaDB). Plenum sender intet til eksterne tjenester, medmindre din administrator slår e-mail, fælles login, en integration, AI eller videoindlejring til.

### Bruger Plenum cookies eller sporing?
<!-- id: cookies -->

Plenum bruger en sessionscookie til personer, der er logget ind, og gemmer en deltagernøgle i browseren. Der er ingen reklamer eller sporing, og skrifttyperne leveres af Plenum selv, ikke af Google Fonts.

### Hvordan gemmes adgangskoder?
<!-- id: password-storage -->

Som Argon2id-hashværdier, aldrig i læsbar form. Forkerte adgangskoder begrænses i hastighed, og gentagne fejl låser kontoen et stykke tid.

### Er forbindelsen krypteret?
<!-- id: encryption -->

Plenum bør altid leveres over HTTPS, enten af Plenum selv eller af en reverse proxy foran. Din administrator sætter det op.

### Kan oplægsholderen se, hvem der svarede hvad?
<!-- id: presenter-sees-identity -->

Nej. Resultater, eksporter og analyser viser aldrig, hvem der svarede, medmindre du beder om et navn eller en e-mailadresse i et formularfelt. Kaldenavne vises kun, hvor deltagerne har valgt at angive et, for eksempel på en resultatliste eller ved et spørgsmål.

### Er spørgsmålene anonyme?
<!-- id: qa-anonymous -->

Ja, medmindre deltageren har angivet et kaldenavn og vælger at vise det.

### Kan en deltager stemme to gange?
<!-- id: vote-twice -->

Ikke fra den samme browser: svarene er knyttet til en signeret nøgle, og et nyt svar erstatter det gamle. En beslutsom person kan bruge flere enheder, så brug eksamenstilstand til bindende afstemninger.

### Hvordan håndteres stødende ord?
<!-- id: profanity -->

Et filter maskerer stødende ord som standard; det kan i stedet blokere sådanne svar eller slås fra per præsentation. Formoderering holder svar væk fra storskærmen, indtil de er godkendt.

### Hvem kan se mine præsentationer?
<!-- id: who-sees-presentations -->

Dig, de personer og grupper, du deler dem med, og administratorer. Enhedsadministratorer ser deres enheders præsentationer skrivebeskyttet, og analytikere kan læse alle resultater.

### Er linket til mobilfjernbetjeningen sikkert?
<!-- id: remote-safety -->

Det handler som dig for én præsentation, udløber efter 12 timer og holder op med at virke, hvis dine rettigheder ændres. **Tilbagekald alle fjernlinks** gør alle links ugyldige på én gang. Den hemmelige del når aldrig serverlogfilerne.

### Er det sikkert at åbne selve hjælpen?
<!-- id: help-safety -->

Ja. Hjælpen viser den dokumentation, der følger med din Plenum-version, gengivet som ren tekst og links; den kører aldrig kode fra dokumenterne og åbner eksterne links i en ny fane.

### Hvad logger Plenum om deltagerne?
<!-- id: participant-logs -->

Revisionsloggen registrerer oplægsholderes og administratorers handlinger. Den registrerer ikke, hvad deltagerne svarer, og deltagernøgler holdes ude af logfilerne.

## Fejlfinding
<!-- category: troubleshooting -->

### Deltagerne får "ingen session med den kode". Hvorfor?
<!-- id: wrong-code -->

Tjek koden på storskærmen: når en kode skiftes, lukker den gamle ikke længere nye personer ind, og arkiverede eller slettede præsentationer kan man ikke deltage i. I en præsentation kun med QR-kode virker koden aldrig: deltagerne skal scanne QR-koden. Før du starter, ser de, der deltager, "Venter på oplægsholderen".

### Storskærmen opdateres ikke. Hvad kan jeg gøre?
<!-- id: screen-not-updating -->

Genindlæs storskærmsvinduet. Hvis det bliver ved, kan netværket eller en proxy blokere live-opdateringer; spørg din administrator, som kan tjekke indstillingerne for reverse proxyen.

### En deltager siger, at svaret ikke blev sendt. Hvorfor?
<!-- id: answer-not-sent -->

Svar afvises, når du er gået videre, har lukket afstemningen eller stoppet, eller når quiztiden er gået. Telefonen viser så en kort besked. Svar givet offline sendes automatisk, når telefonen er online igen.

### Login virker, men jeg ender på login-siden igen. Hvorfor?
<!-- id: login-loop -->

Browseren smed sessionscookien væk, som regel fordi Plenum åbnes over almindelig \`http://\`, mens den forventer HTTPS. Brug HTTPS-adressen.

### QR-scanneren på deltagersiden starter ikke. Hvorfor?
<!-- id: camera-blocked -->

Kameraet kræver en sikker forbindelse og tilladelse. Giv browseren adgang til kameraet, eller skriv koden i stedet.

### Jeg kan ikke kopiere deltagerlinket. Hvad kan jeg gøre?
<!-- id: clipboard-blocked -->

Nogle browsere blokerer udklipsholderen, for eksempel på en almindelig \`http://\`-adresse. Plenum viser så teksten markeret i et felt: tryk \`Ctrl+C\` (\`Cmd+C\` på Mac).

### Hvorfor kan jeg ikke uploade min video?
<!-- id: video-upload-fails -->

Videoer skal være MP4 eller WebM og højst 50 MB, medmindre din administrator har ændret grænsen. Plenum konverterer ikke videoer, så brug MP4 med H.264/AAC.

### Hvorfor ser jeg ikke AI-knapperne?
<!-- id: no-ai-buttons -->

AI-assistenten er slået fra, medmindre din administrator tilslutter en AI-model, og den skjules for præsentationer, der er fravalgt.

### Hvorfor kan jeg ikke præsentere en præsentation, der er delt med mig?
<!-- id: cannot-present -->

Du er sandsynligvis læser. Bed ejeren om redaktørrollen.

### Editoren siger, at en anden har ændret det samme slide. Hvad gør jeg?
<!-- id: edit-conflict -->

Vælg **Behold min** eller **Tag deres** for hvert slide i dialogen. Valget er ét trin i fortrydelseshistorikken, så du kan fortryde det.

### Et link til en anden præsentation er markeret som brudt. Hvorfor?
<!-- id: broken-link -->

Målet er slettet, arkiveret eller ikke længere delt med dig, eller det slide, der linkes til, er fjernet. Vælg et andet mål, eller fjern linket.

### Hvorfor åbner en planlagt session ikke?
<!-- id: schedule-missed -->

En præsentation i papirkurven eller arkiveret åbner ikke, og en start, der blev misset, mens serveren var nede, registreres som misset, medmindre planen er sat til at åbne for sent. Tjek planens liste over starter.

### Hvor får jeg mere hjælp?
<!-- id: more-help -->

Læs [brugervejledningen](USAGE.md), eller kontakt din organisations Plenum-administrator eller supportadresse.
`;export{e as default};