# Cave LMS

CAVELMS is the product's public name ("Learn AI • Build Skills • Create Impact", powered by The Cave Consult). "Cave LMS" is the repo's working name. The Cave Consult's past in-person programmes are not Courses, and the site calls them "programmes".

A website where anyone can register, join self-paced online courses made of lessons, sit an exam and earn a certificate, and browse a gallery of videos, ebooks, pictures and promotional material. Paying Learners also put dashboards they made with an AI chatbot online in the Lab, and keep their data up to date.

The site is written in Malay and English. Each term gives the Malay word the site uses for it; product names stay in English, and Coach Adam may override any of them.

## Language

**Visitor**:
A person who has not logged in.
_Malay_: Pelawat
_Avoid_: Guest, anonymous user

**Account holder**:
A person with an account on the site. Anyone can become one. Their name is their real name, printed on their Certificates; their Username stands for them in links. The one account serves CAVELMS, CaveText and the Teachers Portal; what it is called and what it shows depends on whether its holder is a Learner, a Teacher or both.
_Malay_: Pemegang akaun
_Avoid_: User, member

**Learner**:
An Account holder using the learning side of CAVELMS: Courses, the Gallery, the Lab and CaveText. Every Account holder is one unless they only ever use the Teachers Portal.
_Malay_: Pelajar
_Avoid_: User, member, student

**Username**:
The name an Account holder picks to stand for them in links, such as their folder and their Deployments, so their real name stays private. Unique; picked when registering, and can be changed later, when their old links lead to the new one.
_Malay_: Nama pengguna
_Avoid_: Handle, slug, display name

**Profile picture**:
An Account holder's own picture, shown beside their name in the header and in Chats; without one, a circle with their initials shows. Stored as a 256px square JPEG; it does not count against the Storage allowance.
_Malay_: Gambar profil
_Avoid_: Avatar, photo, display picture

**Admin**:
A person who runs the site: builds Courses, uploads Gallery items, sells Plans and takes down Deployments. Can use the Lab without a Plan.
_Malay_: Pentadbir
_Avoid_: Instructor, teacher, uploader

**Owner**:
The one Admin who can see the System log, named by an email address set on the server.
_Malay_: Pemilik
_Avoid_: Super admin, root

**System log**:
What the site records about its own running: errors, start-ups and events such as an email's logins being limited, kept 30 days. Only the Owner sees it.
_Malay_: Log sistem
_Avoid_: Audit log, activity log, history

**Registration**:
Creating an account. Open to anyone, with email verification. A taken Username is refused first, whether or not the email has an account. Registering with an email that already has an account, under a free Username, answers the same as a new one, makes nothing, and emails that account instead: a link to set its password if it is unverified, which also replaces the password it had with one nobody knows, else a note that someone tried to register with it. The link in a verification email opens a page whose button confirms the email, so a mail scanner opening the link confirms nothing.
_Malay_: Pendaftaran
_Avoid_: Sign-up, enrollment

**Course**:
A programme the Admin builds from ordered Lessons, with an optional Exam. Learners can join it. Self-paced unless it is a Live Course.
_Malay_: Kursus
_Avoid_: Programme, class, module

**Live Course**:
A Course run for an Organisation on agreed dates, made by the Admin duplicating a Course, or created directly from New Course by choosing Live Course instead of Self-paced: a duplicate has its own copies of the Lessons, Exams and Assignments, a start date, an end date, a number of days (1 to 5) that need not match the dates, and a Venue, the place it is held, such as GIATMARA Kuala Lumpur. Learners can join it until the end of its end date, Malaysia time; after that it is closed but still viewable.
_Malay_: Kursus Langsung
_Avoid_: Cohort, class, session, event

**Organisation**:
The body a Course is run for, such as a ministry, a police force or a training institute, with a name and a logo printed on the Certificates of its Live Courses and of any self-paced Course the Admin gives it.
_Malay_: Organisasi
_Avoid_: Company, client (which means The Cave Consult), agency

**PCC Level**:
The level of a Course. A Live Course's is set by its days: 1 Basic, 2 Foundation, 3 Practitioner, 4 or 5 Professional. A self-paced Course has none unless the Admin picks one. Each Level has the client's badge.
_Malay_: Tahap PCC
_Avoid_: Grade, tier, rank

**Certificate No.**:
A Certificate's running number, shown as `PCC-LMS-` + the year's last two digits + four digits, such as `PCC-LMS-260001`; a year past 9999 Certificates gets a fifth digit. It runs in issue order, restarts at 0001 each year and is never reused. `LMS` sets it apart from the certificates the client issues outside CAVELMS (`PCC-2026-00509`). Certificates from before this format show the new one; the check page still finds them by the old `PCC-2026-00001`. The check page's search lists a Certificate, by its number or by an IC, only when the holder's name is given too (compared ignoring case and extra spaces), so the numbers can't be stepped through to list the register nor an IC guessed from a known birth date.
_Malay_: No. Sijil
_Avoid_: Certificate ID (that is the unguessable ID in its link), serial

