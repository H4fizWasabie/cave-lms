# Teachers Portal redesign: CAVELMS writes the RPH, week by week from My schedule

## Problem Statement

A Teacher today picks a DSKP, ticks its standards and gets an RPH prompt, which they paste into their own AI chatbot and copy the result back out of, one lesson at a time, every school day. They retype the same class, time and number of murid each time, nothing remembers which standard they reached with each class, and nothing shows them where they stand in the school year. The hardest part, the RPH itself, is left to their chatbot.

## Solution

The Teacher enters My schedule once: their weekly Slots, each a day, a start and end time, a subject, a year, one class or several taught together, and optionally a number of murid. The Teachers Portal opens on their school year: the School weeks of their state group's Takwim, by term, with holidays, each week showing how many of its Slots have an RPH. A week lists its days and Slots; the Teacher presses Write on one Slot, or Write my week, and CAVELMS writes each RPH itself with its AI, from the DSKP's next Standard Pembelajaran for that class and subject, in the DSKP's language, under the usual KPM headings. The Teacher edits any heading, types the reflection after the lesson with one-click phrases, copies an RPH to another Slot, and prints one RPH or a whole week with their School logo at the top. The portal gets a sidebar and is designed phone first. The RPH prompt is retired (ADR 0035); the OPR prompt stays.

The Admin enters each year's Takwim for Group A and Group B, with public holidays by state, and can upload many DSKPs at once, the AI reading each one's subject, year and language from its cover for the Admin to confirm.

## User Stories

### My schedule

1. As a Teacher, I want to enter my weekly timetable once, so that I never retype a class, time or subject for an RPH.
2. As a Teacher, I want each Slot to have a day, a start time and an end time I type, so that it fits my school's own periods.
3. As a Teacher, I want each Slot to have a subject and a year from the ones in my Teacher profile, so that its RPH uses the right DSKP.
4. As a Teacher, I want a Slot to cover several classes taught together, so that a combined lesson gets one RPH.
5. As a Teacher, I want to give a Slot a number of murid if I like, so that it prints on the RPH.
6. As a Teacher, I want to add, change and remove Slots, so that My schedule follows my real timetable.
7. As a Teacher, I want a change to My schedule to apply from the current School week on, so that past weeks keep the lessons I actually taught.
8. As a Teacher, I want an RPH whose Slot I removed to stay on its day, so that I never lose an RPH I wrote.
9. As a Teacher, I want to see My schedule as a week of days with their Slots, so that I can check it at a glance.
10. As a Teacher in a Group A state, I want My schedule to run Sunday to Thursday, so that it matches my school week.

### School year and weeks

11. As a Teacher, I want to pick my state once in my Teacher profile, so that the portal uses my state group's Takwim and holidays.
12. As a Teacher, I want the portal to open on my school year as a grid of School weeks grouped by term, so that I see where I am in the year.
13. As a Teacher, I want each School week numbered (M1, M2 and on), so that it matches what my school calls it.
14. As a Teacher, I want school holidays shown as bands between weeks, so that I see the breaks.
15. As a Teacher, I want each week to show how many of its Slots have an RPH, so that I see what is left to do.
16. As a Teacher, I want the current week highlighted, so that I find it at once.
17. As a Teacher, I want to open a week and see its days with their Slots, written and empty, so that I can work through it.
18. As a Teacher, I want to step to the previous and next week, and back to the current one, so that I can plan ahead or catch up.
19. As a Teacher, I want no Slots on holidays, public holidays of my state included, so that I am never asked for an RPH on a day off school.
20. As a Teacher, I want to mark a day as a Day off, for any reason I keep to myself, so that its Slots need no RPH and drop out of the week's count.
21. As a Teacher, I want to undo a Day off, so that a mistake costs nothing.
22. As a Teacher, I want to still see plain weeks and write RPHs before the Admin has entered this year's Takwim, so that January is not lost.
23. As a Teacher, I want those weeks to take their numbers once the Takwim is entered, so that nothing I wrote moves.
24. As a Teacher, I want to switch to a past school year, so that I can find last year's RPHs.

