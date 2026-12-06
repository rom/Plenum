var e=`# Vanliga frågor

Korta svar om hur du använder och driver Plenum. [Användarhandboken](USAGE.md) (på engelska) har detaljerna, och guiden [Kom igång](TUTORIAL.md) tar dig genom en första presentation. Varje fråga har samma id på alla språk.

## Kom igång
<!-- category: getting-started -->

### Vad är Plenum?
<!-- id: what-is-plenum -->

Plenum är ett verktyg för liveomröstningar, ordmoln, quiz, skalor, rangordningar, enkäter och anonyma frågor. Du bygger en presentation, visar den på storbilden, och publiken svarar från sina egna mobiler eller datorer.

### Behöver deltagarna en app eller ett konto?
<!-- id: participants-need-app -->

Nej. Deltagarna ansluter i vilken webbläsare som helst med en kod eller genom att skanna en QR-kod. De loggar bara in när du slår på provläge eller kör presentationen från en lärplattform.

### Hur gör jag min första presentation?
<!-- id: first-presentation -->

Välj **Ny presentation** på startsidan. Du får en flervalsfråga som är redo att redigeras: skriv frågan, ändra alternativen och klicka på **Presentera**. Guiden [Kom igång](TUTORIAL.md) går igenom varje steg.

### Vilka vyer har Plenum?
<!-- id: three-views -->

**Redigeraren** där du bygger bilder, **presentatörskonsolen** på din dator med alla kontroller, **storbilden** för projektorn eller den delade skärmen och **deltagarvyn** på mobilerna. Se [the three views](USAGE.md#the-three-views).

### Vad är välkomstrundturen?
<!-- id: welcome-tour -->

Första gången du loggar in visar startsidan en kort guidad rundtur genom Plenums viktigaste delar. Du kan starta den igen under **Konto → Välkomstrundtur → Visa välkomstrundturen igen**.

### Var hittar jag hjälp i Plenum?
<!-- id: where-is-help -->

Tryck \`?\` på vilken sida som helst i appen, eller välj **Hjälp** i sidhuvudet eller i menyn bakom dina initialer. Hjälpen har kortkommandona, guiden Kom igång, användarhandboken, de här frågorna och listan över ändringar. I presentatörskonsolen öppnar \`?\` den också, med konsolens kortkommandon först.

### Vilka webbläsare stöder Plenum?
<!-- id: browsers -->

Plenum är en webbapplikation för aktuella webbläsare på mobiler, surfplattor och datorer. Deltagarna behöver bara en webbläsare; presentatörskonsolen och storbilden körs i webbläsaren på din dator.

### Kan jag prova en presentation innan publiken kommer?
<!-- id: try-before -->

Ja. **Repetera** på presentationskortet eller i redigeraren startar en privat kopia med en simulerad publik som ansluter och svarar. Ingenting från en repetition sparas. Se [rehearsal and demo mode](USAGE.md#rehearsal-and-demo-mode).

### Fungerar Plenum utan internetanslutning?
<!-- id: offline-network -->

Plenum körs på din organisations egen server, så det fungerar i ett lokalt nätverk så länge mobilerna och presentatören når servern. Mobilerna behåller svar som inte kunde skickas och skickar dem när anslutningen är tillbaka.

### Vad är skillnaden mellan en presentation och ett tillfälle?
<!-- id: presentation-vs-session -->

En presentation är själva bildspelet. Ett tillfälle (session) är en körning av den med en publik. Varje körning behåller sina egna svar, så du kan visa samma presentation många gånger och jämföra tillfällena.

### Kan Plenum installeras som en app?
<!-- id: install-as-app -->

Deltagarna kan lägga till Plenum på hemskärmen. Efter första besöket sparar mobilen deltagarsidan, så den visar fortfarande den senaste frågan när anslutningen bryts. Sidor för presentatörer och administratörer visas aldrig från denna offlinekopia.

### Finns det en guide för administratörer?
<!-- id: admin-guide -->

Ja. Installationsguiden, konfigurationsreferensen och säkerhetsdokumentationen följer med Plenum. Din administratör hittar dem i mappen \`docs\` i utgåvan; [användarhandboken](USAGE.md#administration) beskriver administrationssidorna.

## Konton och inloggning
<!-- category: accounts -->

### Vem kan logga in i Plenum?
<!-- id: who-signs-in -->

Personer med konto: presentatörer, analytiker och administratörer. Administratörer skapar konton eller bjuder in personer via e-post, och konton kan också komma från enkel inloggning (SSO) eller en lärplattform. Deltagare behöver inga konton.

### Vilka roller finns det?
<!-- id: roles -->

**Presentatör** skapar, redigerar och visar sina egna presentationer. **Analytiker** läser och exporterar resultaten från alla presentationer men kan inte redigera eller presentera. **Admin** kan göra allt. Se [roles](USAGE.md#roles).

### Hur byter jag lösenord?
<!-- id: change-password -->

Öppna **Konto** (knappen med dina initialer) och använd **Byt lösenord**. Ett lösenord måste ha minst 12 tecken (din administratör kan kräva fler) och får inte vara ett vanligt lösenord.

### Jag har glömt mitt lösenord. Vad gör jag?
<!-- id: forgot-password -->

När e-post är konfigurerad har inloggningssidan **Glömt lösenordet?**. Du får en länk som fungerar en gång inom 30 minuter. Annars ber du en administratör att återställa ditt lösenord.

### Mitt konto är låst. Varför?
<!-- id: account-locked -->

Efter fem felaktiga lösenord i rad låses kontot i 15 minuter. Vänta, eller fråga en administratör. Misslyckade försök visas för dig nästa gång du loggar in.

### Hur slår jag på tvåstegsverifiering?
<!-- id: enable-mfa -->

Under **Konto → Tvåstegsverifiering** väljer du **Konfigurera tvåstegsverifiering**, skannar QR-koden med en autentiseringsapp och anger den sexsiffriga koden. Vissa roller måste slå på den vid nästa inloggning om administratören kräver det.

### Jag har tappat mobilen med autentiseringsappen. Hur kommer jag in?
<!-- id: lost-mfa -->

Be en administratör att återställa din tvåstegsverifiering under **Admin → Användare**. Du konfigurerar den sedan igen vid nästa inloggning.

### Kan jag logga in med min organisations konto?
<!-- id: single-sign-on -->

Ja, om din administratör har konfigurerat enkel inloggning med OpenID Connect (till exempel Microsoft Entra ID, Google Workspace, Keycloak eller Okta) eller SAML 2.0. Inloggningssidan visar då en knapp för det.

### Vad är meddelandet jag ser efter inloggningen?
<!-- id: signin-notice -->

Det visar när och varifrån du loggade in förra gången och hur många misslyckade försök det har varit sedan dess. Om det inte var du, byt lösenord. Se [last sign-in](USAGE.md#last-sign-in-and-recent-sign-ins).

### Var ser jag mina senaste inloggningar?
<!-- id: recent-signins -->

Under **Konto → Senaste inloggningar**: dina tio senaste inloggningar med tid, IP-adress, webbläsare och system, och hur du loggade in.

### Hur länge förblir jag inloggad?
<!-- id: session-length -->

En inloggning varar som standard i 12 timmar; din administratör kan ändra det. Att logga ut avslutar den direkt, och att återställa lösenordet med en länk loggar ut dig överallt.

### Hur ändrar jag språk eller utseende i Plenum för mig själv?
<!-- id: personal-appearance -->

Språkmenyn i sidhuvudet byter gränssnittets språk. **Konto → Utseende** väljer ljust, mörkt, hög kontrast eller ett annat tema för appen; valet följer dig till alla datorer.

### Kan jag ladda ner de uppgifter Plenum har om mig?
<!-- id: my-data -->

Ja. **Konto → Dina uppgifter** laddar ner en ZIP-fil med din profil, dina presentationer, delningar, mappar, bilder och granskningsloggens poster om dig.

## Skapa presentationer
<!-- category: creating -->

### Hur lägger jag till en bild?
<!-- id: add-slide -->

Välj **Lägg till bild** i redigeraren och välj en typ. Bildlistan till vänster visar alla bilder; dra dem eller använd flyttknapparna för att ändra ordningen.

### Måste jag spara?
<!-- id: saving -->

Nej. Redigeraren sparar varje ändring automatiskt och visar **Alla ändringar sparade** när den är klar.

### Kan jag ångra en ändring?
<!-- id: undo -->

Ja. \`Ctrl+Z\` (\`Cmd+Z\` på Mac) ångrar och \`Ctrl+Shift+Z\` eller \`Ctrl+Y\` gör om, även med knapparna bredvid sparstatusen. De senaste 100 stegen sparas medan redigeraren är öppen. Se [undo and redo](USAGE.md#undo-and-redo-in-the-editor).

### Vad visar förhandsvisningarna i redigeraren?
<!-- id: previews -->

Redigeraren visar levande förhandsvisningar av storbilden och mobilen sida vid sida, så att du ser vad publiken kommer att se medan du redigerar.

### Kan jag dölja en bild utan att radera den?
<!-- id: hide-slide -->

Kryssa i **Dölj den här bilden**. Dolda bilder finns kvar i presentationen men **Nästa** och **Föregående** hoppar över dem; du kan ändå visa en med avsikt från bildlistan i presentatörskonsolen.

### Hur lägger jag till talarmanus?
<!-- id: speaker-notes -->

Varje bild har fältet **Talarmanus** i redigeraren. Anteckningarna visas i presentatörskonsolen och på mobilfjärrkontrollen, aldrig på storbilden eller deltagarnas mobiler.

### Kan jag utgå från en mall?
<!-- id: start-from-template -->

Ja. **Mallar** på startsidan listar de inbyggda mallarna och organisationens mallar, med sökning och filter. **Använd** skapar en egen kopia.

### Kan jag importera frågor från ett kalkylblad?
<!-- id: import-spreadsheet -->

Ja. **Importera fil** läser CSV- och Excelfiler med en rad per bild, ett Kahoot-quizkalkylblad och en resultatexport från Mentimeter. Du ser en förhandsvisning först och ingenting sparas förrän du bekräftar. Se [importing questions](USAGE.md#importing-questions).

### Kan jag göra om mina PowerPoint-bilder till frågor?
<!-- id: pptx-to-questions -->

Ja. **Bilder → frågor** på startsidan läser en \`.pptx\`-fil eller en textdisposition och föreslår en fråga för varje bild. Du väljer vad du vill behålla.

### Kan jag skriva en presentation som text?
<!-- id: markdown-presentation -->

Ja. Plenum Markdown är en lättläst textform av en hel presentation. Exportera den från redigerarens inställningar och importera den igen med **Importera fil**. YAML och JSON fungerar också.

### Hur organiserar jag många presentationer?
<!-- id: folders-tags -->

Använd mappar och taggar på startsidan. Mappar är personliga och kan ha en färg; taggar hör till presentationen. Sökrutan hittar titlar, anslutningskoder och taggar. Se [folders and tags](USAGE.md#folders-and-tags-on-the-dashboard).

### Hur kopierar jag en presentation?
<!-- id: duplicate -->

Använd **Duplicera** på presentationskortet. Kopian behåller bilder, inställningar, taggar och mapp men får en ny anslutningskod och inga resultat.

### Vad händer när jag raderar en presentation?
<!-- id: delete-presentation -->

Den raderas tillsammans med sina resultat. Om din administratör har slagit på papperskorgen ligger den där en tid och du kan återställa den från sidan **Konto**.

### Kan jag ändra tema och typsnitt?
<!-- id: theme-font -->

Ja. Fliken **Design** i redigeraren har 39 teman, 21 typsnitt, ramar, layouter och varumärkesfärger. Alla teman är kontrollerade för kontrast enligt WCAG 2.1 AA. Se [branding, themes and layouts](USAGE.md#branding-themes-and-layouts).

### Kan jag lägga till min logotyp?
<!-- id: logo -->

Ja, i fliken **Design**: ladda upp en bild eller välj en från bildbiblioteket. Din administratör kan också ställa in en logotyp för hela organisationen.

### Kan en presentation öppnas av sig själv vid en viss tid?
<!-- id: schedule -->

Ja. **Schemalägg** i redigeraren eller på presentationskortet öppnar presentationen vid ett datum och en tid, en gång eller återkommande, med ett valfritt svarsfönster. Se [scheduled sessions](USAGE.md#scheduled-and-recurring-sessions).

## Bildtyper
<!-- category: slide-types -->

### Vilka frågetyper finns det?
<!-- id: question-types -->

Flerval, bildval, ordmoln, öppen text, skala, rangordning, 100 poäng, gissa talet, skjutreglage med mål, positionering på två axlar, brainstorming i kvadranter, förutsägelse, före/efter, bäst–sämst, parvis jämförelse, nål på bild, formulär, ja/nej, NPS, fyll i luckorna, kategorisera, pussel, quiz, topplista, frågor (Q&A) och innehållsbilder. Se [question types](USAGE.md#question-types).

### Hur många alternativ kan en flervalsfråga ha?
<!-- id: mc-options -->

Från 1 till 30 alternativ, eventuellt med bilder. Slå på flerval för att låta deltagarna välja flera, och begränsa hur många med *max antal val*.

### Hur räknar ordmolnet orden?
<!-- id: word-cloud-count -->

Orden normaliseras: gemener används, skiljetecken tas bort i kanterna och osynliga tecken rensas, så att "Fika!" och "fika" räknas som samma ord. Upprepade ord blir större. **Slå ihop liknande ord** slår också ihop pluralformer och små stavfel.

### Hur många ord kan varje deltagare skicka till ett ordmoln?
<!-- id: word-cloud-entries -->

Från 1 till 10 svar per person (3 som standard), vart och ett på upp till 50 tecken (25 som standard).

### Vad är skillnaden mellan en skala och ett skjutreglage?
<!-- id: scale-vs-slider -->

En **skala** bedömer ett eller flera påståenden på ett intervall som 1–5. Ett **skjutreglage med mål** ber om ett värde på ett märkt intervall och kan dölja ett rätt värde som du visar senare, med en tolerans.

### Vad är en innehållsbild?
<!-- id: content-slide -->

En bild utan fråga: en rubrik, text, en bild och eventuellt ett datadiagram. Använd den för information, en paus eller en agenda mellan frågorna.

### Kan jag visa mitt eget diagram?
<!-- id: data-charts -->

Ja. Innehållsbilder kan ha ett datadiagram som du skriver in: staplar, liggande staplar, ring, linje, tratt, mätare, vattenfall, radar, staplade staplar eller en tabell. Se [charts on content slides](USAGE.md#charts-on-content-slides).

### Vad är start-, paus- och slutskärmarna?
<!-- id: frame-screens -->

Bildtyper som ramar in ett tillfälle: en välkomstskärm med anslutningskod och agenda, en paus med nedräkning och en slutskärm med tack och en länk för återkoppling. \`W\`, \`B\` och \`E\` visar dem över vilken bild som helst under presentationen. Se [start, pause and end screens](USAGE.md#start-pause-and-end-screens).

### Vad är en formulärbild?
<!-- id: form-slide -->

En bild med 1–30 fält: kort eller lång text, tal, e-post, val, en ja/nej-ruta, ett datum eller ett betyg. Svar med e-postadresser visas bara i exporten.

### Vad är positionering på två axlar?
<!-- id: positioning -->

Deltagarna placerar saker på en tavla med två axlar, till exempel insats och effekt. Storbilden visar varje saks genomsnittliga position och spridningen. Se [exercises and positioning](USAGE.md#exercises-and-positioning).

### Vilka pussel finns det?
<!-- id: puzzles -->

Korsord, ordletning, sudoku, bildpussel, nonogram och bingo. De fylls i på storbilden när publiken löser dem. Se [puzzles](USAGE.md#puzzles).

### Hur fungerar Net Promoter Score?
<!-- id: nps -->

Deltagarna väljer 0–10. Poängen är andelen ambassadörer (9–10) minus andelen kritiker (0–6), från −100 till +100, och storbilden visar fördelningen och ett histogram.

### Kan deltagarna rangordna saker?
<!-- id: ranking -->

Ja. En rangordningsbild ordnar 2–20 saker, och resultaten sorteras efter poäng med den genomsnittliga placeringen. Bäst–sämst och parvis jämförelse är andra sätt att prioritera.

### Kan alternativen blandas för varje deltagare?
<!-- id: shuffle -->

Ja. **Blanda alternativen för varje deltagare** fungerar för flerval, bildval och quiz med val. Varje person får sin egen fasta ordning, storbilden behåller redigerarens ordning och resultaten påverkas inte.

### Kan jag fråga hur säkra deltagarna är?
<!-- id: confidence -->

Ja. Flerval, bildval, ja/nej och quiz med val kan be deltagarna ange hur säkra de är tillsammans med svaret.

### Kan en bild ha en nedräkning?
<!-- id: countdown -->

Ja, alla bilder utom quizfrågor: 10 sekunder till 30 minuter. Vid noll kan den stänga svaren eller bara visa klockan. Se [countdown](USAGE.md#countdown).

## Quiz
<!-- category: quizzes -->

### Hur gör jag ett quiz?
<!-- id: make-quiz -->

Lägg till en **Quiz**-bild, markera rätt svar och ange tidsgräns och poäng. Lägg till en **Topplista**-bild där du vill visa ställningen.

### Vilka sorters quizfrågor finns det?
<!-- id: quiz-kinds -->

Flerval, sant eller falskt, skriv svaret, rätt ordning, närmaste tal, para ihop, sortera i grupper, nål på bilden och bedömd fritext. Se [quiz types](USAGE.md#quiz-types).

### Hur räknas quizpoängen?
<!-- id: quiz-scoring -->

Ett rätt svar ger mellan 100 % av poängen (svar direkt) och 50 % (vid tidsgränsen). Fel svar ger inget. Vissa typer ger delpoäng, till exempel andelen saker i rätt ordning.

### Hur länge kan en quizfråga pågå?
<!-- id: quiz-time -->

Från 5 till 300 sekunder; en bedömd fritextfråga upp till 900 sekunder. När tiden är slut visas svaret automatiskt, eller så visar du det tidigare.

### Kan deltagarna ändra ett quizsvar?
<!-- id: quiz-final -->

Nej. Quizsvar är slutgiltiga. De flesta andra frågetyper kan ändras tills du stänger röstningen.

### Kan rätt svar läcka ut före avslöjandet?
<!-- id: quiz-no-leak -->

Nej. Servern håller inne rätta alternativ, godkända svar, ordningar, par, grupper, tal och förklaringar tills avslöjandet, så ingenting på mobilerna eller storbilden avslöjar dem.

### Kan jag förklara svaret?
<!-- id: quiz-explanation -->

Ja. Varje quizfråga kan ha en förklaring på upp till 1000 tecken. Den visas efter avslöjandet på storbilden och mobilerna, och i exporterna.

### Godtas stavfel i frågor där man skriver svaret?
<!-- id: type-answer-typos -->

Skiftläge, accenter, skiljetecken och extra mellanslag ignoreras alltid. Med **ungefärlig matchning** påslagen räknas också små stavfel: en fel bokstav från fyra bokstäver, två från åtta.

### Hur bedömer jag fritextsvar i ett quiz?
<!-- id: grade-free-text -->

Svar som stämmer med ett godkänt svar bedöms automatiskt. Resten väntar i fliken **Bedömning** i presentatörskonsolen, där du markerar dem som rätt, delvis rätt eller fel, med en valfri kommentar.

### Kan man spela i lag?
<!-- id: teams -->

Ja. Slå på **Spela quiz i lag** i inställningarna, med 2–12 lag. Deltagarna väljer ett lag eller delas in automatiskt, och topplistan visar lagens ställning. Se [team play](USAGE.md#team-play).

### Vilka namn visas på topplistan?
<!-- id: leaderboard-names -->

Smeknamn om du låter deltagarna välja ett; annars vänliga pseudonymer som "Modig utter". Riktiga namn visas aldrig.

### Kan jag återanvända quizfrågor?
<!-- id: reuse-quiz -->

Ja. Spara frågor eller hela quizset i katalogen, eller infoga färdiga quizset därifrån. Katalogen kan också dra slumpade frågor ur ett set.

## Presentera
<!-- category: presenting -->

### Hur börjar jag presentera?
<!-- id: start-presenting -->

Klicka på **Presentera**. Presentatörskonsolen öppnas på din dator och storbilden öppnas i ett annat fönster eller en annan flik; lägg den på projektorn. Tryck på **Start** när du är redo.

### Vad ser deltagarna innan jag startar?
<!-- id: before-start -->

De ser "Väntar på presentatören" tills du startar. När du har stoppat ser de det igen.

### Vilka kortkommandon har konsolen?
<!-- id: console-shortcuts -->

\`→\`, \`Mellanslag\` eller \`PageDown\` nästa, \`←\` eller \`PageUp\` föregående, \`R\` resultat, \`L\` lås röstningen, \`H\` dölj anslutningsraden, \`T\` nedräkning, \`F\` helskärm, \`Q\` frågor, \`C\` projektorläge, \`J\` QR-kod för anslutning, \`W\`, \`B\` och \`E\` start-, paus- och slutskärm, \`+\`, \`-\` och \`0\` zoom, och \`?\` för hjälpen. Fliken **Kortkommandon** i hjälpen listar alla.

### Fungerar en presentationsklickare?
<!-- id: clicker -->

Ja. Klickare som skickar PageUp och PageDown fungerar direkt.

### Hur döljer jag resultaten tills jag är redo?
<!-- id: hide-results -->

Slå på *dölj resultat* för presentationen, eller växla resultaten per bild med \`R\` eller knappen. Deltagarna och storbilden ser ingenting förrän du visar dem.

### Hur stoppar jag nya svar?
<!-- id: lock-voting -->

Tryck \`L\` eller **Stäng röstningen**. Resultaten ligger kvar på skärmen medan ni diskuterar dem, och \`L\` öppnar röstningen igen.

### Hur ställer jag samma fråga igen?
<!-- id: reset-slide -->

**Återställ** startar en ny omgång av den aktuella bilden. Tidigare svar arkiveras i stället för att visas och finns kvar i analysen.

### Kan jag lägga till en fråga under tillfället?
<!-- id: follow-up -->

Ja. **Ställ följdfråga** infogar en flervalsfråga eller öppen fråga efter den aktuella bilden och kan öppna den direkt. Deltagarna behåller sin plats. Se [ask a follow-up](USAGE.md#ask-a-follow-up).

### Kan jag styra presentationen från mobilen?
<!-- id: phone-remote -->

Ja. **Mobilfjärrkontroll** i konsolen visar en QR-kod; skanna den så får mobilen stora knappar för Föregående och Nästa, resultat, röstning, timer, anteckningar och moderering av frågor. Länken är personlig och gäller i 12 timmar. Se [phone remote](USAGE.md#phone-remote).

### Vad är projektorläge?
<!-- id: projector-mode -->

En variant av temat med hög kontrast för bleka projektorer: enfärgad bakgrund, maximal textkontrast och tjockare diagramlinjer. Tryck \`C\` eller använd kortet **Storbild**. Se [projector mode and zoom](USAGE.md#projector-mode-and-zoom).

### Texten är för liten för bakersta raden. Vad kan jag göra?
<!-- id: zoom -->

Zooma storbilden från konsolen med \`+\`, \`-\` och \`0\` (50 till 300 %), eller zooma bara en skärm från dess eget fönster.

### Kan jag visa ett svar i stort format?
<!-- id: show-answer-large -->

Ja. Klicka på ett fritextsvar eller en fråga i konsolens lista, eller på storbilden, för att visa det stort på alla storbilder. \`Esc\` stänger det.

### Hur visar jag QR-koden för anslutning igen under tillfället?
<!-- id: show-qr -->

Tryck \`J\` eller **Visa QR**: en QR-kod i helskärm täcker storbilden tills du trycker igen. Klicka på en QR-kod som du ser som presentatör för att förstora den bara i det fönstret.

### Kan jag gå vidare till en annan presentation under ett tillfälle?
<!-- id: links-between -->

Ja. Bilder kan ha länkar till andra presentationer, och en presentation kan ange nästa. Storbilden och mobilerna följer med, och varje presentation behåller sina egna resultat. Se [links between presentations](USAGE.md#links-between-presentations).

### Hur avslutar jag tillfället?
<!-- id: end-session -->

Tryck på **Stoppa**. Deltagarna ser "Väntar på presentatören", och resultaten finns kvar på resultatsidan. Att först visa en slutskärm är ett vänligt sätt att avrunda.

### Hur kör jag samma presentation igen med tomma resultat?
<!-- id: new-session -->

Använd **Ny session** på presentationskortet eller i konsolen. De tidigare svaren sparas som ett eget tillfälle.

## Publik och anslutning
<!-- category: audience -->

### Hur ansluter deltagarna?
<!-- id: how-join -->

De skannar QR-koden på storbilden, eller öppnar er Plenum-adress och skriver koden. Mellanslag och bindestreck i koden spelar ingen roll, och det spelar ingen roll om bokstäverna är stora eller små.

### Kan jag välja min egen anslutningskod?
<!-- id: custom-code -->

Ja. **Byt kod** i konsolens sidhuvud eller under **Inställningar → Anslutning** godtar 4–12 bokstäver eller siffror, till exempel \`BIOLOGI7\`. Koden måste vara ledig på servern och får inte vara stötande.

### Kan jag hindra att koden sprids vidare?
<!-- id: qr-only -->

Ja. **Anslut bara via QR-kod eller länk** ersätter koden med en QR-kod och en länk som bär en lång slumpmässig nyckel. Att skriva en kod fungerar då inte. Se [QR-only joining](USAGE.md#session-code-and-qr-only-joining).

### Vad gör jag om mobilens kameraapp inte läser QR-koder?
<!-- id: qr-in-app -->

Tryck på **Gå med via QR-kod** på anslutningssidan: Plenum ber om kameran och läser koden själv. Det kräver en säker (HTTPS-)anslutning.

### Är deltagarna anonyma?
<!-- id: anonymous -->

Ja, som standard. En slumpmässig identifierare i webbläsaren gör att en omladdning inte tappar rösten och förhindrar dubbelröstning. Smeknamn är frivilliga, och provläget sparar bara en pseudonym.

### Kan deltagarna ändra sitt svar?
<!-- id: change-answer -->

De flesta svar kan ändras tills du stänger röstningen: val, skalor, rangordningar, poäng, tal, skjutreglage, matriser, nålar och formulär. Quizsvar är slutgiltiga.

### Vad händer vid dålig wifi-anslutning?
<!-- id: bad-wifi -->

Mobilen sparar först varje svar och skickar det när den kan, och servern räknar ett återsänt svar bara en gång. Mobilen visar *Väntar på anslutning*, *Skickat* eller *Ditt svar är sparat*.

### Kan deltagarna ställa frågor?
<!-- id: participants-ask -->

Ja, när frågor (Q&A) är påslaget. De kan fråga på vilken bild som helst och rösta upp andras frågor. Med moderering påslagen väntar frågorna på ditt godkännande.

### Kan deltagarna skicka emoji-reaktioner?
<!-- id: reactions -->

Ja, med **Inställningar → Emoji-reaktioner** påslaget. När man trycker på en emoji svävar den upp över storbilden. Du kan välja en egen uppsättning på upp till 8 emoji, eller stänga av reaktioner på en bild. Se [emoji reactions](USAGE.md#emoji-reactions).

### Hur många kan ansluta?
<!-- id: how-many -->

Upp till 10 000 per presentation som standard; din administratör bestämmer gränsen. Stora evenemang kan köras på flera servrar tillsammans.

### Kan deltagarna göra texten större?
<!-- id: participant-text-size -->

Ja. Knappen **T** överst på mobilen ändrar textstorleken från 80 till 200 %, oberoende av webbläsarens zoom.

### Kan deltagarna svara i egen takt?
<!-- id: self-paced -->

Ja. Ställ in presentationen på publikens takt: deltagarna svarar då på alla frågor i sin egen takt, till exempel i en kursutvärdering. Hopplogik kan skicka dem olika vägar. Se [self-paced surveys](USAGE.md#self-paced-surveys-audience-pace).

### Kan bara vissa personer delta?
<!-- id: exam-mode -->

Ja. Provläget ber deltagarna logga in med organisationens konto och kan begränsa dem till vissa e-postdomäner eller grupper. Plenum sparar bara en pseudonym. Se [exam mode](USAGE.md#exam-mode-participant-sign-in).

### Kan deltagarna se hur långt de har kommit i presentationen?
<!-- id: progress-meter -->

Ja. **Inställningar → Framsteg på deltagarnas skärmar** visar en förloppsmätare på mobilerna, i en av åtta utformningar, till exempel "Fråga 3 av 8".

### Kan deltagarna ladda ner sina egna svar?
<!-- id: download-my-answers -->

Ja. **Ladda ner mina svar** på mobilen ger dem deras svar som JSON eller som ett dokument.

## Resultat och export
<!-- category: results -->

### Var ser jag resultaten?
<!-- id: where-results -->

Öppna **Resultat** på presentationskortet eller i redigeraren. Resultatsidan visar varje bilds resultat och hela listan med frågor.

### Vilka exportformat finns det?
<!-- id: export-formats -->

CSV, Excel, PDF, PowerPoint och Markdown, och under **Fler format** även Word, RTF, SVG och JPG. Se [export formats](USAGE.md#export-formats).

### Visar exporterna vem som svarade vad?
<!-- id: export-identities -->

Nej. Deltagarna visas bara som pseudonymer som \`P-1a2b3c4d\` i CSV och Excel, och dokumenten innehåller inga identiteter, e-postsvar eller namn från frågorna.

### Varför ser å, ä och ö konstiga ut i Excel?
<!-- id: csv-letters -->

Det ska de inte: CSV-exporten börjar med en UTF-8-byteordningsmarkering så att Excel visar å, ä, ö, æ och ø. Om de ändå ser fel ut, använd Excel-exporten (XLSX).

### Varför visar PDF:en ett frågetecken i stället för emoji?
<!-- id: pdf-emoji -->

PDF-typsnitten saknar emoji. PowerPoint och Markdown behåller emoji; JPG visar dem som rutor.

### Hur jämför jag hur olika grupper svarade?
<!-- id: breakdown -->

Använd **Dela upp efter…** på resultatsidan: dela upp deltagarna efter en envalsfråga och jämför deras svar på en annan fråga. Små grupper slås ihop för att skydda anonymiteten. Se [break down by](USAGE.md#break-down-by).

### Vad gör "Visa spridning"?
<!-- id: spread -->

Den visar hur eniga deltagarna var: lådagram, kvartiler och standardavvikelse för tal och skalor, och konfidensintervall för val. Se [spread of the answers](USAGE.md#spread-of-the-answers).

### Hur delar jag resultat med personer som saknar konto?
<!-- id: share-results -->

**Dela resultat** skapar en skrivskyddad länk till de godkända sammanställda resultaten, live eller som en fryst ögonblicksbild, med ett utgångsdatum. Du kan återkalla den när som helst. Se [sharing results](USAGE.md#sharing-results).

### Hur raderar jag resultaten?
<!-- id: erase-results -->

**Radera resultat** tar permanent bort alla deltagardata i presentationen, inklusive alla tillfällen. En rättslig spärr eller en godkännanderegel från din administratör kan stoppa eller fördröja det.

### Hur länge sparas resultaten?
<!-- id: retention -->

Deltagardata raderas automatiskt efter organisationens lagringstid, som standard 180 dagar. **Lagringstid** på resultatsidan kan ange en annan tid för en presentation om din administratör tillåter det.

### Varför visar vissa likadana svar ett antal?
<!-- id: identical-answers -->

Öppna svar som flera personer skrivit likadant visas en gång med en ×N-etikett, de vanligaste först. När du modererar ett sådant svar godkänns eller döljs alla dess kopior.

### Kan jag ladda ner själva presentationen?
<!-- id: download-presentation -->

Ja. Redigerarens inställningar laddar ner den som YAML, JSON eller Markdown, som kan importeras igen. **Fler format** ger bilderna som PDF, PowerPoint, Word, RTF, SVG eller JPG.

### Kan jag se resultaten från ett tidigare tillfälle?
<!-- id: earlier-session-results -->

Ja. Listan **Tillfälle** på resultatsidan visar de aktuella resultaten eller ett tidigare tillfälle; alla diagram och nedladdningar använder sedan det.

## Rapporter och analys
<!-- category: analytics -->

### Vad är rapportverktyget?
<!-- id: report-builder -->

Det sätter ihop en rapport av de delar du väljer: sammanfattning, resultat, uppdelningar, quiz och topplista, frågor, teman och insikter, för ett eller flera tillfällen, som PDF, PowerPoint, Excel, CSV eller Markdown. Se [report builder](USAGE.md#report-builder).

### Kan jag spara en rapport?
<!-- id: save-report -->

Ja. **Spara rapport** sparar valen i presentationen; en sparad rapport byggs av aktuella data varje gång någon laddar ner den.

### Vad är "Analys över tid"?
<!-- id: analytics-over-time -->

Den jämför svaren på samma presentation över tillfällen, omgångar och kohorter, till exempel en kurs som ges varje termin, och visar trender. Se [analytics over time](USAGE.md#analytics-over-time).

### Vad är en kohort?
<!-- id: cohort -->

En etikett du ger tillfällen som hör ihop, till exempel "Kvällsgruppen". Tillfällen med samma kohort slås ihop när du jämför kohorter.

### Vad är insikter om ett tillfälle?
<!-- id: session-insights -->

För ett tillfälle: svarsfrekvens och bortfall per fråga, mediantiden för att svara, för quiz hur många som svarade rätt och hur väl varje fråga skiljer starka från svaga deltagare, en tidslinje över deltagandet och siffror om frågorna.

### Varför visar vissa siffror ett streck?
<!-- id: small-groups -->

Siffror för färre deltagare än minsta gruppstorlek (5 som standard) döljs så att ingens svar kan räknas ut.

### Var hittar jag alla tillfällen?
<!-- id: sessions-tab -->

Fliken **Tillfällen** högst upp listar varje körning av de presentationer vars resultat du får se, med filter. Markera tillfällen för att öppna, ladda ner, rapportera eller jämföra dem. Se [sessions](USAGE.md#sessions).

### Kan jag ladda ner resultaten från flera tillfällen på en gång?
<!-- id: download-sessions -->

Ja. Markera upp till 20 tillfällen i fliken **Tillfällen** och välj **Ladda ner resultat** med ett format; varje tillfälle blir en egen fil.

### Kan AI sammanfatta svaren?
<!-- id: ai-summary -->

Om din administratör har anslutit en AI-modell grupperar **Sammanfatta svaren** öppna svar i teman med citat, och **Föreslå följdfrågor** föreslår nästa frågor. Det är avstängt som standard. Se [AI assistant](USAGE.md#ai-assistant-optional).

### Vilka data får AI-assistenten?
<!-- id: ai-data -->

Presentationens titel, frågornas titlar och svarens text, med e-postadresser, telefonnummer och personnummer maskerade. Aldrig deltagar-id, smeknamn, e-postsvar eller dolda poster. Du kan undanta en presentation helt.

### Vad är teman i öppna svar?
<!-- id: open-text-themes -->

Plenum grupperar fritextsvar efter gemensamma nyckelord, utan AI. Teman visas på resultatsidan och i konsolen, aldrig på storbilden eller mobilerna.

### Räknas en repetition i statistiken?
<!-- id: rehearsal-stats -->

Nej. Ingenting från en repetition eller demo hamnar i resultat, exporter, analyser, användningsöversikten eller lärplattformens betygsbok.

## Delning och samarbete
<!-- category: sharing -->

### Hur delar jag en presentation med en kollega?
<!-- id: share-colleague -->

Öppna **Dela** på presentationen, skriv kollegans namn eller adress och välj en roll: läsare, redaktör eller medägare. Se [sharing with colleagues](USAGE.md#sharing-with-colleagues).

### Vad kan varje delningsroll göra?
<!-- id: share-roles -->

En **läsare** ser presentationen och dess resultat och kan exportera dem. En **redaktör** kan dessutom redigera och presentera. En **medägare** kan dessutom dela, radera resultat och radera presentationen.

### Kan jag dela med en hel grupp?
<!-- id: share-group -->

Ja. Under **Grupper med åtkomst** väljer du en grupp, till exempel "Mattelärare", och en roll. Varje medlem får den rollen; den starkaste behörigheten gäller när någon har flera.

### Kan flera personer redigera samtidigt?
<!-- id: co-editing -->

Ja. Ändringar på olika bilder slås ihop automatiskt. Bara när två personer ändrar samma bild väljer du **Behåll min** eller **Ta deras**. Se [editing together](USAGE.md#editing-together).

### Hur ser jag vem mer som redigerar?
<!-- id: who-is-here -->

De runda initialerna bredvid titeln visar vem som har presentationen öppen, och en pennsymbol markerar bilden som någon arbetar med.

### Kan någon annan moderera frågorna?
<!-- id: q-and-a-moderators -->

Ja. Dela presentationen med rollen **Kan moderera frågor och se resultat**. Moderatorer arbetar i moderatorvyn och kan inte redigera eller presentera. Se [moderating Q&A as a team](USAGE.md#moderating-qa-as-a-team).

### Kan paneldeltagare se bara sina egna frågor?
<!-- id: speaker-view -->

Ja. Tilldela frågor till en talare; talarvyn ("Mina frågor") listar bara de frågor som tilldelats den personen.

### Var finns presentationer som andra har delat med mig?
<!-- id: shared-with-me -->

Under **Delade med mig** på startsidan, med ägarens namn och din roll. **Ta bort från min lista** lämnar en delad presentation.

### Kan jag meddela kollegor via e-post?
<!-- id: share-email -->

Kryssa i **Meddela personen via e-post** när du delar; de får ett kort meddelande med en länk, om e-post är konfigurerad på servern.

### Kan analytiker redigera delade presentationer?
<!-- id: analyst-share -->

Nej. En delning ger aldrig mer än personens egen roll, så analytiker kan bara vara läsare.

### Hur publicerar jag en mall för min organisation?
<!-- id: publish-template -->

Välj **Publicera som mall** i redigeraren, om du får publicera. Mallen är en ögonblicksbild: senare ändringar påverkar den inte, och inga resultat eller deltagare kopieras.

### Kan jag flytta en presentation till en annan Plenum-server?
<!-- id: move-presentation -->

Ja. Exportera den som YAML, JSON eller Markdown och importera den på den andra servern. Länkar till andra presentationer behålls och markeras som trasiga om målen saknas.

## Katalog och mallar
<!-- category: templates -->

### Vad är katalogen?
<!-- id: catalogue -->

Ett gemensamt bibliotek med frågor, bilder, quizset och mallar som du och dina kollegor återanvänder. Öppna **Katalog** i den övre navigeringen. Se [content catalogue](USAGE.md#content-catalogue).

### Hur infogar jag frågor från katalogen?
<!-- id: insert-from-catalogue -->

Välj **Från katalogen** i bildlistan i redigeraren, välj innehållet och infoga det. Versionen på presentationens språk används när den finns.

### Hur sparar jag en bild i katalogen?
<!-- id: save-to-catalogue -->

Använd **Spara i katalogen** under bilden i redigeraren och välj titel, taggar och vem som får se den.

### Vad är startinnehållet?
<!-- id: starter-content -->

En ny installation fyller katalogen en gång med färdigt innehåll: en frågebank med omkring 320 frågor på alla fem språken, svenska standardfrågor och de inbyggda exempelfrågorna.

### Granskas innehållet i katalogen?
<!-- id: catalogue-review -->

Varje post har numrerade versioner som går från utkast via granskning till godkänd, och granskare godkänner dem. En administratör kan tillåta att bara godkända poster infogas i presentationer.

### Kan katalogen välja slumpade frågor?
<!-- id: random-questions -->

Ja. **Slumpade frågor** i redigerarens inställningar drar frågor ur katalogen för varje tillfälle, ur ett quizset eller efter taggar och svårighetsgrad. En presentation i egen takt kan också blanda frågeordningen för varje deltagare.

### Hur hittar jag en mall?
<!-- id: find-template -->

**Mallar** på startsidan har en sökruta och filter för syfte, innehåll, längd, språk och målgrupp. Antalet träffar meddelas till skärmläsare. Se [finding a template](USAGE.md#finding-a-template).

### Vilka inbyggda mallar finns det?
<!-- id: builtin-templates -->

Dussintals, för möten, klassrum, workshoppar, retrospektiv, quiz, enkäter, utbildningar och evenemang, en per stiltema, och några på svenska, norska, danska och finska. Se [templates](USAGE.md#templates).

### Vem får publicera organisationens mallar?
<!-- id: who-publishes -->

Administratörer som standard. En administratör kan låta presentatörer publicera också. Administratörer kan också framhäva och avpublicera mallar.

### Kopierar en mall resultat eller deltagare?
<!-- id: template-contents -->

Nej. En mall innehåller bara bilder och inställningar. En ny presentation från den får en egen anslutningskod och inga resultat.

### Kan jag exportera innehåll från katalogen?
<!-- id: catalogue-export -->

Ja, som YAML eller JSON, och som dokument eller bilder under **Fler format**. **Importera** på katalogsidan läser in en sådan fil i en annan katalog.

## Bilder, video och ljud
<!-- category: media -->

### Vilka bildformat kan jag ladda upp?
<!-- id: image-formats -->

PNG, JPEG, GIF och WebP, upp till 5 MiB som standard.

### Vad är bildbiblioteket?
<!-- id: picture-library -->

Inbyggda ikoner, clipart, animationer, avatarer och emoji, alla ritade för Plenum och sökbara på fem språk. **Från biblioteket** finns bredvid **Ladda upp bild** överallt där en bild kan läggas in. Se [picture library](USAGE.md#picture-library).

### Behöver bilder alternativtext?
<!-- id: alt-text -->

Bilder som bär betydelse bör ha det. Alternativ i bildval och bildobjekt behöver alltid alternativtext; en bild på en bild som bara är dekoration kan markeras som **Dekorativ bild (ingen alternativtext)**.

### Spelas animationer i all evighet?
<!-- id: animations -->

Nej. En animation spelas i några sekunder och vilar sedan på sin stillbild. Den blinkar aldrig, och med reducerad rörelse visas den stilla.

### Kan jag lägga till en video?
<!-- id: video -->

Ja. Ladda upp en MP4- eller WebM-fil (upp till 50 MB som standard) med valfria WebVTT-undertexter, eller klistra in en adress från YouTube, Vimeo eller PeerTube om din administratör har aktiverat den tjänsten. Se [video on slides](USAGE.md#video-on-slides).

### Spelas en video upp på deltagarnas mobiler?
<!-- id: video-phones -->

Bara om du kryssar i **Erbjud även videon på mobilerna**. Även då laddas ingenting ner förrän deltagaren trycker på spela.

### Kan en presentation spela ljud?
<!-- id: sound -->

Ja. Bilder kan ha ett startljud och ett ljudspår, presentationen ett bakgrundsspår, och händelser som nedräkningen eller avslöjandet sina egna ljud, på storbilden, mobilerna eller båda. Se [sound](USAGE.md#sound).

### Vilka ljudfiler kan jag ladda upp?
<!-- id: audio-formats -->

MP3, M4A/AAC, Ogg (Opus eller Vorbis) och WAV, upp till 20 MB och 30 minuter som standard.

### Varför hörs inget ljud på storbilden?
<!-- id: no-sound -->

Webbläsare blockerar ljud tills någon klickar på sidan. Storbilden visar då **Den här presentationen har ljud**: klicka på **Slå på ljudet**. Kontrollera också att storbilden inte är tystad i konsolen.

### Kan deltagarna stänga av ljudet?
<!-- id: phone-sound -->

Ja. Mobilerna är tysta tills deltagaren trycker på **Slå på ljud**, och de kan tysta eller ändra volymen när som helst.

### Kan min organisation dela ljud?
<!-- id: org-sounds -->

Ja. Om du får publicera mallar lägger **Dela med min organisation** till en av dina uppladdningar i fliken **Organisationen** i ljudbiblioteket.

## Tillgänglighet
<!-- category: accessibility -->

### Är Plenum tillgängligt?
<!-- id: accessible -->

Plenum siktar på WCAG 2.1 AA. Varje vy testas med automatiska tillgänglighetskontroller i ljust och mörkt tema, och de kända begränsningarna är dokumenterade med lösningar.

### Kan allt göras med tangentbordet?
<!-- id: keyboard -->

Ja. Varje kontroll nås med tangentbordet, även att placera nålar, ordna saker, rutnätet i bildbiblioteket och hjälpen. Fokus syns alltid.

### Läser skärmläsare upp liveresultat?
<!-- id: screen-readers -->

Diagram har tabeller med samma siffror, ordmoln har en ordtabell, och förändringar som nya frågor, timer och antal svar meddelas artigt, inte varje sekund.

### Finns det ett läge med hög kontrast?
<!-- id: high-contrast -->

Ja. **Konto → Utseende** har ett tema med hög kontrast för appen, presentationer kan använda temat \`contrast\`, och projektorläget ger storbilden hög kontrast.

### Respekterar Plenum reducerad rörelse?
<!-- id: reduced-motion -->

Ja. Med reducerad rörelse inställd i operativsystemet visas animationer stilla, ord i ordmoln visas utan animation och pulsen under nedräkningens sista sekunder upphör.

### Finns det typsnitt för läsare med nedsatt syn eller dyslexi?
<!-- id: legible-fonts -->

Ja. Atkinson Hyperlegible är utformat för nedsatt syn och Lexend för läsbarhet; välj dem i fliken **Design** i redigeraren.

### Är en timer tillgänglig för alla?
<!-- id: timers -->

Korta tidsgränser kan utestänga personer som behöver mer tid. Använd en generös gräns, **+30 s**, eller *Visa bara klockan*. Skärmläsare hör tiden vid några tillfällen, inte varje sekund.

### Vad är inte helt tillgängligt ännu?
<!-- id: limitations -->

Frågor med nål på bild förutsätter att man ser bilden, PDF-rapporter är inte taggade, och ljud har transkriptioner men inga synkroniserade undertexter. Erbjud alternativ, till exempel flerval i stället för en nål.

### Bär färger ensamma information?
<!-- id: colour-alone -->

Nej. Mappfärger, etiketter, resultat och ändringar har alltid text, siffror eller symboler, och varje tema uppfyller kontrastkraven.

### Kan jag kontrollera kontrasten i mina varumärkesfärger?
<!-- id: brand-contrast -->

De inbyggda temana är testade, men Plenum kan inte kontrollera varje egen kombination. Varumärkesfärger ignoreras i projektorläget, och ikonfärger med för låg kontrast får en varning i bildväljaren.

### Hur rapporterar jag ett tillgänglighetsproblem?
<!-- id: report-a11y -->

Kontakta din organisations supportadress och ange vyn, enheten, webbläsaren och det hjälpmedel du använder.

## Språk
<!-- category: languages -->

### Vilka språk talar Plenum?
<!-- id: languages -->

Engelska, svenska, norska (bokmål), danska och finska, för gränssnittet, deltagarvyn och de genererade texterna.

### Vad är publikens språk?
<!-- id: audience-language -->

Varje presentation har ett eget språk för allt publiken ser: mobiler, storbilden, inbäddningar och rapporter. Det är oberoende av ditt eget gränssnittsspråk. Se [the audience language](USAGE.md#the-audience-language).

### Kan jag visa ett finskt tillfälle från ett svenskt gränssnitt?
<!-- id: mixed-languages -->

Ja. Ställ in presentationens språk till finska under **Inställningar → Språk**. Din konsol förblir på svenska medan publiken ser finska.

### Vilket språk får en ny presentation?
<!-- id: new-presentation-language -->

Ditt gränssnittsspråk. Ändra det under **Inställningar** innan du delar koden.

### Kan deltagarna välja sitt eget språk?
<!-- id: participant-language -->

Anslutningssidan startar på webbläsarens språk och har en språkmeny. Efter anslutningen visar mobilerna presentationens publikspråk.

### På vilket språk är exporterna?
<!-- id: export-language -->

Rapporter som PDF, PowerPoint och Word använder publikens språk. CSV, Excel och JSON behåller engelska bladnamn och kolumnrubriker så att skript kan läsa dem.

### Är hjälpen och de vanliga frågorna översatta?
<!-- id: help-languages -->

Hjälpen, guiden Kom igång och de här frågorna finns på alla fem språken. Användarhandboken och listan över ändringar är på engelska, och hjälpen talar om det.

### Är frågebanken översatt?
<!-- id: bank-languages -->

Frågebanken i katalogen har varje fråga på alla fem språken, skriven för varje språk, och versionerna är länkade.

### Hur fungerar sammanslagning av ord på andra språk?
<!-- id: merge-languages -->

**Slå ihop liknande ord** tar bort vanliga pluraländelser på presentationens språk, till exempel svenska *-ar*, *-or* och *-er* eller finska *-t*, och ignorerar accenter och skiftläge.

### Kan jag skriva egna översättningar av en presentation?
<!-- id: translate-presentation -->

En presentation har ett publikspråk. För flera språk gör du en kopia per språk, eller använder språkversionerna av katalogens frågor.

## Integrationer
<!-- category: integrations -->

### Kan jag använda Plenum med PowerPoint?
<!-- id: powerpoint -->

Ja. Kör PowerPoint och storbilden sida vid sida, eller använd Plenums tillägg som visar den levande storbilden på en bild och kan byta Plenum-bild i takt med dina PowerPoint-bilder. Din administratör installerar tillägget.

### Kan jag använda Plenum med Google Presentationer?
<!-- id: google-slides -->

Ja. Tillägget för Google Presentationer infogar QR-koden för anslutning och öppnar presentatören. **Importera fil → Google Presentationer** gör om en presentation till en Plenum-presentation.

### Kan jag använda Plenum i Teams eller Zoom?
<!-- id: teams-zoom -->

Ja. Dela storbildsfönstret i mötet, eller använd Teams-mötesappen eller Zoom-appen så att deltagarna svarar inne i mötet. **Använd i…** i konsolen har instruktioner för var och en.

### Vad är en inbäddningslänk?
<!-- id: embed-link -->

En skrivskyddad storbild för en intranätsida, en lärplattform eller en mötesapp. Den kan inte byta bild eller moderera, och den visar ingenting som storbilden inte visar. Den går ut efter 30 dagar som standard och kan återkallas.

### Kan jag använda Plenum i Moodle eller Canvas?
<!-- id: lms -->

Ja, om din administratör har anslutit lärplattformen med LTI 1.3. Du lägger till Plenum som en aktivitet, eleverna ansluter utan kod, och quizpoäng kan skickas till betygsboken. Se [from a course in an LMS](USAGE.md#from-a-course-in-moodle-canvas-or-another-lms).

### När skickas betyg till lärplattformen?
<!-- id: lms-grades -->

När du stoppar tillfället. **Resultat → Betyg i lärplattformen** visar varje elevs status, och **Skicka betyg till LMS** skickar dem igen när du har bedömt fritextsvar.

### Kan jag importera från Kahoot eller Mentimeter?
<!-- id: kahoot-mentimeter -->

Ja. Kahoots kalkylbladsmall för quiz importeras som quizfrågor. En resultatexport från Mentimeter importerar frågornas titlar, typer och alternativ så gott det går; quizfrågor blir flervalsfrågor.

### Finns det ett API?
<!-- id: api -->

Ja, Plenum har ett dokumenterat HTTP-API för presentationer, livestyrning och resultat. Skript loggar in med ett Plenum-konto och kan till exempel importera en presentation från YAML, starta den och exportera resultaten.

### Vilka integrationer har min organisation?
<!-- id: which-integrations -->

**Använd i…** i konsolen och redigeraren visar en flik för PowerPoint, Google Presentationer, Teams och Zoom, och talar om när din administratör har stängt av någon av dem.

### Varför visar tillägget "länken har gått ut"?
<!-- id: addin-expired -->

Inbäddningslänken har gått ut eller återkallats. Skapa en ny i **Använd i…** och klistra in den i tilläggets inställningar.

### Kan PowerPoint-tillägget byta Plenum-bilder?
<!-- id: addin-remote -->

Ja, om du klistrar in länken till din mobilfjärrkontroll i tillägget och kopplar PowerPoint-bilder till Plenum-bilder. Fjärrlänken stannar på din dator, aldrig i filen.

## Administration
<!-- category: administration -->

### Hur lägger jag till användare?
<!-- id: add-users -->

Skapa kontot under **Admin → Användare**, eller kryssa i att en inbjudan ska skickas via e-post så att personen väljer sitt eget lösenord. Enkel inloggning och SCIM kan skapa konton automatiskt.

### Hur gör jag någon till administratör?
<!-- id: make-admin -->

Ändra rollen under **Admin → Användare**. Den sista administratören kan inte tas bort eller degraderas.

### Vad är enheter och enhetsadministratörer?
<!-- id: units -->

Enheter bildar ett träd av skolor eller avdelningar. En enhetsadministratör hanterar användarna och grupperna i sin enhet och enheterna under den, och ser deras presentationer skrivskyddat. Se [units, groups and unit admins](USAGE.md#units-groups-and-unit-admins).

### Hur ändrar jag serverinställningar?
<!-- id: admin-settings -->

**Admin → Inställningar** visar hela konfigurationen med standardvärden och värden från filen. Ändra inställningar och välj **Spara ändringar**; vissa kräver omstart, och vissa kan bara anges i konfigurationsfilen. Se [server settings](USAGE.md#server-settings).

### Jag stängde ute alla med en inställning. Vad gör jag nu?
<!-- id: settings-lockout -->

Serverns operatör kör \`plenum settings reset\` på servern, med eller utan de nycklar som ska återställas. Plenum vägrar också ändringar som skulle göra att ingen administratör kan logga in.

### Var finns granskningsloggen?
<!-- id: audit-log -->

**Admin → Granskningslogg** listar inloggningar, användarändringar, presentationsändringar, exporter, raderingar, livestyrning och moderering. **Admin → Granskningsloggens integritet** kontrollerar att loggen inte har ändrats.

### Hur ser jag hur mycket Plenum används?
<!-- id: usage-dashboard -->

**Admin → Användning** visar tillfällen, deltagare och aktiva presentatörer per enhet och period, bara som totaler, med nedladdning som CSV och Excel.

### Kan raderade presentationer återställas?
<!-- id: trash -->

Ja, när papperskorgen är påslagen: raderade presentationer och konton ligger i **Admin → Papperskorg** ett antal dagar. Presentatörer kan återställa sina egna från sidan **Konto**.

### Vad är en rättslig spärr?
<!-- id: legal-hold -->

En spärr på en presentation eller ett konto så att ingenting den omfattar kan raderas, tömmas eller rensas förrän den hävs. Den sätts under **Admin → Rättsliga spärrar** med en anledning och en ärendereferens.

### Kan raderingar kräva en andra administratör?
<!-- id: four-eyes -->

Ja. Med fyraögonsgodkännande påslaget skickas radering av ett konto eller av resultat till en annan administratör under **Admin → Godkännanden**.

### Hur kontrollerar jag serverns hälsa?
<!-- id: health -->

**Admin → Översikt** visar version, databas, pågående tillfällen, minne och sandlådans status. \`/healthz\`, \`/readyz\` och \`/metrics\` betjänar övervakningssystem.

### Kan jag stänga av demokörningar?
<!-- id: demo-off -->

Ja. **Admin → Inställningar → Repetition och demo** stänger av demokörningar för organisationen; repetitioner finns kvar.

## Säkerhet och integritet
<!-- category: security -->

### Var lagras uppgifterna?
<!-- id: data-location -->

På din organisations egen Plenum-server och dess databas (SQLite, PostgreSQL eller MariaDB). Plenum skickar ingenting till externa tjänster om inte din administratör slår på e-post, enkel inloggning, en integration, AI eller videoinbäddningar.

### Använder Plenum kakor eller spårare?
<!-- id: cookies -->

Plenum använder en sessionskaka för inloggade personer och sparar en deltagarnyckel i webbläsaren. Det finns ingen reklam eller spårning, och typsnitten levereras av Plenum själv, inte av Google Fonts.

### Hur lagras lösenord?
<!-- id: password-storage -->

Som Argon2id-hashar, aldrig i läsbar form. Felaktiga lösenord begränsas i takt och upprepade misslyckanden låser kontot en stund.

### Är anslutningen krypterad?
<!-- id: encryption -->

Plenum ska alltid levereras över HTTPS, antingen av Plenum självt eller av en omvänd proxy framför. Din administratör konfigurerar det.

### Kan presentatören se vem som svarade vad?
<!-- id: presenter-sees-identity -->

Nej. Resultat, exporter och analyser visar aldrig vem som svarade, om du inte ber om ett namn eller en e-postadress i ett formulärfält. Smeknamn visas bara där deltagarna valt att ange ett, till exempel på en topplista eller vid en fråga.

### Är frågorna anonyma?
<!-- id: qa-anonymous -->

Ja, om inte deltagaren har angett ett smeknamn och väljer att visa det.

### Kan en deltagare rösta två gånger?
<!-- id: vote-twice -->

Inte från samma webbläsare: svaren är knutna till en signerad nyckel och ett nytt svar ersätter det gamla. Den som är envis kan använda flera enheter, så använd provläget för bindande omröstningar.

### Hur hanteras stötande ord?
<!-- id: profanity -->

Ett filter maskerar stötande ord som standard; det kan i stället blockera sådana svar eller stängas av per presentation. Förhandsmoderering håller svar borta från storbilden tills de godkänts.

### Vem kan se mina presentationer?
<!-- id: who-sees-presentations -->

Du, de personer och grupper du delar dem med, och administratörer. Enhetsadministratörer ser sina enheters presentationer skrivskyddat, och analytiker kan läsa alla resultat.

### Är länken till mobilfjärrkontrollen säker?
<!-- id: remote-safety -->

Den agerar som du för en presentation, går ut efter 12 timmar och slutar fungera om dina rättigheter ändras. **Återkalla alla fjärrlänkar** ogiltigförklarar alla länkar på en gång. Den hemliga delen hamnar aldrig i serverloggarna.

### Är det säkert att öppna själva hjälpen?
<!-- id: help-safety -->

Ja. Hjälpen visar dokumentationen som följer med din Plenum-version, återgiven som vanlig text och länkar; den kör aldrig kod från dokumenten och öppnar externa länkar i en ny flik.

### Vad loggar Plenum om deltagarna?
<!-- id: participant-logs -->

Granskningsloggen registrerar presentatörers och administratörers åtgärder. Den registrerar inte vad deltagarna svarar, och deltagarnycklar hålls utanför loggarna.

## Felsökning
<!-- category: troubleshooting -->

### Deltagarna får "inget tillfälle med den koden". Varför?
<!-- id: wrong-code -->

Kontrollera koden på storbilden: när en kod byts släpper den gamla inte längre in nya personer, och arkiverade eller raderade presentationer går inte att ansluta till. I en presentation med bara QR-kod fungerar koden aldrig: deltagarna måste skanna QR-koden. Innan du startar ser de som ansluter "Väntar på presentatören".

### Storbilden uppdateras inte. Vad kan jag göra?
<!-- id: screen-not-updating -->

Ladda om storbildsfönstret. Om det fortsätter kan nätverket eller en proxy blockera liveuppdateringar; fråga din administratör, som kan kontrollera inställningarna för den omvända proxyn.

### En deltagare säger att svaret inte skickades. Varför?
<!-- id: answer-not-sent -->

Svar avvisas när du har gått vidare, stängt röstningen eller stoppat, eller när quiztiden har tagit slut. Mobilen visar då ett kort meddelande. Svar som getts offline skickas automatiskt när mobilen är online igen.

### Inloggningen fungerar men jag hamnar på inloggningssidan igen. Varför?
<!-- id: login-loop -->

Webbläsaren släppte sessionskakan, oftast för att Plenum öppnas över vanlig \`http://\` medan det förväntar sig HTTPS. Använd HTTPS-adressen.

### QR-läsaren på anslutningssidan startar inte. Varför?
<!-- id: camera-blocked -->

Kameran kräver en säker anslutning och tillstånd. Tillåt kameraåtkomst i webbläsaren, eller skriv koden i stället.

### Det går inte att kopiera anslutningslänken. Vad kan jag göra?
<!-- id: clipboard-blocked -->

Vissa webbläsare blockerar urklipp, till exempel på en vanlig \`http://\`-adress. Plenum visar då texten markerad i ett fält: tryck \`Ctrl+C\` (\`Cmd+C\` på Mac).

### Varför kan jag inte ladda upp min video?
<!-- id: video-upload-fails -->

Videor måste vara MP4 eller WebM och högst 50 MB om inte din administratör har ändrat gränsen. Plenum konverterar inte videor, så använd MP4 med H.264/AAC.

### Varför ser jag inte AI-knapparna?
<!-- id: no-ai-buttons -->

AI-assistenten är avstängd om inte din administratör ansluter en AI-modell, och den döljs för presentationer som har undantagits.

### Varför kan jag inte presentera en presentation som delats med mig?
<!-- id: cannot-present -->

Du är troligen läsare. Be ägaren om rollen redaktör.

### Redigeraren säger att en annan person ändrade samma bild. Vad gör jag?
<!-- id: edit-conflict -->

Välj **Behåll min** eller **Ta deras** för varje bild i dialogen. Valet är ett steg i ångrahistoriken, så du kan ångra det.

### En länk till en annan presentation är markerad som trasig. Varför?
<!-- id: broken-link -->

Målet har raderats, arkiverats eller delas inte längre med dig, eller så har den länkade bilden tagits bort. Välj ett annat mål eller ta bort länken.

### Varför öppnas inte ett schemalagt tillfälle?
<!-- id: schedule-missed -->

En presentation i papperskorgen eller arkiverad öppnas inte, och en start som missades medan servern låg nere registreras som missad om inte schemat är inställt på att öppna sent. Kontrollera schemats lista över starter.

### Var får jag mer hjälp?
<!-- id: more-help -->

Läs [användarhandboken](USAGE.md), eller kontakta din organisations Plenum-administratör eller supportadress.
`;export{e as default};