**IC**:
A Learner's MyKad number or, without a MyKad, passport number, printed on their Certificates. A 12-digit MyKad is shown as `YYMMDD-PB-####`. The Learner sets it once, and must before their first Exam attempt; only the Admin can change it. A number another Learner already has is refused without saying whose, pointing the Learner to the Admin; after five such refusals in a day, the Learner can set no number until the day is up.
_Malay_: No. KP
_Avoid_: NRIC, ID number

**Enrollment**:
A Learner's membership in a Course. Created when the Learner joins, with no Admin approval.
_Malay_: Penyertaan
_Avoid_: Registration, subscription, signup

**Chat**:
A shared conversation of Messages. Each Course, Live Courses included, has its own, open only to its enrolled Learners and the Admin; the Community Chat is the one Chat not tied to a Course.
_Malay_: Sembang
_Avoid_: Channel, forum, group, discussion, room

**Community Chat**:
The one Chat for the whole site, not tied to any Course. Any verified account may join it and leave it; only those who joined, and the Admin, read and post in it.
_Malay_: Sembang Komuniti
_Avoid_: Open channel, lounge, forum, community (alone)

**Message**:
One text post in a Chat, by a Learner or the Admin, optionally replying to an earlier Message. Hidden by the Admin or deleted by its writer, it shows as removed.
_Malay_: Mesej
_Avoid_: Post, comment, chat (for one post)

**Reaction**:
One of six fixed emoji a person puts on a Message; each person has at most one per Message.
_Malay_: Reaksi
_Avoid_: Like, emoji vote

**Report**:
A Learner's flag that a Message is abusive, with an optional reason, for the Admin to hide the Message or dismiss the Report.
_Malay_: Laporan
_Avoid_: Complaint, flag

**Gallery**:
The collection of everything the Admin uploads.
_Malay_: Galeri
_Avoid_: Library, media library

**Gallery item**:
One uploaded thing in the Gallery.
_Malay_: Item Galeri
_Avoid_: Asset, media, file

**Format**:
What a Gallery item is: video, ebook or picture.
_Malay_: Format
_Avoid_: Type, kind

**Promotional material**:
Any Gallery item the Admin flags as promotional, whatever its Format. Promotional material is public by default.
_Malay_: Bahan promosi
_Avoid_: Ad, marketing asset

**Visibility**:
Who may see a Gallery item: everyone, any logged-in Learner, or only Learners enrolled in a given Course. An ebook that is not Promotional material is listed by its Visibility but opens only with Ebook access.
_Malay_: Keterlihatan
_Avoid_: Permission, access level

**Ebook access**:
The right to read the Gallery's ebooks in the browser (only Admins download them), beyond the ones that are Promotional material. A Learner gets it by paying for the Pro Plan with the code of a Promo that comes with Ebooks, or from the Admin giving the COMBO Pro Plan by hand, and keeps it for that year of CaveText Pro only. Anyone else sees a locked ebook. Admins always have it.
_Malay_: Akses Ebook
_Avoid_: Ebook subscription, premium ebooks

**Ebook email**:
The email a Learner gets each time a year of Ebook access is given, by a COMBO Pro Plan payment or by the Admin, and again whenever the Admin resends it. It links to the Gallery's ebooks, says until when they stay open there, and gives an Ebook download link for each ebook that is not Promotional material.
_Malay_: E-mel Ebook
_Avoid_: Ebook delivery, download email

**Ebook download link**:
A link in the Ebook email that downloads one ebook for the Learner to keep, with no sign-in, for 7 days and only while their Ebook access runs.
_Malay_: Pautan muat turun Ebook
_Avoid_: Download token, attachment, share link

**COMBO Pro Plan**:
The Pro Plan bought with the code of a Promo that comes with Ebooks, or given so by the Admin: the Pro Plan with Ebook access for its year. It is the one place "combo" names something; the Pro Plan alone is never a combo.
_Malay_: Pelan Pro COMBO
_Avoid_: Bundle, Pro Plan promo

**Lesson**:
One step of a Course: a title naming its topic, up to five Objectives, and its content: text, a Gallery item, or text with either a Gallery item or a Lesson image above it. The AI can write the text from the title and Objectives, for the Admin to check before saving. A Course is its ordered Lessons.
_Malay_: Pelajaran
_Avoid_: Chapter, unit, module, lesson plan

**Lesson image**:
A picture the Admin uploads to one Lesson, with a short description for Learners who cannot see it. It belongs to that Lesson alone, is never a Gallery item, and goes when the Lesson goes.
_Malay_: Imej Pelajaran
_Avoid_: Lesson picture, cover, thumbnail

**Objective**:
One sentence saying what a Learner can do after a Lesson. A Lesson has up to five.
_Malay_: Objektif
_Avoid_: Learning outcome, goal, aim

**Draft**:
Course content the Admin has not yet published. A new Lesson saves as a Draft unless the Admin publishes it at once; Exam questions the AI writes are Drafts. AI-written Lesson text goes into the Lesson form for the Admin to check before saving. Learners never see a Draft.
_Malay_: Draf
_Avoid_: Unpublished, pending, suggestion

**Exam**:
A timed test belonging to a Course, in one format, with a pass mark and an attempt limit. A Course has at most one Exam per format.
_Malay_: Peperiksaan
_Avoid_: Quiz, test, assessment