### Writing an RPH

25. As a Teacher, I want to press Write on an empty Slot and get its RPH written, so that I do not write it myself.
26. As a Teacher, I want CAVELMS to suggest the next Standard Pembelajaran after the last one I used for that class and subject, in DSKP order, so that my RPHs follow the DSKP through the year.
27. As a Teacher, I want the first RPH for a class and subject to start at the DSKP's first Standard Pembelajaran, so that a new class starts at the beginning.
28. As a Teacher, I want to change the suggested Standard Pembelajaran, or pick several, before it is written, so that the RPH matches what I will really teach.
29. As a Teacher, I want Write my week to write every empty Slot of a School week with its suggested standards, so that a week takes one press.
30. As a Teacher, I want Write my week to skip Slots that already have an RPH, holidays and my Days off, so that it never overwrites my work or wastes my limit.
31. As a Teacher, I want to see a Slot being written and the week filling in, so that I know it is working.
32. As a Teacher, I want an RPH written under the usual KPM headings (topic or theme, Standard Kandungan, Standard Pembelajaran, objectives, success criteria, activities at start, development and closing, BBM, EMK, assessment, reflection), so that my school accepts it.
33. As a Teacher, I want the RPH written in its DSKP's language, so that a Malay subject is in Malay and an English subject in English.
34. As a Teacher, I want the RPH to carry the Slot's date, day, time, subject, year, class or classes and number of murid, so that I never fill them in.
35. As a Teacher, I want to rewrite an RPH, so that I can get a better one.
36. As a Teacher, I want to be told clearly when a write fails, with my limit untouched, so that a failure costs me nothing.
37. As a Teacher, I want a Slot with no DSKP for its subject and year to say No DSKP yet, so that I know why it cannot be written.
38. As a Teacher with Teachers Portal Pro, I want that Slot to link to uploading my DSKP, so that I can fix it myself.
39. As a Teacher on the Teacher trial, I want to be told the DSKP is missing, so that I know to wait or get Pro.
40. As the Admin, I want a Slot's missing DSKP to show on my missing-DSKPs list, so that I know which to add to the library.

### Editing, reflection and copying

41. As a Teacher, I want to edit any heading of an RPH as plain text, so that it says exactly what I will do.
42. As a Teacher, I want my edits saved without counting toward my limit, so that fixing an RPH is free.
43. As a Teacher, I want to type the reflection after the lesson, so that my RPH records how it went.
44. As a Teacher, I want one-click reflection phrases to start from, so that the reflection takes seconds.
45. As a Teacher, I want to see which RPHs still have no reflection, so that I can catch up.
46. As a Teacher, I want to copy an RPH to another Slot in the same or another week, so that two classes doing the same lesson take one write.
47. As a Teacher, I want a copied RPH to take the new Slot's date, time, classes and number of murid, so that it is right for that class.
48. As a Teacher, I want to delete an RPH, so that the Slot is empty again.

### Limits and access

49. As a Teacher with Teachers Portal Pro, I want up to 40 RPHs written per School week, so that a full timetable fits with room to rewrite.
50. As a Teacher on the Teacher trial, I want up to 10 RPHs written in all, so that I can try it properly before paying.
51. As a Teacher, I want to see how many RPHs I have left this week, so that I am not surprised.
52. As a Teacher, I want Write my week to tell me before it starts when it would go over my limit, and write only what fits, so that I choose what to keep.
53. As a Teacher whose trial and Pro have ended, I want to still read and print my RPHs, so that my past work stays mine.
54. As a Teacher whose trial and Pro have ended, I want writing to lead me to pay, so that I know how to continue.

### Print and School logo

55. As a Teacher, I want to upload my School logo once in my Teacher profile, so that it prints on every RPH.
56. As a Teacher, I want to change or remove my School logo, so that it stays right.
57. As a Teacher, I want my School logo kept in my Folder, without counting toward my Storage allowance, so that I can see where it is.
58. As a Teacher, I want a print-friendly page for one RPH, so that I can save it as PDF or print it.
59. As a Teacher, I want a print-friendly page for a whole week, in day and time order, so that I hand in a week at once.

