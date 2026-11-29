---
status: accepted, amends ADR 0031
---

# A CaveHost page is one section per shown sheet

ADR 0031 built a CaveHost page from one picked sheet, on the grounds that "every CaveHost Deployment on production had exactly one ticked sheet", and rejected one built section per sheet as "a new builder nobody needs yet". The first claim was false: on production, three of one Learner's Deployments had four ticked sheets each, two of them confirmed, and a fourth sheet waiting. The second claim does not hold either: those sheets are different subjects with different columns and titles, so no single table could ever hold them.

So a page is a list of sections, one per sheet the Learner shows, in sheet order, each drawn in the Deployment's one Theme under the sheet's own name. Showing a sheet adds its section; hiding it takes the section off the page and drops that sheet's Clean-up, Recipe and rows. Each section keeps the blocks the Lab's builder made from its own table (ADR 0014), its own rows address, and its own Sync.

What stays from ADR 0031: Cave builds the page, there is no chatbot prompt, paste or upload, there are no earlier pages, the page is drawn in one of the five Themes, and each existing Deployment is built in Corporate Executive at the same link.

Rejected: (1) joining same-column sheets into one section, the Lab's combine — the sheets that prompted this are not alike, and a join is a second rule to explain; add it later if Learners ask; (2) keeping the one-sheet page and telling Learners to merge their tabs in Google Sheets, which loses the sections they already have and makes Cave the wrong tool for a workbook split by month or branch.