**Multiple-choice Exam**:
An Exam whose questions each have 2 to 5 options and one correct answer, marked automatically.
_Malay_: Peperiksaan Objektif
_Avoid_: Objective exam, MCQ, quiz

**Written Exam**:
An Exam whose questions the Learner answers in their own words, marked by the AI against a model answer, which the Admin can override.
_Malay_: Peperiksaan Subjektif
_Avoid_: Subjective exam, essay test

**Result**:
A Learner's mark and pass or fail on one Exam attempt, released on the site and by email: 1 minute after they submit for a failed Multiple-choice Result, 10 minutes for every other. It never shows answers; those come only once the Learner passes.
_Malay_: Keputusan
_Avoid_: Grade, score report

**Answer sheet**:
A PDF of a passed Exam attempt: every question with the Learner's answer and the correct or model answer. Emailed with the pass Result and downloadable after.
_Malay_: Skema Jawapan
_Avoid_: Answer key, marking scheme, transcript

**Assignment**:
A task in a Course, with a title and instructions, that Learners answer by uploading files. It earns no mark and does not affect a Certificate.
_Malay_: Tugasan
_Avoid_: Homework, project, task

**Submission**:
A Learner's files for one Assignment, which the Admin downloads and comments on.
_Malay_: Serahan
_Avoid_: Upload, hand-in, entry

**Classroom**:
A Learner's own area: their courses, Exams, Folder and profile, side by side.
_Malay_: Kelas
_Avoid_: Dashboard (which means a Lab Dashboard), account, portal

**Folder**:
A Learner's private page listing their Submissions by Course, with the Admin's comments, and, with a Plan, their Workbooks, each with the Dashboards it was used on, and their Dashboards' pages, and their CaveHost Deployments, with or without a Plan, and the DSKPs they uploaded as a Teacher. Only they and the Admin see it.
_Malay_: Folder
_Avoid_: Dashboard (which means a Lab Dashboard), drive, locker

**Question bank**:
Every Exam question ever written or generated, site-wide, each tagged with its topic, format and, when known, its Difficulty. An Exam copies its questions from it.
_Malay_: Bank Soalan
_Avoid_: Library, question set

**Difficulty**:
How hard an Exam question is: Easy, Medium or Hard. Only the Admin sees it.
_Malay_: Tahap kesukaran (Mudah, Sederhana, Sukar)
_Avoid_: Level (which means a PCC Level), grade

**Certificate**:
A PDF of completion issued automatically once a Learner with an IC has passed every one of a Course's Exams, whether or not they finished its Lessons; a self-paced Course with no Exam needs its Lessons finished instead. It is issued when the passing Result is released, never at submit, and copies the Learner's name and IC and the Course's PCC Level at issue. It has a unique ID anyone can check.
_Malay_: Sijil
_Avoid_: Diploma, award

**Manual Certificate**:
A Certificate an Admin issues to a typed name and IC for a Live Course run off the site, with no Learner behind it. It takes the same Certificate No. register, check page, revoking and reissuing as any Certificate, and the Organisation's logo; it is never emailed, and a batch, pasted or uploaded as an Excel file, prints as one PDF.
_Malay_: Sijil Manual
_Avoid_: Offline certificate, walk-in certificate

**Certificate Design**:
A look for an Organisation's Certificates: a blank artwork the Admin uploads, with the fixed wording and signatures already on it, and the details that change per Certificate (the name, IC, Course title, Course dates, Venue, Organisation logo, PCC Level badge, Certificate No., QR code and issue date) each switched on or off and placed on it, its dates printed in Malay or English. An Organisation can have several, such as one per pair of signatories, one of them its default; each of its Courses picks one, and an Organisation without one uses CAVELMS's own design. A Certificate keeps the Design it was issued with, so a Design in use can only be duplicated or retired, never edited or deleted.
_Malay_: Reka Bentuk Sijil
_Avoid_: Template, background, theme

**Programme**:
An upcoming programme or learning module The Cave Consult announces, which the Admin writes up by hand. It is not a Course: Learners cannot join it on the site, only follow its link.
_Malay_: Program
_Avoid_: Course, event, module

### 90-day tracks

The shared base of the two 90-day programmes (ADR 0036). The client's "Super Admin" is our Admin.

**Cohort**:
A group that goes through one 90-day Track together from one start date. Days and phases are counted from it, Malaysia time: Day 1 to 90, in three Phases of 30 days. An Academy Cohort belongs to one Organisation. A Live Course is never called a Cohort.
_Malay_: Kohort
_Avoid_: Batch, class, intake

**Track**:
Which of the two 90-day programmes a Cohort follows: The Cave Academy (6 Core Intelligence) or ADAM 6M. Chosen when the Cohort is made and never changed. "Programme" means something else here, hence Track in English and in the code.
_Malay_: Program 90 hari
_Avoid_: Programme (which is an announcement), course, stream

**School**:
A school taking part in ADAM 6M, by its name and state. Not a Teacher profile's or a School logo's school.
_Malay_: Sekolah
_Avoid_: Institution, branch

**Cohort role**:
One grant the Admin gives an Account holder, by email: Trainer of an Academy Cohort, Monitoring teacher of one School in an ADAM 6M Cohort, or Organisation representative of an Organisation. It is what they may do, not a kind of account, and decides what they see: a Trainer their own Cohorts, a Monitoring teacher their own School of their own Cohort, a representative their Organisation's Cohorts.
_Malay_: Peranan kohort
_Avoid_: Permission, user type, account type

