var e=`# Frequently asked questions

Short answers about using and running Plenum. The [usage guide](USAGE.md) has the details, and the [tutorial](TUTORIAL.md) walks you through a first presentation. This file is also shown in the app under **Help → FAQ**, in English, Swedish, Norwegian, Danish and Finnish (the translations are in [\`faq/\`](faq)); each entry keeps the same id in every language.

## Getting started
<!-- category: getting-started -->

### What is Plenum?
<!-- id: what-is-plenum -->

Plenum is a tool for live polls, word clouds, quizzes, scales, rankings, surveys and anonymous Q&A. You build a presentation, show it on a big screen, and the audience answers from their own phones or computers.

### Do participants need an app or an account?
<!-- id: participants-need-app -->

No. Participants join in any browser with a code or by scanning a QR code. They only sign in when you turn on exam mode or run the presentation from a learning platform.

### How do I make my first presentation?
<!-- id: first-presentation -->

On the dashboard choose **New presentation**. You get a multiple-choice question that is ready to edit: type the question, change the options and click **Present**. The [tutorial](TUTORIAL.md) goes through every step.

### What are the views of Plenum?
<!-- id: three-views -->

The **editor** where you build slides, the **presenter console** on your laptop with all controls, the **big screen** for the projector or the shared screen, and the **participant view** on phones. See [the three views](USAGE.md#the-three-views).

### What is the welcome tour?
<!-- id: welcome-tour -->

The first time you sign in, the dashboard shows a short guided tour of the main parts of Plenum. You can start it again under **Account → Welcome tour → Show the welcome tour again**.

### Where do I find help inside Plenum?
<!-- id: where-is-help -->

Press \`?\` on any page of the app, or choose **Help** in the header or in the menu behind your initials. The help has the keyboard shortcuts, the tutorial, the usage guide, these questions and the list of changes. In the presenter console \`?\` opens it too, with the console's shortcuts first.

### Which browsers does Plenum support?
<!-- id: browsers -->

Plenum is a web application for current browsers on phones, tablets and computers. Participants need nothing but a browser; the presenter console and the big screen run in the browser of your computer.

### Can I try a presentation before the audience arrives?
<!-- id: try-before -->

Yes. **Rehearse** on the dashboard card or in the editor starts a private copy with a simulated audience that joins and answers. Nothing from a rehearsal is kept. See [rehearsal and demo mode](USAGE.md#rehearsal-and-demo-mode).

### Does Plenum work without an internet connection?
<!-- id: offline-network -->

Plenum runs on your organisation's own server, so it works on a local network as long as phones and the presenter can reach that server. Phones keep answers they could not send and send them when the connection returns.

### What is the difference between a presentation and a session?
<!-- id: presentation-vs-session -->

A presentation is the deck of slides. A session is one run of it with an audience. Every run keeps its own answers, so you can present the same deck many times and compare the sessions.

### Can Plenum be installed as an app?
<!-- id: install-as-app -->

Participants can add Plenum to their home screen. After the first visit the phone keeps the participant page, so it still shows the last question when the connection drops. Presenter and admin pages are never served from this offline copy.

### Is there a guide for administrators?
<!-- id: admin-guide -->

Yes. The installation guide, the configuration reference and the security documentation come with Plenum. Your administrator finds them in the \`docs\` folder of the release; the [usage guide](USAGE.md#administration) describes the administration pages.

## Accounts and sign-in
<!-- category: accounts -->

### Who can sign in to Plenum?
<!-- id: who-signs-in -->

People with an account: presenters, analysts and administrators. Administrators create accounts or invite people by e-mail, and accounts can also come from single sign-on or a learning platform. Participants do not need accounts.

### What roles are there?
<!-- id: roles -->

**Presenter** creates, edits and presents their own presentations. **Analyst** reads and exports the results of all presentations but cannot edit or present. **Admin** can do everything. See [roles](USAGE.md#roles).

### How do I change my password?
<!-- id: change-password -->

Open **Account** (the button with your initials) and use **Change password**. A password must have at least 12 characters (your administrator may require more) and must not be a common password.

### I forgot my password. What do I do?
<!-- id: forgot-password -->

When e-mail is set up, the login page has **Forgot password?**. You get a link that works once within 30 minutes. Otherwise ask an administrator to reset your password.

### My account is locked. Why?
<!-- id: account-locked -->

After five wrong passwords in a row the account is locked for 15 minutes. Wait, or ask an administrator. Failed attempts are shown to you the next time you sign in.

### How do I turn on two-step verification?
<!-- id: enable-mfa -->

Under **Account → Two-step verification** choose **Set up two-step verification**, scan the QR code with an authenticator app and enter the six-digit code. Some roles must enable it at their next sign-in if the administrator requires it.

### I lost my authenticator phone. How do I get in?
<!-- id: lost-mfa -->

Ask an administrator to reset your two-step verification under **Admin → Users**. You then set it up again at your next sign-in.

### Can I sign in with my organisation's account?
<!-- id: single-sign-on -->

Yes, if your administrator has set up single sign-on with OpenID Connect (for example Microsoft Entra ID, Google Workspace, Keycloak or Okta) or SAML 2.0. The login page then shows a sign-in button for it.

### What is the notice I see after signing in?
<!-- id: signin-notice -->

It shows when and from where you signed in last time, and how many failed attempts there were since. If that was not you, change your password. See [last sign-in](USAGE.md#last-sign-in-and-recent-sign-ins).

### Where can I see my recent sign-ins?
<!-- id: recent-signins -->

Under **Account → Recent sign-ins**: your last ten sign-ins with time, IP address, browser and system, and how you signed in.

### How long do I stay signed in?
<!-- id: session-length -->

A sign-in lasts 12 hours by default; your administrator can change it. Signing out ends it at once, and resetting your password with a link signs you out everywhere.

### How do I change the language or look of Plenum for myself?
<!-- id: personal-appearance -->

The language menu in the header switches the interface language. **Account → Appearance** chooses light, dark, high contrast or another theme for the app; it follows you to every computer.

### Can I download the data Plenum keeps about me?
<!-- id: my-data -->

Yes. **Account → Your data** downloads a ZIP file with your profile, presentations, sharing, folders, images and the audit entries about you.

## Creating presentations
<!-- category: creating -->

### How do I add a slide?
<!-- id: add-slide -->

In the editor choose **Add slide** and pick a type. The slide list on the left shows every slide; drag it or use the move buttons to change the order.

### Do I need to save?
<!-- id: saving -->

No. The editor saves every change automatically and shows **All changes saved** when it is done.

### Can I undo a change?
<!-- id: undo -->

Yes. \`Ctrl+Z\` (\`Cmd+Z\` on a Mac) undoes and \`Ctrl+Shift+Z\` or \`Ctrl+Y\` redoes, also with the buttons next to the save status. The last 100 steps are kept while the editor is open. See [undo and redo](USAGE.md#undo-and-redo-in-the-editor).

### What do the previews in the editor show?
<!-- id: previews -->

The editor shows live previews of the big screen and the phone side by side, so you see what the audience will see while you edit.

### Can I hide a slide without deleting it?
<!-- id: hide-slide -->

Tick **Hide this slide**. Hidden slides stay in the deck but **Next** and **Previous** skip them; you can still show one on purpose from the presenter console's slide list.

### How do I add speaker notes?
<!-- id: speaker-notes -->

Each slide has a **Speaker notes** field in the editor. The notes appear in the presenter console and on the phone remote, never on the big screen or on phones.

### Can I start from a template?
<!-- id: start-from-template -->

Yes. **Templates** on the dashboard lists the built-in templates and your organisation's templates, with search and filters. **Use** creates your own copy.

### Can I import questions from a spreadsheet?
<!-- id: import-spreadsheet -->

Yes. **Import file** reads CSV and Excel files with one row per slide, a Kahoot quiz spreadsheet and a Mentimeter results export. You see a preview first and nothing is saved until you confirm. See [importing questions](USAGE.md#importing-questions).

### Can I turn my PowerPoint slides into questions?
<!-- id: pptx-to-questions -->

Yes. **Slides → questions** on the dashboard reads a \`.pptx\` file or a text outline and proposes a question for each slide. You choose what to keep.

### Can I write a presentation as text?
<!-- id: markdown-presentation -->

Yes. Plenum Markdown is a readable text form of a whole presentation. Export it from the editor's settings and import it again with **Import file**. YAML and JSON work too.

### How do I organise many presentations?
<!-- id: folders-tags -->

Use folders and tags on the dashboard. Folders are personal and can have a colour; tags belong to the presentation. The search box finds titles, join codes and tags. See [folders and tags](USAGE.md#folders-and-tags-on-the-dashboard).

### How do I copy a presentation?
<!-- id: duplicate -->

Use **Duplicate** on the presentation card. The copy keeps the slides, settings, tags and folder but gets a new join code and no results.

### What happens when I delete a presentation?
<!-- id: delete-presentation -->

It is deleted together with its results. If your administrator has turned on the trash, it waits there for a while and you can restore it from your **Account** page.

### Can I change the theme and font?
<!-- id: theme-font -->

Yes. The editor's **Design** tab has 39 themes, 21 fonts, frames, layouts and brand colours. All themes are checked for WCAG 2.1 AA contrast. See [branding, themes and layouts](USAGE.md#branding-themes-and-layouts).

### Can I add my logo?
<!-- id: logo -->

Yes, in the **Design** tab: upload an image or pick one from the picture library. Your administrator can also set an organisation-wide logo.

### Can a presentation open by itself at a set time?
<!-- id: schedule -->

Yes. **Schedule** in the editor or on the dashboard card opens the presentation at a date and time, once or repeatedly, with an optional answering window. See [scheduled sessions](USAGE.md#scheduled-and-recurring-sessions).

## Slide types
<!-- category: slide-types -->

### Which question types are there?
<!-- id: question-types -->

Multiple choice, image choice, word cloud, open text, scale, ranking, 100 points, number guess, slider with target, two-axis positioning, quadrant brainstorming, prediction, before/after, best–worst, pairwise comparison, pin on image, form, yes/no, NPS, fill in the blanks, categorise, puzzles, quiz, leaderboard, Q&A and content slides. See [question types](USAGE.md#question-types).

### How many options can a multiple-choice question have?
<!-- id: mc-options -->

From 1 to 30 options, optionally with pictures. Turn on multi-select to let people pick several, and limit how many with *max choices*.

### How does the word cloud count words?
<!-- id: word-cloud-count -->

Words are normalised: case is lowered, punctuation trimmed and invisible characters removed, so "Fika!" and "fika" count as one word. Repeated words grow bigger. **Merge similar words** also joins plurals and small typos.

### How many words can each participant send to a word cloud?
<!-- id: word-cloud-entries -->

From 1 to 10 entries per person (3 by default), each up to 50 characters (25 by default).

### What is the difference between a scale and a slider?
<!-- id: scale-vs-slider -->

A **scale** rates one or more statements on a range such as 1–5. A **slider with target** asks for one value on a labelled range and can hide a correct value that you reveal later, with a tolerance.

### What is a content slide?
<!-- id: content-slide -->

A slide without a question: a heading, text, a picture and optionally a data chart. Use it for information, a break or an agenda between questions.

### Can I show my own chart?
<!-- id: data-charts -->

Yes. Content slides can carry a data chart you type in: columns, bars, donut, line, funnel, gauge, waterfall, radar, stacked bars or a table. See [charts on content slides](USAGE.md#charts-on-content-slides).

### What are the start, break and end screens?
<!-- id: frame-screens -->

Slide types that frame a session: a welcome with the join code and an agenda, a break with a countdown, and an end screen with thanks and a feedback link. \`W\`, \`B\` and \`E\` show them over any slide while presenting. See [start, pause and end screens](USAGE.md#start-pause-and-end-screens).

### What is a form slide?
<!-- id: form-slide -->

A slide with 1–30 fields: short or long text, number, e-mail, choices, a yes/no box, a date or a rating. E-mail answers appear only in the export.

### What is two-axis positioning?
<!-- id: positioning -->

Participants place items on a board with two axes, such as effort and impact. The big screen shows the average position of each item and the spread. See [exercises and positioning](USAGE.md#exercises-and-positioning).

### Which puzzles are there?
<!-- id: puzzles -->

Crossword, word search, sudoku, jigsaw, nonogram and bingo. They fill in on the big screen as the audience solves them. See [puzzles](USAGE.md#puzzles).

### How does Net Promoter Score work?
<!-- id: nps -->

Participants pick 0–10. The score is the share of promoters (9–10) minus the share of detractors (0–6), from −100 to +100, and the big screen shows the split and a histogram.

### Can participants rank items?
<!-- id: ranking -->

Yes. A ranking slide orders 2–20 items, and results are sorted by score with the average position. Best–worst and pairwise comparison are other ways to prioritise.

### Can the options be shuffled for each participant?
<!-- id: shuffle -->

Yes. **Shuffle options for each participant** works on multiple choice, image choice and choice quizzes. Each person gets their own fixed order, the big screen keeps the editor's order, and results are unaffected.

### Can I ask how sure people are?
<!-- id: confidence -->

Yes. Multiple choice, image choice, yes/no and choice quizzes can ask participants how sure they are together with their answer.

### Can a slide have a countdown?
<!-- id: countdown -->

Yes, any slide except a quiz question: 10 seconds to 30 minutes. At zero it can close answers or just show the clock. See [countdown](USAGE.md#countdown).

## Quizzes
<!-- category: quizzes -->

### How do I make a quiz?
<!-- id: make-quiz -->

Add a **Quiz** slide, mark the correct answer and set a time limit and points. Add a **Leaderboard** slide where you want to show the standings.

### Which kinds of quiz questions are there?
<!-- id: quiz-kinds -->

Multiple choice, true or false, type the answer, correct order, closest number, matching pairs, sort into groups, pin on the image and graded free text. See [quiz types](USAGE.md#quiz-types).

### How are quiz points calculated?
<!-- id: quiz-scoring -->

A correct answer earns between 100 % of the points (answered at once) and 50 % (at the deadline). Wrong answers earn nothing. Some kinds give partial credit, such as the share of items in the right order.

### How long can a quiz question run?
<!-- id: quiz-time -->

From 5 to 300 seconds; a graded free-text question up to 900 seconds. When time is up the answer is revealed automatically, or you reveal it earlier.

### Can participants change a quiz answer?
<!-- id: quiz-final -->

No. Quiz answers are final. Most other question types can be changed until you close voting.

### Can the correct answer leak before the reveal?
<!-- id: quiz-no-leak -->

No. The server holds back correct options, accepted answers, orders, pairs, groups, numbers and explanations until the reveal, so nothing on the phones or the big screen gives them away.

### Can I explain the answer?
<!-- id: quiz-explanation -->

Yes. Every quiz question can have an explanation of up to 1000 characters. It appears after the reveal on the big screen and phones, and in the exports.

### Are typos accepted in type-the-answer questions?
<!-- id: type-answer-typos -->

Case, accents, punctuation and extra spaces are always ignored. With **fuzzy** on, small typos count too: one wrong letter from four letters, two from eight.

### How do I grade free-text quiz answers?
<!-- id: grade-free-text -->

Answers that match an accepted answer are graded automatically. The rest wait in the presenter console's **Grading** tab, where you mark them correct, partly correct or incorrect, with an optional comment.

### Can people play in teams?
<!-- id: teams -->

Yes. Turn on **Play quizzes in teams** in the settings, with 2–12 teams. Participants pick a team or are assigned automatically, and the leaderboard shows team standings. See [team play](USAGE.md#team-play).

### What names appear on the leaderboard?
<!-- id: leaderboard-names -->

Nicknames if you let participants choose one; otherwise friendly pseudonyms such as "Brave Otter". Real names are never shown.

### Can I reuse quiz questions?
<!-- id: reuse-quiz -->

Yes. Save questions or whole quiz sets to the content catalogue, or insert ready-made quiz sets from it. The catalogue can also draw random questions from a set.

## Presenting
<!-- category: presenting -->

### How do I start presenting?
<!-- id: start-presenting -->

Click **Present**. The presenter console opens on your laptop and the big screen opens in another window or tab; put that one on the projector. Press **Start** when you are ready.

### What do participants see before I start?
<!-- id: before-start -->

They see "Waiting for the presenter" until you start. After you stop they see it again.

### Which keyboard shortcuts does the console have?
<!-- id: console-shortcuts -->

\`→\`, \`Space\` or \`PageDown\` next, \`←\` or \`PageUp\` previous, \`R\` results, \`L\` lock voting, \`H\` hide the join bar, \`T\` countdown, \`F\` full screen, \`Q\` Q&A, \`C\` projector mode, \`J\` join QR code, \`W\`, \`B\` and \`E\` start, break and end screens, \`+\`, \`-\` and \`0\` zoom, and \`?\` for the help. The **Keyboard shortcuts** tab of the help lists them all.

### Does a presentation clicker work?
<!-- id: clicker -->

Yes. Clickers that send PageUp and PageDown work out of the box.

### How do I hide the results until I am ready?
<!-- id: hide-results -->

Turn on *hide results* for the presentation, or toggle results per slide with \`R\` or the button. Participants and the big screen see nothing until you show them.

### How do I stop new answers?
<!-- id: lock-voting -->

Press \`L\` or **Close voting**. The results stay on screen while you discuss them, and \`L\` opens voting again.

### How do I ask the same question again?
<!-- id: reset-slide -->

**Reset** starts a new round of the current slide. Earlier answers are archived, not shown, and remain in the analytics.

### Can I add a question during the session?
<!-- id: follow-up -->

Yes. **Ask follow-up** inserts a multiple-choice or open question after the current slide and can open it at once. Participants keep their place. See [ask a follow-up](USAGE.md#ask-a-follow-up).

### Can I control the presentation from my phone?
<!-- id: phone-remote -->

Yes. **Phone remote** in the console shows a QR code; scan it and your phone gets big Previous and Next buttons, results, voting, timers, notes and Q&A moderation. The link is personal and valid for 12 hours. See [phone remote](USAGE.md#phone-remote).

### What is projector mode?
<!-- id: projector-mode -->

A high-contrast variant of the theme for washed-out projectors: a solid background, maximum text contrast and thicker chart lines. Press \`C\` or use the **Big screen** card. See [projector mode and zoom](USAGE.md#projector-mode-and-zoom).

### The text is too small for the back row. What can I do?
<!-- id: zoom -->

Zoom the big screen from the console with \`+\`, \`-\` and \`0\` (50 to 300 %), or zoom only one screen from its own window.

### Can I show one answer large?
<!-- id: show-answer-large -->

Yes. Click an open-text answer or a Q&A question in the console's list, or on the big screen, to show it large on every big screen. \`Esc\` closes it.

### How do I show the join QR code again during the session?
<!-- id: show-qr -->

Press \`J\` or **Show QR**: a full-screen QR code covers the big screen until you press it again. Click any join QR code you see as presenter to enlarge it in that window only.

### Can I move to another presentation during a session?
<!-- id: links-between -->

Yes. Slides can have links to other presentations, and a presentation can name the next one. The big screen and the phones follow you, and each presentation keeps its own results. See [links between presentations](USAGE.md#links-between-presentations).

### How do I end the session?
<!-- id: end-session -->

Press **Stop**. Participants see "Waiting for the presenter", and the results stay available on the results page. Showing an end screen first is a friendly way to close.

### How do I run the same presentation again from empty results?
<!-- id: new-session -->

Use **New session** on the dashboard card or in the console. The earlier answers stay stored as their own session.

## Audience and joining
<!-- category: audience -->

### How do participants join?
<!-- id: how-join -->

They scan the QR code on the big screen, or open your Plenum address and type the code. Spaces and dashes in the code do not matter, and letters are not case-sensitive.

### Can I choose my own join code?
<!-- id: custom-code -->

Yes. **Change code** in the console header or under **Settings → Joining** accepts 4–12 letters or digits, such as \`BIOLOGY7\`. The code must be free on the server and not offensive.

### Can I stop people from passing on the code?
<!-- id: qr-only -->

Yes. **Join only via QR code or link** replaces the code with a QR code and a link that carry a long random token. Typing a code then does not work. See [QR-only joining](USAGE.md#session-code-and-qr-only-joining).

### What if a phone's camera app does not read QR codes?
<!-- id: qr-in-app -->

On the join page tap **Join with QR code**: Plenum asks for the camera and reads the code itself. It needs a secure (HTTPS) connection.

### Are participants anonymous?
<!-- id: anonymous -->

Yes, by default. A random identifier in the browser keeps a reload from losing their vote and stops double voting. Nicknames are optional, and exam mode stores only a pseudonym.

### Can participants change their answer?
<!-- id: change-answer -->

Most answers can be changed until you close voting: choices, scales, rankings, points, numbers, sliders, matrices, pins and forms. Quiz answers are final.

### What happens on a bad Wi-Fi connection?
<!-- id: bad-wifi -->

The phone saves every answer first and sends it when it can, and the server counts a resent answer only once. The phone shows *Waiting for connection*, *Sent* or *Your answer is saved*.

### Can participants ask questions?
<!-- id: participants-ask -->

Yes, when Q&A is on. They can ask on any slide and upvote other people's questions. With moderation on, questions wait for your approval.

### Can participants send emoji reactions?
<!-- id: reactions -->

Yes, with **Settings → Emoji reactions** on. Tapping an emoji floats it up the big screen. You can choose your own set of up to 8 emoji, or turn reactions off on a slide. See [emoji reactions](USAGE.md#emoji-reactions).

### How many people can join?
<!-- id: how-many -->

Up to 10,000 per presentation by default; your administrator sets the limit. Large events can run on several servers together.

### Can participants make the text bigger?
<!-- id: participant-text-size -->

Yes. The **T** button at the top of the phone changes the text size from 80 to 200 %, independently of the browser's zoom.

### Can participants answer at their own pace?
<!-- id: self-paced -->

Yes. Set the presentation to audience pace: participants then answer all questions in their own time, for example a course evaluation. Skip logic can send them down different paths. See [self-paced surveys](USAGE.md#self-paced-surveys-audience-pace).

### Can only certain people take part?
<!-- id: exam-mode -->

Yes. Exam mode asks participants to sign in with the organisation's account and can limit them to e-mail domains or groups. Plenum keeps only a pseudonym. See [exam mode](USAGE.md#exam-mode-participant-sign-in).

### Can participants show progress through the presentation?
<!-- id: progress-meter -->

Yes. **Settings → Progress on participant screens** shows a progress meter on phones, in one of eight designs, for example "Question 3 of 8".

### Can participants download their own answers?
<!-- id: download-my-answers -->

Yes. **Download my answers** on the phone gives them their answers as JSON or as a document.

## Results and exports
<!-- category: results -->

### Where do I see the results?
<!-- id: where-results -->

Open **Results** on the presentation card or in the editor. The results page shows every slide's results and the full Q&A list.

### Which export formats are there?
<!-- id: export-formats -->

CSV, Excel, PDF, PowerPoint and Markdown, and under **More formats** also Word, RTF, SVG and JPG. See [export formats](USAGE.md#export-formats).

### Do exports show who answered what?
<!-- id: export-identities -->

No. Participants appear only as pseudonyms such as \`P-1a2b3c4d\` in CSV and Excel, and the documents contain no identities, e-mail answers or Q&A names.

### Why do Nordic letters look wrong in Excel?
<!-- id: csv-letters -->

They should not: the CSV export starts with a UTF-8 byte order mark so Excel shows å, ä, ö, æ and ø. If they still look wrong, use the Excel (XLSX) export.

### Why does the PDF show a question mark instead of emoji?
<!-- id: pdf-emoji -->

The PDF fonts have no emoji. PowerPoint and Markdown keep emoji; JPG shows them as boxes.

### How do I compare how different groups answered?
<!-- id: breakdown -->

Use **Break down by…** on the results page: split participants by a single-choice question and compare their answers to another question. Small groups are merged to protect anonymity. See [break down by](USAGE.md#break-down-by).

### What does "Show spread" do?
<!-- id: spread -->

It adds how much people agreed: box plots, quartiles and standard deviation for numbers and scales, and confidence intervals for choices. See [spread of the answers](USAGE.md#spread-of-the-answers).

### How do I share results with people who have no account?
<!-- id: share-results -->

**Share results** creates a read-only link to the approved aggregate results, live or as a frozen snapshot, with an expiry. You can revoke it at any time. See [sharing results](USAGE.md#sharing-results).

### How do I delete the results?
<!-- id: erase-results -->

**Erase results** permanently deletes all participant data of the presentation, including every session. A legal hold or an approval rule set by your administrator can stop or delay it.

### How long are results kept?
<!-- id: retention -->

Participant data is deleted automatically after the organisation's retention period, 180 days by default. **Data retention** on the results page can set another period for one presentation if your administrator allows it.

### Why do some identical answers show a count?
<!-- id: identical-answers -->

Open answers that several people wrote the same way are shown once with a ×N badge, most given first. Moderating such an answer approves or hides all of its copies.

### Can I download the presentation itself?
<!-- id: download-presentation -->

Yes. The editor's settings download it as YAML, JSON or Markdown, which can be imported again. **More formats** gives the slides as PDF, PowerPoint, Word, RTF, SVG or JPG.

### Can I see the results of an earlier session?
<!-- id: earlier-session-results -->

Yes. The **Session** list on the results page shows the current results or any earlier session; every chart and download then uses it.

## Reports and analytics
<!-- category: analytics -->

### What is the report builder?
<!-- id: report-builder -->

It puts together a report from the parts you choose: summary, results, breakdowns, quiz and leaderboard, Q&A, themes and insights, for one or several sessions, as PDF, PowerPoint, Excel, CSV or Markdown. See [report builder](USAGE.md#report-builder).

### Can I save a report?
<!-- id: save-report -->

Yes. **Save report** stores the choices on the presentation; a saved report is built from the current data every time someone downloads it.

### What is "Analytics over time"?
<!-- id: analytics-over-time -->

It compares the answers of the same presentation across sessions, rounds and cohorts, for example a course given every term, and shows trends. See [analytics over time](USAGE.md#analytics-over-time).

### What is a cohort?
<!-- id: cohort -->

A label you give sessions that belong together, such as "Evening group". Sessions with the same cohort are combined when you compare cohorts.

### What are session insights?
<!-- id: session-insights -->

For one session: the response rate and drop-off per question, the median time to answer, for quizzes how many got it right and how well each question separates strong from weak participants, a participation timeline and Q&A figures.

### Why do some figures show a dash?
<!-- id: small-groups -->

Figures for fewer participants than the minimum group size (5 by default) are hidden so that no one's answer can be worked out.

### Where do I find all sessions?
<!-- id: sessions-tab -->

The **Sessions** tab at the top lists every run of the presentations whose results you may see, with filters. Select sessions to open, download, report or compare them. See [sessions](USAGE.md#sessions).

### Can I download the results of several sessions at once?
<!-- id: download-sessions -->

Yes. In the **Sessions** tab select up to 20 sessions and choose **Download results** with a format; each session becomes its own file.

### Can AI summarise the answers?
<!-- id: ai-summary -->

If your administrator has connected an AI model, **Summarise answers** groups open answers into themes with quotes and **Suggest follow-up questions** proposes next questions. It is off by default. See [AI assistant](USAGE.md#ai-assistant-optional).

### What data does the AI assistant receive?
<!-- id: ai-data -->

The presentation title, question titles and the text of answers, with e-mail addresses, phone numbers and identity numbers masked. Never participant ids, nicknames, e-mail answers or hidden entries. You can opt a presentation out completely.

### What are themes in open answers?
<!-- id: open-text-themes -->

Plenum groups open-text answers by shared keywords, without any AI. Themes appear on the results page and in the console, never on the big screen or phones.

### Does a rehearsal count in the statistics?
<!-- id: rehearsal-stats -->

No. Nothing from a rehearsal or demo reaches results, exports, analytics, the usage dashboard or the learning platform's gradebook.

## Sharing and collaboration
<!-- category: sharing -->

### How do I share a presentation with a colleague?
<!-- id: share-colleague -->

Open **Share** on the presentation, type the colleague's name or address and choose a role: viewer, editor or co-owner. See [sharing with colleagues](USAGE.md#sharing-with-colleagues).

### What can each sharing role do?
<!-- id: share-roles -->

A **viewer** sees the presentation and its results and can export them. An **editor** can also edit and present. A **co-owner** can also share, erase results and delete the presentation.

### Can I share with a whole group?
<!-- id: share-group -->

Yes. Under **Groups with access** pick a group, for example "Maths teachers", and a role. Every member gets that role; the strongest grant applies when someone has several.

### Can several people edit at the same time?
<!-- id: co-editing -->

Yes. Changes to different slides are merged automatically. Only when two people change the same slide do you choose **Keep mine** or **Take theirs**. See [editing together](USAGE.md#editing-together).

### How do I see who else is editing?
<!-- id: who-is-here -->

The round initials next to the title show who has the presentation open, and a pencil badge marks the slide someone is working on.

### Can someone else moderate the Q&A?
<!-- id: q-and-a-moderators -->

Yes. Share the presentation with the role **Can moderate Q&A and see results**. Moderators work in the moderator view and cannot edit or present. See [moderating Q&A as a team](USAGE.md#moderating-qa-as-a-team).

### Can panelists see only their questions?
<!-- id: speaker-view -->

Yes. Assign questions to a speaker; the speaker view ("My questions") lists only the questions assigned to them.

### Where are the presentations others shared with me?
<!-- id: shared-with-me -->

Under **Shared with me** on the dashboard, with the owner's name and your role. **Remove from my list** leaves a shared presentation.

### Can I let colleagues know by e-mail?
<!-- id: share-email -->

Tick **Let them know by e-mail** when sharing; they get a short message with a link, if e-mail is set up on the server.

### Can analysts edit shared presentations?
<!-- id: analyst-share -->

No. A grant never gives more than the person's own role, so analysts can only be viewers.

### How do I publish a template for my organisation?
<!-- id: publish-template -->

In the editor choose **Publish as template**, if you may publish. The template is a snapshot: later edits do not change it, and no results or participants are copied.

### Can I take a presentation into another Plenum server?
<!-- id: move-presentation -->

Yes. Export it as YAML, JSON or Markdown and import it on the other server. Links to other presentations are kept and marked as broken if their targets are missing.

## Catalogue and templates
<!-- category: templates -->

### What is the content catalogue?
<!-- id: catalogue -->

A shared library of questions, slides, quiz sets and templates that you and your colleagues reuse. Open **Catalogue** in the top navigation. See [content catalogue](USAGE.md#content-catalogue).

### How do I insert questions from the catalogue?
<!-- id: insert-from-catalogue -->

In the editor choose **From catalogue** in the slide list, pick the items and insert them. The version in the presentation's language is used when there is one.

### How do I save a slide to the catalogue?
<!-- id: save-to-catalogue -->

Use **Save to catalogue** under the slide in the editor and choose a title, tags and who may see it.

### What is the starter content?
<!-- id: starter-content -->

A new installation fills the catalogue once with ready-made content: a question bank of about 320 questions in all five languages, Swedish standard questions and the built-in example questions.

### Are catalogue items reviewed?
<!-- id: catalogue-review -->

Every item has numbered versions that go from draft through review to approved, and reviewers approve them. An administrator can allow only approved items to be inserted into presentations.

### Can the catalogue pick random questions?
<!-- id: random-questions -->

Yes. **Random questions** in the editor's settings draws questions from the catalogue for every session, from a quiz set or by tags and difficulty. A self-paced presentation can also shuffle the question order for each participant.

### How do I find a template?
<!-- id: find-template -->

**Templates** on the dashboard has a search box and filters for purpose, content, length, language and audience. The number of matches is announced to screen readers. See [finding a template](USAGE.md#finding-a-template).

### Which built-in templates are there?
<!-- id: builtin-templates -->

Dozens, for meetings, classrooms, workshops, retrospectives, quizzes, surveys, trainings and events, one per style theme, and some in Swedish, Norwegian, Danish and Finnish. See [templates](USAGE.md#templates).

### Who may publish organisation templates?
<!-- id: who-publishes -->

Administrators by default. An administrator can let presenters publish too. Administrators can also feature and unpublish templates.

### Does a template copy results or participants?
<!-- id: template-contents -->

No. A template contains only slides and settings. A new presentation from it gets its own join code and no results.

### Can I export catalogue items?
<!-- id: catalogue-export -->

Yes, as YAML or JSON, and as documents or pictures under **More formats**. **Import** on the Catalogue page reads such a file into another catalogue.

## Pictures, video and sound
<!-- category: media -->

### Which picture formats can I upload?
<!-- id: image-formats -->

PNG, JPEG, GIF and WebP, up to 5 MiB by default.

### What is the picture library?
<!-- id: picture-library -->

Built-in icons, clipart, animations, avatars and emoji, all drawn for Plenum, searchable in five languages. **From library** sits next to **Upload image** wherever a picture goes. See [picture library](USAGE.md#picture-library).

### Do pictures need alt text?
<!-- id: alt-text -->

Pictures that carry meaning should have one. Image choice options and picture items always need alt text; a slide picture that only decorates can be marked **Decorative picture (no alt text)**.

### Do animations play forever?
<!-- id: animations -->

No. An animation plays for a few seconds and then rests on its still picture. It never flashes, and with reduced motion it is shown still.

### Can I add a video?
<!-- id: video -->

Yes. Upload an MP4 or WebM file (up to 50 MB by default) with optional WebVTT captions, or paste a YouTube, Vimeo or PeerTube address if your administrator has enabled that provider. See [video on slides](USAGE.md#video-on-slides).

### Does a video play on the participants' phones?
<!-- id: video-phones -->

Only if you tick **Also offer the video on phones**. Even then nothing downloads until the participant presses play.

### Can a presentation play sound?
<!-- id: sound -->

Yes. Slides can have an opening sound and a soundtrack, the presentation a background track, and live events such as the countdown or the reveal their own sounds, on the big screen, phones or both. See [sound](USAGE.md#sound).

### Which audio files can I upload?
<!-- id: audio-formats -->

MP3, M4A/AAC, Ogg (Opus or Vorbis) and WAV, up to 20 MB and 30 minutes by default.

### Why is there no sound on the big screen?
<!-- id: no-sound -->

Browsers block audio until someone clicks the page. The big screen then shows **This presentation has sound**: click **Enable sound**. Also check that the big screen is not muted in the console.

### Can participants turn the sound off?
<!-- id: phone-sound -->

Yes. Phones stay silent until the participant taps **Turn on sound**, and they can mute or change the volume at any time.

### Can my organisation share sounds?
<!-- id: org-sounds -->

Yes. If you may publish templates, **Share with my organisation** adds one of your uploads to the **Organisation** tab of the sound library.

## Accessibility
<!-- category: accessibility -->

### Is Plenum accessible?
<!-- id: accessible -->

Plenum aims at WCAG 2.1 AA. Every view is tested with automated accessibility checks in light and dark themes, and the known limitations are documented with workarounds.

### Can everything be done with the keyboard?
<!-- id: keyboard -->

Yes. Every control is reachable with the keyboard, including placing pins, ordering items, the picture library grid and the help. Focus is always visible.

### Do screen readers announce live results?
<!-- id: screen-readers -->

Charts have tables with the same figures, word clouds have a word table, and changes such as new questions, timers and results counts are announced politely, not every second.

### Is there a high-contrast mode?
<!-- id: high-contrast -->

Yes. **Account → Appearance** has a high-contrast theme for the app, presentations can use the \`contrast\` theme, and projector mode makes the big screen high contrast.

### Does Plenum respect reduced motion?
<!-- id: reduced-motion -->

Yes. With reduced motion set in the operating system, animations are shown still, words in clouds appear without animation and the last-seconds pulse of a countdown stops.

### Are there fonts for readers with low vision or dyslexia?
<!-- id: legible-fonts -->

Yes. Atkinson Hyperlegible is designed for low vision and Lexend for readability; choose them in the editor's **Design** tab.

### Is a timer accessible to everyone?
<!-- id: timers -->

Short time limits can exclude people who need more time. Use a generous limit, **+30 s**, or *Only show the clock*. Screen readers hear the time at a few points, not every second.

### What is not fully accessible yet?
<!-- id: limitations -->

Pin-on-image questions depend on seeing the picture, PDF reports are not tagged, and audio has transcripts but no synchronised captions. Offer alternatives, such as multiple choice instead of a pin.

### Do colours alone carry information?
<!-- id: colour-alone -->

No. Folder colours, labels, results and changes always come with text, numbers or symbols, and every theme meets the contrast requirements.

### Can I check the contrast of my brand colours?
<!-- id: brand-contrast -->

The built-in themes are tested, but Plenum cannot check every custom combination. Brand colours are ignored in projector mode, and icon colours with too little contrast get a warning in the picture picker.

### How do I report an accessibility problem?
<!-- id: report-a11y -->

Contact your organisation's support address, and mention the view, the device, the browser and the assistive technology you use.

## Languages
<!-- category: languages -->

### Which languages does Plenum speak?
<!-- id: languages -->

English, Swedish, Norwegian Bokmål, Danish and Finnish, for the interface, the participant view and the generated texts.

### What is the audience language?
<!-- id: audience-language -->

Each presentation has its own language for everything the audience sees: phones, the big screen, embeds and reports. It is independent of your own interface language. See [the audience language](USAGE.md#the-audience-language).

### Can I present a Finnish session from a Swedish interface?
<!-- id: mixed-languages -->

Yes. Set the presentation's language to Finnish under **Settings → Language**. Your console stays in Swedish while the audience sees Finnish.

### Which language does a new presentation get?
<!-- id: new-presentation-language -->

Your interface language. Change it under **Settings** before you share the code.

### Can participants pick their own language?
<!-- id: participant-language -->

The join page starts in the browser's language and has a language menu. After joining, phones show the presentation's audience language.

### In which language are exports?
<!-- id: export-language -->

Reports such as PDF, PowerPoint and Word use the audience language. CSV, Excel and JSON keep English sheet names and column headings so that scripts can read them.

### Are the help and the FAQ translated?
<!-- id: help-languages -->

The help, the tutorial and these questions are in all five languages. The usage guide and the list of changes are in English, and the help says so.

### Is the question bank translated?
<!-- id: bank-languages -->

The question bank in the catalogue has every question in all five languages, written for each language, and the versions are linked.

### How does word merging work in other languages?
<!-- id: merge-languages -->

**Merge similar words** removes common plural endings in the presentation's language, such as Swedish *-ar*, *-or* and *-er* or Finnish *-t*, and ignores accents and case.

### Can I write my own translations of a presentation?
<!-- id: translate-presentation -->

A presentation has one audience language. For several languages, make a copy per language, or use the language versions of catalogue questions.

## Integrations
<!-- category: integrations -->

### Can I use Plenum with PowerPoint?
<!-- id: powerpoint -->

Yes. Run PowerPoint and the big screen side by side, or use the Plenum add-in that shows the live big screen on a slide and can change Plenum slides with your PowerPoint slides. Your administrator installs the add-in.

### Can I use Plenum with Google Slides?
<!-- id: google-slides -->

Yes. The Google Slides add-on inserts the join QR code and opens the presenter. **Import file → Google Slides** turns a deck into a Plenum presentation.

### Can I use Plenum in Teams or Zoom?
<!-- id: teams-zoom -->

Yes. Share the big-screen window in the meeting, or use the Teams meeting app or the Zoom App so attendees answer inside the meeting. **Use in…** in the console has steps for each.

### What is an embed link?
<!-- id: embed-link -->

A read-only big screen for an intranet page, an LMS or a meeting app. It cannot change slides or moderate, and it shows nothing the big screen does not show. It expires after 30 days by default and can be revoked.

### Can I use Plenum in Moodle or Canvas?
<!-- id: lms -->

Yes, if your administrator has connected the learning platform with LTI 1.3. You add Plenum as an activity, students join without a code, and quiz scores can go to the gradebook. See [from a course in an LMS](USAGE.md#from-a-course-in-moodle-canvas-or-another-lms).

### When are grades sent to the learning platform?
<!-- id: lms-grades -->

When you stop the session. **Results → Grades in the learning platform** shows each learner's status, and **Send grades to LMS** sends them again after you grade free-text answers.

### Can I import from Kahoot or Mentimeter?
<!-- id: kahoot-mentimeter -->

Yes. Kahoot's quiz spreadsheet template imports as quiz questions. A Mentimeter results export imports the question titles, types and options on a best-effort basis; quiz questions become multiple choice.

### Is there an API?
<!-- id: api -->

Yes, Plenum has a documented HTTP API for presentations, live control and results. Scripts sign in with a Plenum account and can, for example, import a presentation from YAML, start it and export the results.

### Which integration does my organisation have?
<!-- id: which-integrations -->

**Use in…** in the console and the editor shows a tab for PowerPoint, Google Slides, Teams and Zoom, and says when your administrator has turned one off.

### Why does the add-in show "link expired"?
<!-- id: addin-expired -->

The embed link has expired or was revoked. Create a new one in **Use in…** and paste it into the add-in's settings.

### Can the PowerPoint add-in move Plenum slides?
<!-- id: addin-remote -->

Yes, if you paste your phone remote link into the add-in and map PowerPoint slides to Plenum slides. The remote link stays on your computer, never in the file.

## Administration
<!-- category: administration -->

### How do I add users?
<!-- id: add-users -->

Under **Admin → Users** create the account, or tick **Send an invitation e-mail** so the person chooses their own password. Single sign-on and SCIM can create accounts automatically.

### How do I make someone an administrator?
<!-- id: make-admin -->

Change the role under **Admin → Users**. The last administrator cannot be removed or demoted.

### What are units and unit admins?
<!-- id: units -->

Units form a tree of schools or departments. A unit admin manages the users and groups of their unit and those below it, and sees its presentations read-only. See [units, groups and unit admins](USAGE.md#units-groups-and-unit-admins).

### How do I change server settings?
<!-- id: admin-settings -->

**Admin → Settings** shows the whole configuration with defaults and file values. Change settings and **Save changes**; some need a restart, and some can only be set in the configuration file. See [server settings](USAGE.md#server-settings).

### I locked everyone out with a setting. What now?
<!-- id: settings-lockout -->

The server operator runs \`plenum settings reset\` on the server, with or without the keys to reset. Plenum also refuses changes that would leave no administrator able to sign in.

### Where is the audit log?
<!-- id: audit-log -->

**Admin → Audit** lists sign-ins, user changes, presentation changes, exports, erasures, live control and moderation. **Admin → Audit integrity** checks that the log was not changed.

### How do I see how much Plenum is used?
<!-- id: usage-dashboard -->

**Admin → Usage** shows sessions, participants and active presenters per unit and period, as totals only, with CSV and Excel downloads.

### Can deleted presentations be restored?
<!-- id: trash -->

Yes, when the trash is turned on: deleted presentations and accounts wait in **Admin → Trash** for a number of days. Presenters can restore their own from the **Account** page.

### What is a legal hold?
<!-- id: legal-hold -->

A hold on a presentation or an account so that nothing it covers can be deleted, erased or purged until it is released. It is set under **Admin → Legal holds** with a reason and a case reference.

### Can deletions need a second administrator?
<!-- id: four-eyes -->

Yes. With four-eyes approval on, deleting an account or erasing results is sent to another administrator under **Admin → Approvals**.

### How do I check the server's health?
<!-- id: health -->

**Admin → Overview** shows the version, database, live sessions, memory and sandbox status. \`/healthz\`, \`/readyz\` and \`/metrics\` serve monitoring systems.

### Can I turn off demo runs?
<!-- id: demo-off -->

Yes. **Admin → Settings → Rehearsal and demo** turns demo runs off for the organisation; rehearsals stay available.

## Security and privacy
<!-- category: security -->

### Where are the data stored?
<!-- id: data-location -->

On your organisation's own Plenum server and its database (SQLite, PostgreSQL or MariaDB). Plenum sends nothing to outside services unless your administrator turns on e-mail, single sign-on, an integration, AI or video embeds.

### Does Plenum use cookies or trackers?
<!-- id: cookies -->

Plenum uses a session cookie for signed-in people and keeps a participant token in the browser. It has no advertising or tracking, and its fonts are served by Plenum itself, not by Google Fonts.

### How are passwords stored?
<!-- id: password-storage -->

As Argon2id hashes, never in readable form. Wrong passwords are rate-limited and repeated failures lock the account for a while.

### Is the connection encrypted?
<!-- id: encryption -->

Plenum should always be served over HTTPS, either by Plenum itself or by a reverse proxy in front of it. Your administrator sets this up.

### Can the presenter see who answered what?
<!-- id: presenter-sees-identity -->

No. Results, exports and analytics never show who answered, unless you ask for a name or an e-mail address in a form field. Nicknames appear only where participants chose to give one, such as on a leaderboard or with a Q&A question.

### Are Q&A questions anonymous?
<!-- id: qa-anonymous -->

Yes, unless the participant has set a nickname and chooses to show it.

### Can a participant vote twice?
<!-- id: vote-twice -->

Not from the same browser: answers are tied to a signed token and a new answer replaces the old one. Someone determined could use several devices, so for binding votes use exam mode.

### How are offensive words handled?
<!-- id: profanity -->

A profanity filter masks offensive words by default; it can block such answers instead or be turned off per presentation. Pre-moderation keeps answers off the big screen until approved.

### Who can see my presentations?
<!-- id: who-sees-presentations -->

You, the people and groups you share them with, and administrators. Unit admins see the presentations of their units read-only, and analysts can read all results.

### Is the phone remote link safe?
<!-- id: remote-safety -->

It acts as you for one presentation, expires after 12 hours, and stops working if your rights change. **Revoke all remote links** invalidates every link at once. The secret part never reaches server logs.

### Is the help itself safe to open?
<!-- id: help-safety -->

Yes. The help shows the documentation that comes with your Plenum version, rendered as plain text and links; it never runs code from the documents and opens outside links in a new tab.

### What does Plenum log about participants?
<!-- id: participant-logs -->

The audit log records presenters' and administrators' actions. It does not record what participants answer, and participant tokens are kept out of the logs.

## Troubleshooting
<!-- category: troubleshooting -->

### Participants get "no session with that code". Why?
<!-- id: wrong-code -->

Check the code on the big screen: when a code is changed, the old one stops letting new people in, and archived or deleted presentations cannot be joined. In a QR-only presentation the code never works: participants must scan the QR code. Before you start, people who join see "Waiting for the presenter".

### The big screen does not update. What can I do?
<!-- id: screen-not-updating -->

Reload the big-screen window. If it keeps happening, the network or a proxy may block live updates; ask your administrator, who can check the reverse proxy settings.

### A participant says their answer was not sent. Why?
<!-- id: answer-not-sent -->

Answers are refused after you move on, close voting or stop, or when the quiz time runs out. The phone then shows a short message. Answers given offline are sent automatically when the phone is back online.

### Signing in works but I end up on the login page again. Why?
<!-- id: login-loop -->

The browser dropped the session cookie, usually because Plenum is opened over plain \`http://\` while it expects HTTPS. Use the HTTPS address.

### The QR scanner on the join page does not start. Why?
<!-- id: camera-blocked -->

The camera needs a secure connection and permission. Allow camera access in the browser, or type the code instead.

### Copying the join link does not work. What can I do?
<!-- id: clipboard-blocked -->

Some browsers block the clipboard, for example on a plain \`http://\` address. Plenum then shows the text selected in a field: press \`Ctrl+C\` (\`Cmd+C\` on a Mac).

### Why can't I upload my video?
<!-- id: video-upload-fails -->

Videos must be MP4 or WebM and at most 50 MB unless your administrator changed the limit. Plenum does not convert videos, so use H.264/AAC MP4.

### Why don't I see the AI buttons?
<!-- id: no-ai-buttons -->

The AI assistant is off unless your administrator connects an AI model, and it is hidden for presentations that opted out.

### Why can't I present a presentation that was shared with me?
<!-- id: cannot-present -->

You are probably a viewer. Ask the owner for the editor role.

### The editor says another person changed the same slide. What do I do?
<!-- id: edit-conflict -->

Choose **Keep mine** or **Take theirs** for each slide in the dialog. The choice is one step in the undo history, so you can undo it.

### A link to another presentation is marked broken. Why?
<!-- id: broken-link -->

The target was deleted, archived or is no longer shared with you, or the linked slide was removed. Choose another target or remove the link.

### Why does a scheduled session not open?
<!-- id: schedule-missed -->

A presentation in the trash or archived does not open, and a start missed while the server was down is recorded as missed unless the schedule is set to open late. Check the schedule's list of starts.

### Where do I get more help?
<!-- id: more-help -->

Read the [usage guide](USAGE.md), or contact your organisation's Plenum administrator or support address.
`;export{e as default};