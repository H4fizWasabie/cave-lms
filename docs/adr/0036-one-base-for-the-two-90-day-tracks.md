---
status: accepted
---

# One base in CAVELMS for the two 90-day tracks

The client runs two 90-day programmes, The Cave Academy (6 Core Intelligence) and ADAM 6M (Pelan Sistem V2.1, approved 2027-01-01). Both are built in CAVELMS on one base of Cohorts, Schools, roles, access control and a Change history, rather than as two sites or two sets of tables. The Cave Academy keeps its own address and look, which come later.

A role is a grant on an account (`cohort_roles`), not a kind of account: one person can be a Learner, a Trainer on one Cohort and the Admin, and removing the grant stops their access at their next request. Accounts stay in `learners` (ADR 0029). One function decides who sees what of a Cohort, and later modules call it.

The Change history stores ids and codes, never a person's name or email, and the database refuses to change or remove a line. So an account can be deleted, as the runbook does, without editing the history: its lines then say the account no longer exists.

That is not enough for pupils. When a guardian withdraws consent, the plan promises that the pupil's records go and the history keeps only that a deletion happened, but the history will hold old and new marks. So before any pupil is stored, the history needs the pupil on every line about them, and one controlled way, and no other, to remove the values from those lines.