**Trainer**:
An Account holder with the Trainer role on an Academy Cohort.
_Malay_: Jurulatih
_Avoid_: Instructor, coach, facilitator

**Monitoring teacher**:
An Account holder who watches over one School in an ADAM 6M Cohort. Not a Teacher, who uses the Teachers Portal.
_Malay_: Guru Pemantau
_Avoid_: Teacher, supervisor

**Organisation representative**:
An Account holder who sees the Cohorts of one Organisation on its behalf.
_Malay_: Wakil Organisasi
_Avoid_: Client, HR, manager

**Change history**:
Who added, changed or deleted a Cohort, School, Cohort role or anything about a Pupil, and when, with the old and new values. It holds no Pupil's name or class, only that one changed. The Admin reads it; nobody can edit it. The one exception: erasing a Pupil empties the values of every line about them and adds one saying that a Pupil was erased. It is not the System log.
_Malay_: Sejarah perubahan
_Avoid_: Audit log, activity log, System log

**Pupil**:
A child in ADAM 6M, in one Cohort and one School, called A6M- and a number where their name must not be. Has no Account and never logs in: a Monitoring teacher of their School, or the Admin, keeps their records. May join after Day 1 or leave before Day 90, and keeps their records when they leave.
_Malay_: Murid
_Avoid_: Student, Learner (who has an Account), child account

**Guardian consent**:
A guardian's signed agreement, recorded with its date and form version before anything of a Pupil is saved; it says separately whether data without names may be used for research. The school keeps the paper form. Withdrawn, the Admin erases the Pupil.
_Malay_: Persetujuan penjaga
_Avoid_: Permission form, parental approval

**Pupil workbook**:
One of the three paper books a Pupil writes in: Days 1 to 30, 31 to 60 and 61 to 90. Shown as "Book 1" to "Book 3". Not a Workbook, which is a Learner's Excel file.
_Malay_: Buku kerja
_Avoid_: Workbook on its own, module, journal

**Day mark**:
How a Pupil filled in one Day of their Pupil workbook, as the teacher saw it: On the day, Late or Missed. A Day nobody has marked is not Missed.
_Malay_: Tanda hari (Ikut, Lewat, Tiada)
_Avoid_: Attendance, score

**Character baseline**:
The teacher's look at a Pupil's character before Day 1, the starting line. Not one of the 15 reports.
_Malay_: Penilaian karakter awal
_Avoid_: Pre-test, initial score

**Weekly report**:
The teacher's report on one Pupil for one week of a Pupil workbook, four for each book.
_Malay_: Laporan Penilaian Mingguan
_Avoid_: Report (which is a flag on a Message), weekly review

**Closing report**:
The teacher's report on one Pupil for a whole Pupil workbook, due on its last day, three in all. With the Weekly reports they are the 15.
_Malay_: Laporan Penutup Buku
_Avoid_: Final report, summary

**Completion rate**:
The share of the marked Days a Pupil filled in, on the day or late. Unmarked Days are left out.
_Malay_: Completion Rate (kept in English)
_Avoid_: Score, attendance rate

**Consistency rate**:
The share of the marked Days a Pupil filled in on the day. Never combined with the Completion rate, or anything else, into one figure.
_Malay_: Consistency Rate (kept in English)
_Avoid_: Score, streak

### Lab

**Lab**:
The area where Learners put their Dashboards online and upload their data. Open to a Learner with an active Plan, and always to the Admin.
_Malay_: Lab (kept in English)
_Avoid_: Workspace, studio, builder

**Plan**:
Paid access to the Lab for a set period, such as a year, with limits such as how many Deployments a Learner may have awake at once and their Storage allowance. A Learner gets one by buying the Lab Plan or the Pro Plan, or the Admin assigns one by hand; a Learner without one has no Lab. Courses stay free to join.
_Malay_: Pelan
_Avoid_: Tier, subscription, package, free plan

**Lab Plan**:
The one Plan the Admin marks to be sold on its own, a year of the Lab with its hosting and storage, at a price the Admin sets. The Pro Plan comes with the same Plan, with the same limits. Other Plans exist only to be assigned by hand.
_Malay_: Pelan Lab
_Avoid_: Lab subscription, hosting plan

**Pro Plan**:
CaveText Pro, the Lab Plan and a CaveHost Plan together, bought in one Payment or given by the Admin, at a price the Admin sets, no more than CaveText Pro and the Lab Plan bought apart. The CaveHost Plan is the one thing it gives that the two do not: buying them apart gives no CaveHost. Every Pro Plan gives it, at its price or a Promo's.
_Malay_: Pelan Pro
_Avoid_: Bundle, package, combo

**Normal price**:
The price a Learner would pay without a promotion, shown crossed out beside a lower current price. Only the current price, or a running Promo's price, decides whether a Payment is enough.
_Malay_: Harga biasa
_Avoid_: Original price, list price, RRP