### Navigation and look

60. As a Teacher, I want a sidebar with RPH, My schedule, OPR, Your DSKPs, Teacher profile and My membership, so that I reach everything in one press.
61. As a Teacher on my phone, I want the sidebar folded into a menu, so that it does not take my screen.
62. As a Teacher on my phone, I want the week view and the RPH editor to work well on a small screen, so that I can fill RPHs between classes.
63. As a Teacher, I want the OPR prompt where it was, under OPR in the sidebar, so that nothing I used is lost.

### Admin: Takwim

64. As the Admin, I want to enter a school year's Takwim for Group A and for Group B, so that every Teacher gets their weeks.
65. As the Admin, I want to enter each term's start and end date and each school holiday, so that School weeks are counted from them.
66. As the Admin, I want to enter public holidays, each with the states it applies to, so that a state's holiday removes only its Teachers' Slots.
67. As the Admin, I want to see the School weeks a Takwim gives, numbered, before I save it, so that I can check it against KPM's.
68. As the Admin, I want to correct a Takwim after saving it, so that a mistake can be fixed mid-year without losing anyone's RPHs.

### Admin: bulk DSKP upload

69. As the Admin, I want to upload many DSKP PDFs at once, so that loading the library takes minutes, not days.
70. As the Admin, I want the AI to read each PDF's subject, year and language from its cover, so that I do not type them.
71. As the Admin, I want to confirm or correct each one's subject, year and language before its standards are read, so that a wrong cover reading does not file a DSKP under the wrong subject.
72. As the Admin, I want each uploaded DSKP read in the background and left as a draft, so that I still check and publish each one as today.
73. As the Admin, I want to see which uploads failed and why, so that I can retry them.

### Release

74. As Abah, I want the RPH prompt page to stay live until the new portal ships, so that Teachers are never without a way to get an RPH.
75. As Abah, I want the client to try the new portal on staging before release, so that it is approved before Teachers see it.

## Implementation Decisions

