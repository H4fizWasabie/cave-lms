---
status: accepted, amends ADR 0030 and the CaveHost spec (#536); amended by ADR 0032, which gives a page a section per shown sheet
---

# CaveHost builds its page in a Theme

CaveHost had the Learner copy a prompt into an AI chatbot and paste or upload the HTML it wrote, which read the Spreadsheet's ticked sheets. The client wants every CaveHost page to look like one of the five Themes, with no chatbot step, as ADR 0019 did for the Lab. So Cave builds a CaveHost Deployment's page itself, with the Lab's builder (ADR 0014), from the one sheet the Learner picks, and draws it in the Theme they pick, previewed as in the Lab and changeable at any time. A Sync updates it like a new Dataset updates a built Dashboard. The chatbot prompt, pasting, uploading and restoring earlier pages go.

One sheet, not several: the builder reads one table, every CaveHost Deployment on production had exactly one ticked sheet, and building several tables onto one page would be a new builder. The sheet list becomes a single choice.

Amended by ADR 0032: that claim was wrong — production had Deployments with four ticked sheets, of different subjects and columns — so a page is now one section per shown sheet, and ADR 0031's rejection of "one built section per ticked sheet" is withdrawn.

At release each existing CaveHost Deployment is built from its sheet in the first Theme, Corporate Executive, at the same link, and its uploaded pages are deleted. On production that is two pages, one the Owner's demo; the other Learner is told beforehand. ADR 0030's paragraph on deploying Learners' HTML uncleaned no longer applies to CaveHost.

Rejected: (1) keeping own pages beside built ones, as the Lab does, which leaves CaveHost pages looking unlike the Themes the client sells; (2) keeping an own page live until its owner picks a Theme, which keeps the page code for two pages; (3) one built section per ticked sheet, a new builder nobody needs yet.