**Promo**:
A lower price for one product between two dates, which a Learner gets by entering the Promo's code on that product's payment form. The code itself lives in BCL, which limits how many times it is used in all (it cannot limit one person to one use) and which payment forms take it; CAVELMS only accepts a Payment of at least the Promo's price while the Promo runs. Several Promos may run at once; the lowest running price counts. Ending a Promo early keeps it listed. An Admin gives products by hand, but may pay with a Hidden Promo's code from a Learner account to check payments. A Pro Plan Promo may come with Ebooks: paying with its code gives Ebook access too, which the COMBO Pro Plan card advertises. A Pro Plan Promo may instead or also come with Teachers Portal Pro: paying with its code gives a year of Teachers Portal Pro too. Such a Promo is for Teachers, so it is shown only in the Teachers Portal, never to visitors; nobody checks that its payer is a Teacher.
_Malay_: Promosi
_Avoid_: Coupon, voucher, discount

**Hidden Promo**:
A Promo an Admin adds with Hidden ticked, to check a real payment at a low price without telling the public. CAVELMS accepts a Payment at its price and gives Ebooks for its code like any Promo, but never shows it: not in the prices, not on the COMBO Pro Plan card, not in a locked ebook's pointer to it. Set when added; to change one, end it and add another. Not a "test" Promo: Test Mode and the Staging site already own that word.
_Malay_: Promosi tersembunyi
_Avoid_: Test Promo

**Plan period**:
One stretch of a Learner's Plan, from its start to its end. A Plan assigned while another period is running starts when that one ends. When a Learner's last period ends, their Workbooks, Datasets and Deployment pages are kept for 90 days, then deleted unless a new period has started.
_Malay_: Tempoh Pelan
_Avoid_: Subscription, term, cycle

**Renewal reminder**:
An email to an Account holder before their Lab Plan, CaveText Pro or Teachers Portal Pro year ends (Ebook access is named with the year it comes with): 30 days before, 7 days before and once it has ended; a Teachers Portal Pro month gets only the last two, and a Teacher trial gets one 3 days before and once it has ended; one email per stage listing everything that reaches it. It follows the end of the last Plan period or Pro year, so a Learner who has renewed gets none until that year nears its end. A last email warns 7 days before the 90 days after the last Plan period run out, when Workbooks and Datasets would be deleted. It links to Pricing and My membership, is in the Learner's language and has no opt-out.
_Malay_: Peringatan pembaharuan
_Avoid_: Expiry notice

**Storage allowance**:
How much Workbook, Dataset and Deployment page data a Learner may keep while they have an active Plan period, such as 1 GB. Pending Parts and the earlier pages kept to restore count too. What an upload replaces counts as free as soon as it is uploaded, before the Learner confirms it.
_Malay_: Had storan
_Avoid_: Quota, space, storage plan, subscription

**Storage add-on**:
Extra Storage allowance on top of what a Learner's Plan gives: 3 GB or 5 GB. The Pricing page shows both, with a price once the Admin sets one, but they are not sold yet: Upgrade only says they are coming soon.
_Malay_: Tambahan storan
_Avoid_: Storage plan, storage upgrade, quota

**Dataset**:
The table Cave keeps for a Dashboard: one Part or more with the same columns, each cleaned from a Workbook after Clean-up and the Learner's confirmation. It belongs to exactly one Dashboard, so two Dashboards using one Workbook each have their own, and deleting the Workbook leaves it as it is. Adding data adds a Part; replacing the data makes the new Part the only one. Cave keeps no earlier Datasets: the Workbooks in the Folder are the way back. Never a Gallery item.
_Malay_: Set data
_Avoid_: Upload, spreadsheet, data file

**Part**:
The rows of one confirmed upload within a Dataset, from one Workbook, read the same way as the Dataset's first Part, with a date the Learner confirms. The Learner can replace or delete one Part without touching the others, and a replaced Part keeps its place in the order.
_Malay_: Bahagian
_Avoid_: Chunk, batch, period, file

**Pending Part**:
A Part Clean-up made from an upload, shown to the Learner as a preview until they confirm it and it joins the Dataset. A Dashboard has at most one; a new upload replaces it.
_Malay_: not named on the site; the Learner sees it as the Pratonton
_Avoid_: Draft (which means Course content), staged upload, preview (alone)

**Workbook**:
A Learner's Excel file, kept as uploaded in their Folder, whether uploaded there or to a Dashboard. A Dashboard's Dataset is cleaned from a Workbook. Only a Learner with an active Plan can add one.
_Malay_: Buku kerja
_Avoid_: Upload, spreadsheet, data file, Dataset

**Clean-up**:
What Cave changes in an upload to turn it into a Dataset, such as skipping title rows, leaving `-` empty in a number column, reading a month name as 1 to 12 in a column that holds whole 1 to 12 only, or leaving empty the few cells that don't fit their column, shown to the Learner before they confirm.
_Malay_: Pembersihan
_Avoid_: Sanitise, normalise, transform, fix

**Dashboard**:
A Learner's dashboard in the Lab, with the Dataset it reads: either built by Cave from its Dataset and drawn in a Theme, or a page the Learner made, such as with an AI chatbot, and brought as one HTML file. Cave keeps it, its earlier pages or Datasets, and puts it online as a Deployment.
_Malay_: Dashboard (kept in English)
_Avoid_: Report, chart, app, web app, Template, Practice Dashboard and Work Dashboard (former kinds)