- **ADR 0035, CAVELMS writes the RPH.** The RPH prompt, its page, its fixed template and its Daily prompt limit for RPHs are removed in the release that ships this. The OPR prompt, its styles and its daily limit of 3 stay.
- **AI writer.** The writer interface gains writing an RPH: given the DSKP's language, its subject and year, the picked Standard Kandungan and Standard Pembelajaran, and the Slot's details, it returns the RPH's headings as structured fields, not free text, so each heading is stored and edited on its own. It uses the existing writing model and is asked twice on a badly shaped reply, as Exam questions are. It also gains reading a DSKP's cover (subject, year, language) for bulk upload, using the DSKP reading model.
- **Teacher profile.** Gains the Teacher's state and their School logo. Loses the RPH prompt's last kelas, masa and number of murid. Keeps subjects and years, and the OPR prompt's last institution and reporting teacher.
- **School logo.** An uploaded image kept with the Teacher's Folder files, outside their Storage allowance, like a Teacher's kept DSKP PDF; one per Teacher; replaced or removed from the Teacher profile.
- **My schedule.** A Teacher's Slots, each with a day of the week, start and end time, subject, year, one or more classes and an optional number of murid. Slots are versioned by the School week they take effect from, so a change applies from the current week on and past weeks keep the Slots they had.
- **Takwim.** Per school year and state group (A, B): terms with start and end dates, school holidays, and public holidays each with its states. School weeks are counted from term starts, Monday to Friday for Group B and Sunday to Thursday for Group A, skipping holiday weeks, and numbered M1 onward across the year. With no Takwim for the year, a Teacher's weeks are plain calendar weeks of their group's school days, unnumbered and with no holidays. A Teacher's state maps to its group; the Admin edits a Takwim in place, and RPHs are keyed by date, not by week number, so a correction never moves one.
- **Day off.** A date a Teacher marks; its Slots need no RPH. Kept per Teacher, private.
- **RPH.** Belongs to a Teacher and a date, with a copy of its Slot's details at the time (time, subject, year, classes, number of murid), the DSKP and the Standard Pembelajaran it was written from, each heading's text, the reflection, and when it was written and last edited. A removed Slot's RPH stays on its date.
- **Next standard.** For a Slot's classes and subject, the next Standard Pembelajaran is the one after the furthest the Teacher's RPHs for those classes and subject have reached, in the DSKP's order; with none, the DSKP's first. Several classes taught together count as one class group.
- **Weekly RPH limit.** Counts RPHs written in a School week (a write or rewrite, whatever date the RPH is for), Malaysia time, 40 with Teachers Portal Pro; 10 in all during the Teacher trial. A failed write does not count. Write my week checks the limit before it starts and writes only what fits.
- **Write my week.** Writes the week's empty Slots in the background, one AI call per RPH, and the week view shows them filling in; reuses the background-job pattern DSKP reading already uses.
- **Access.** Writing needs a running Teacher trial or Teachers Portal Pro; reading and printing one's own RPHs never ends. Uploading a DSKP stays Pro only.
- **Print.** One RPH and one week each have a print stylesheet page with the School logo on top; the browser saves it as PDF. No Word export.
- **Bulk DSKP upload.** The Admin's DSKP library takes many PDFs at once; each gets a cover reading, then waits for the Admin to confirm its subject, year and language, then is read for its standards in the background as today and left a draft.
- **Portal layout.** The Teachers Portal layout swaps its top navigation for a sidebar (closing #652), folding into a menu on a phone. Its look is designed with the impeccable skill, more colour included (#658), and approved as a mock before building.
- **Glossary.** RPH, My schedule, Slot, Takwim, School week, Day off, Weekly RPH limit and School logo are already updated; RPH prompt is retired.

## Testing Decisions

- One seam: the HTTP site, as almost every test in this repo does today: the real app over HTTP against a throwaway Postgres, with the AI replaced by the fake writer. Tests check what a Teacher or the Admin sees and can do through pages and forms, never tables or internals.
- The fake writer gains writing an RPH and reading a DSKP's cover, following how it already fakes reading a DSKP (queued replies, held replies for in-progress states, recorded requests).
- Covered: My schedule edits and their taking effect from the current week; School week numbering for Group A and B, holidays, state public holidays, Days off, and the no-Takwim fallback; Write and Write my week, the next-standard suggestion and its override, the RPH's language and Slot details; editing, reflection, copying and deleting; the Weekly RPH limit with Pro and the trial, failed writes not counting; access after the trial and Pro end; the School logo; print pages; the Takwim admin and its preview; bulk upload with cover reading and confirmation; the RPH prompt gone after release.
- Prior art: the DSKP flow tests (fake DSKP replies, held reads), the Teachers Portal Pro and trial tests, the OPR prompt tests, and the Folder DSKP tests for a kept file outside the Storage allowance.
- Not tested: how good the AI's RPH is. Abah and the client judge it on staging with the real model and a few real DSKPs before release.

## Out of Scope

- School workflow: submission deadlines, late marks, head of department, PK and principal roles, signing and locking.
- Word export of an RPH.
- The OPR prompt itself, beyond moving under the new sidebar.
- RPT (the yearly teaching plan) and any planning above the week.
- Sharing RPHs between Teachers.
- Changing Teachers Portal Pro prices, and the TEACHER99 Promo (#653), which ships apart.

## Further Notes

- Replaces the RPH half of the Teachers Portal from spec #568; ADR 0029 (Teachers share the CAVELMS account) still holds.
- Closes #652 (sidebar). Takes in #658 (more colour) for the portal only.
- Abah has downloaded many DSKPs to load with the bulk upload once it ships.
- Reference for the flow, not the look: a public eRPH demo, which Abah walked through: a year of School weeks, My schedule filled once, Slots filled per week.