**Theme**:
How a Dashboard Cave builds, or a CaveHost Deployment, looks: its colours, fonts and chart styles, one of five such as Corporate Executive or Midnight Intelligence, picked by the Learner and changeable at any time. Changing it never changes what the Dashboard shows.
_Malay_: Tema
_Avoid_: Template, skin, style, look

**Deployment**:
A Dashboard put online for anyone with its link. A Dashboard has at most one. Its page may read the Dashboard's current Dataset, so a new Dataset updates it; a new page replaces it at the same link, and the 3 earlier pages are kept to restore. It is awake while the Learner has an active Plan period. When the period ends it sleeps: its link shows it as inactive and nothing is deleted. It wakes, at the same link, when the Learner's next Plan period starts. Its link is on its own host, `pages.cavelms.com`, and carries the Learner's Username and a name the Learner picks when deploying; that name never changes and is never given to another Deployment. The link also carries a Link key, so it cannot be guessed. Old links at `cavelms.com/d/...` redirect to it. A CaveHost Deployment is a Deployment too, but has no Dashboard: Cave builds its page from a Spreadsheet's sheet, in a Theme, instead. It shares the same names and Link keys, so a name is never given to another Deployment of either kind, and it sleeps and wakes by the Learner's CaveHost Plan, not their Plan.
_Malay_: Deployment (kept in English)
_Avoid_: Publish (that is for Course content), hosting, site, web app

**Link key**:
The random part Cave adds after a Deployment's name in its link, so only someone given the link can open it. A link with a wrong key, or none, is not found. The Learner can replace the key at any time, which ends the old link at once. Deployments made before Link keys keep their keyless link until their Learner replaces it.
_Malay_: Kunci pautan
_Avoid_: Token, password, passcode, secret

**Takedown**:
The Admin putting a Deployment, a Lab one or a CaveHost one, to sleep early, with a recorded reason. The Dashboard, or the CaveHost data, stays. A later Plan period does not wake it.
_Malay_: Penurunan
_Avoid_: Ban, removal, unpublish

**CaveText**:
The browser extension that turns a typed shortcut in an AI chat box into a saved prompt. A Learner signs in to it with their CAVELMS account, on the CaveText website.
_Malay_: CaveText (kept in English)
_Avoid_: Snippet app, plugin

**CaveText website**:
CaveText's own website, in CaveText's look. A person registers, logs in, resets their password and buys CaveText Pro or the Pro Plan there without being sent to CAVELMS; the account is their CAVELMS account all the same. Being logged in there is not being logged in to CAVELMS, so a Learner who bought the Pro Plan there logs in to CAVELMS to use the Lab.
_Malay_: Laman web CaveText
_Avoid_: CaveText site, landing page

**CaveText account**:
What CaveText and the CaveText website call a person's CAVELMS account: the same account under CaveText's name. CaveText names CAVELMS only where the person needs to know it: that a CAVELMS account logs in to CaveText too, and, on CaveText's privacy page, that CAVELMS holds the account.
_Malay_: Akaun CaveText
_Avoid_: separate CaveText account

**Snippet**:
A saved prompt in CaveText: a name, a shortcut and a body, sitting in a Folder. Each Learner keeps their own, up to their Snippet cap.
_Malay_: Snippet (kept in English)
_Avoid_: Template, prompt

**Folder**:
A named group a Learner puts their Snippets in.
_Malay_: Folder

**Snippet cap**:
How many Snippets a Learner may keep: for a free Learner the early cap for an Early place, otherwise the late cap; with CaveText Pro, 2,000. Over it a Learner can still edit and delete, but not add. The Owner sets both caps and the number of early places.
_Malay_: Had Snippet
_Avoid_: Limit, quota

**Early place**:
A place within the first early places, a number the Owner sets. A Learner's place is handed out at their first CaveText sign-in and kept for good.
_Malay_: Tempat awal

**CaveText Pro**:
A paid year of CaveText's extras, one level only, at a price the Admin sets. It raises the Snippet cap to 2,000 and opens the Master prompts. It does not include the Lab: that is the Lab Plan, or both together as the Pro Plan. Buying it again starts a new year when the current one ends. Courses stay free.
_Malay_: CaveText Pro (kept in English)
_Avoid_: Subscription, storage service

**Payment**:
One paid order on the payment form of CaveText Pro, the Lab Plan, the Pro Plan or Teachers Portal Pro (one form for a month, one for a year). The form decides what it gives: a year of CaveText Pro, a period of the Lab Plan, both, or a month or year of Teachers Portal Pro, at once to the Learner whose CAVELMS email the order names, or failing that the payer's email. Each comes after any of the same kind still running, with no credit for time already paid. Each order counts once. One that names no Learner, pays, after any coupon's discount, less than that product's current price (or its lowest running Promo's price) or was paid on a form that is no current payment link is unmatched: it waits for an Admin to give it by hand and mark it done. Test Mode payments never count.
_Malay_: Bayaran
_Avoid_: Subscription, purchase, transaction, Pro payment

**Master prompt**:
A ready prompt a CaveText Pro Learner inserts with one click or its shortcut. There are three. The User master prompt is the Learner's own context, written by an AI chatbot they asked what it knows about them and pasted into CaveText; it cannot be edited, only deleted and replaced, and it sits above a Snippet's task when inserted. The Image and Dashboard master prompts are written by the client, the same for every Pro Learner, and inserted as they are.
_Malay_: Master prompt (kept in English)
_Avoid_: Meta prompt, profile, system prompt, Prompt set

### CaveHost

**CaveHost**:
The premium area where Cave builds a Learner's page from the sheets of a Google Spreadsheet they share by link, in one of the five Themes, and puts it online, so editing the Spreadsheet updates it. The page is a section per sheet the Learner shows, each under the sheet's own name, with the page's Theme. The Learner brings no page of their own and copies no prompt into a chatbot. Separate from the Lab: it needs a CaveHost Plan, not a Plan, and a Lab Dashboard never reads a Spreadsheet. Nothing to do with a Live Course.
_Malay_: CaveHost (kept in English)
_Avoid_: Live Data, Lab, live course, hosting plan

**CaveHost Plan**:
Access to CaveHost for a set period, given with every Pro Plan for as long as its Lab Plan period, or by the Admin by hand. It is never sold on its own; `/pricing` shows it only as part of the Pro Plan. Each period starts when any running one ends. It has no Storage allowance, and a Learner may have at most 3 CaveHost Deployments. When its last period ends, its Deployments sleep and stop Syncing, and are deleted 90 days later unless a new period has started. The Admin uses CaveHost without one.
_Malay_: Pelan CaveHost
_Avoid_: Plan (which means the Lab), premium plan, subscription

**Spreadsheet**:
A Learner's Google Sheets file, shared as "anyone with the link can view", linked to one CaveHost Deployment. The Learner shows the sheets Cave builds from, at first the sheet in the pasted link; anyone with the Deployment's link can see the rows of the sheets shown, each as its own section. A sheet's columns are set when the Learner confirms its first Clean-up, so hiding a sheet and showing it again means a new Clean-up.
_Malay_: Hamparan
_Avoid_: Workbook (an Excel file in the Lab), Google Sheet, data source, tab

**Sync**:
Cave fetching a Spreadsheet again, every hour or when the Learner presses Sync now, and cleaning each shown sheet with the recipe its first Clean-up set. Each Sync replaces a sheet's rows, section by section; Cave keeps only the last good one. A Sync that fails for a sheet (the Spreadsheet made private, a column renamed or gone, a column mostly emptied, too big) leaves its last good rows online; the Learner is emailed once until a Sync works again, and sees the reason on the CaveHost page. **Reset columns** on a sheet, for one the Learner restructured on purpose, keeps its last good rows online and makes the Learner confirm a new Clean-up preview in place of Syncing it.
_Malay_: Penyegerakan
_Avoid_: Refresh, import, upload, Part

### Teachers Portal

**Teachers Portal**:
The area of CAVELMS for Teachers, at its own path with its own navigation, where a Teacher keeps My schedule and has CAVELMS write an RPH for each lesson in it, week by week through the Takwim, or fills in an OPR's details and gets an OPR prompt to paste into their own AI chatbot. A Teacher who is not a Learner logs in to it and sees only it, with one link to the rest of CAVELMS; a Learner sees one link to it in the header; a Visitor sees its public page and prices. It calls the account a Teachers Portal account and never calls anyone Pelajar.
_Malay_: Teachers Portal (kept in English)
_Avoid_: Teacher dashboard, guru app, RPH generator

**Teacher**:
An Account holder who has filled in a Teacher profile on their first visit to the Teachers Portal. Nobody checks that they teach; Teachers Portal Pro is what is paid for. A Teacher may also be a Learner. Not the Admin, who builds Courses.
_Malay_: Guru
_Avoid_: Instructor, educator, cikgu (in the site's words)

**Teacher profile**:
The subjects and years a Teacher teaches, which the Teachers Portal uses to put their DSKPs first, their state, which picks their Takwim, their School logo, and the details they last typed for an OPR prompt (institution and reporting teacher) to fill in the next one.
_Malay_: Profil guru
_Avoid_: Teacher account, school profile

**Teachers Portal Pro**:
A paid month or year of the Teachers Portal, RPHs and OPR prompts alike, sold on its own with a price for each that the Admin sets. Each Payment starts when the current month or year ends. Without it or a running Teacher trial, a Teacher can only pay. It does not include CaveText Pro or the Lab.
_Malay_: Teachers Portal Pro (kept in English)
_Avoid_: Subscription, Teacher plan, Plan (which means the Lab)

**Teacher trial**:
The 14 days of the Teachers Portal a Teacher gets free from filling in their Teacher profile, once per account: everything Teachers Portal Pro gives except uploading a DSKP.
_Malay_: Percubaan percuma
_Avoid_: Free plan, free tier, demo

**School logo**:
The Teacher's school logo, which they upload once to their Teacher profile and CAVELMS keeps in their Folder. It prints at the top of every RPH. For an OPR, the Teacher still attaches it in their AI chatbot when they tick it on the OPR prompt, which then says to place it beside the institution in the OPR's header; unticked, the prompt says to draw no logo at all, never a made-up one.
_Malay_: Logo sekolah
_Avoid_: Profile picture (which is the Account holder's own), badge, crest

**OPR**:
A One-Page Report: a single A4 page a Teacher hands in about a programme or activity, with its details, what happened and its impact, drawn as an infographic. CAVELMS does not draw it; the Teacher's AI chatbot does, from the OPR prompt and the reference and any activity photos the Teacher attaches there; with no photos attached it shows none, never made-up ones.
_Malay_: OPR
_Avoid_: Report (alone), Reports (the Admin's Reports page), poster

**OPR style**:
One of the five ways an OPR can be laid out and look, portrait or landscape included, such as an infographic or a KPI dashboard, each a name and a prompt text the Admin writes; there are always five, and the Admin hides one that is not ready. The OPR prompt's own rules (use only the reference, any activity photos and the details typed, never invent facts) stay the same whichever style is picked.
_Malay_: Gaya OPR
_Avoid_: Theme (which means a Dashboard's look), template, format

**OPR prompt**:
The prompt CAVELMS builds from the details a Teacher types and the OPR style they pick, which the Teacher pastes into their AI chatbot, with their reference and any activity photos attached, or saves as a Snippet.
_Malay_: Prompt OPR
_Avoid_: Image prompt, generated OPR

**Daily prompt limit**:
At most 3 OPR prompts a Teacher can make in one day, Malaysia time (each one made counts, the same OPR again included; copying or saving one does not), during the Teacher trial and with Teachers Portal Pro alike, so that one account is not shared by a staffroom.
_Malay_: Had prompt harian
_Avoid_: Quota, credits, rate limit

**Weekly RPH limit**:
At most 40 RPHs CAVELMS writes for a Teacher with Teachers Portal Pro in one School week, and 10 in all during the Teacher trial. Each RPH written counts in the School week it is written in, whatever date the RPH is for, a rewrite included; editing one by hand, copying one, deleting one and a write that fails do not. The Admin has no limit.
_Malay_: Had RPH mingguan
_Avoid_: Quota, credits, rate limit, Daily prompt limit (which is the OPR prompt's)

**DSKP**:
A Dokumen Standard Kurikulum dan Pentaksiran: KPM's public curriculum document for one subject and year, listing its Standard Kandungan and Standard Pembelajaran. The Admin uploads each one once, or many PDFs at once (the AI then reads each one's subject, year and language from its cover, and the Admin confirms or corrects them before its standards are read), checks and edits the standards the AI read from it and publishes it; Teachers see only published ones. The Admin may unpublish it, or upload a new edition, which stays a draft while Teachers keep the old one and takes its place when published. A Teacher with Teachers Portal Pro may upload a missing one, up to 5 a month, which only they see, unchecked, and which the Admin is shown as missing. Never during the Teacher trial. The Admin's own file is never kept, only the standards read from it; a Teacher's uploaded PDF is kept in their Folder, as a backup they can download, until they delete the DSKP, and does not count toward their Storage allowance.
_Malay_: DSKP
_Avoid_: Syllabus, curriculum file, sukatan

**RPH**:
A Rancangan Pelajaran Harian: a Teacher's plan for one Slot on one day of a School week, which schools require: for one class, or several taught together. CAVELMS writes it with its AI, in its DSKP's language, from the Standard Pembelajaran picked for it (by default the next one after the last this Teacher used for that class and subject), and the Teacher edits it and keeps it in the Teachers Portal; the Teacher types its reflection after the lesson. It can be copied to another Slot (ADR 0035).
_Malay_: RPH
_Avoid_: Lesson plan (alone), lesson (which means a Course's Lesson), RPH prompt (retired)

**My schedule**:
A Teacher's weekly timetable, entered once: each Slot's day, start and end time, subject, year, class or classes and, if they like, number of murid. Every School week shows its Slots, each waiting for its RPH. A change applies from the current School week on; past weeks keep the Slots they had, and an RPH whose Slot is removed stays on its day.
_Malay_: Jadual saya
_Avoid_: Timetable (alone), calendar, Takwim

**Slot**:
One lesson in My schedule: a day of the week, a start and end time, a subject, a year and one class or several taught together. In a School week, each Slot is a place for one RPH.
_Malay_: Slot
_Avoid_: Period, waktu, lesson (which means a Course's Lesson)

**Takwim**:
KPM's calendar of one school year for one state group, which the Admin enters each year: its term dates and school holidays, from which its School weeks are counted, and the public holidays, each with the states it applies to. Group A is Kedah, Kelantan and Terengganu, whose weekend is Friday and Saturday; Group B is every other state. A Teacher's state picks theirs.
_Malay_: Takwim
_Avoid_: Calendar (alone), schedule, My schedule

**School week**:
One numbered week of a Takwim (M1, M2 and on), Monday to Friday, or Sunday to Thursday in Group A, in which a Teacher's Slots fall on school days and none on holidays or their Days off. Before the Admin enters a year's Takwim, a Teacher sees plain unnumbered weeks with no holidays.
_Malay_: Minggu persekolahan
_Avoid_: Week (alone, for a calendar week)

**Day off**:
A school day a Teacher marks as having no classes, for any reason they keep to themselves: its Slots need no RPH.
_Malay_: Hari tidak mengajar
_Avoid_: Absence, MC, leave, cuti (which the Takwim's holidays are)

