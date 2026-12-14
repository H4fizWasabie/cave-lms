# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Learners**: adults who join free, self-paced Courses, sit Exams and earn Certificates. Paying Learners also use the Lab, CaveHost and CaveText to put dashboards they made with an AI chatbot online, keep them up to date, and keep their best prompts.
- **Teachers**: Malaysian school teachers, primary and secondary, who pay for Teachers Portal Pro to get their RPH and OPR paperwork done. They often work on a phone, between classes, mostly in Malay.
- **The Admin**: Abah, who runs the site: Courses, the DSKP library, prices, Promos and payments.

## Product Purpose

One Malaysian account for learning, for putting AI-made dashboards online, and for teaching paperwork, in Malay and English. Success for a Teacher is a week of RPHs done from their timetable in minutes, in the format their school accepts.

## Positioning

For Teachers, CAVELMS writes the RPH itself from KPM's DSKP standards, carrying on from where each class left off, week by week through the Takwim: paperwork done from the Teacher's own timetable, not a blank form to fill or a prompt to paste into a chatbot (docs/adr/0035-cavelms-writes-the-rph.md).

## Operating Context

- Teachers plan by the School week of KPM's Takwim; schools require an RPH for every lesson and an OPR after programmes.
- Payments go through BCL payment forms; Promos are codes held in BCL.
- Staging (staging.cavelms.com) is where the client tries work before it goes live.

## Capabilities and Constraints

- Domain terms are defined in GLOSSARY.md and used as written: RPH, OPR, DSKP, SK, SP, Takwim, School week, Slot, murid. The Teachers Portal never calls a Teacher "Pelajar".
- Every page is in Malay and English.
- Web only; every page works at phone width.
- The Content Security Policy is `default-src 'self'`: no external hosts, fonts or scripts.

## Brand Commitments

- The CAVELMS name and logo, and its gold-and-charcoal header, stay as they are.
- The CaveText website keeps its own look and layout (ADR 0028).

## Evidence on Hand

- No testimonials, customer logos, school names or usage numbers exist; none may be invented. Demonstration data in mocks is labelled as sample data.

## Product Principles

1. The Teacher's time is the product: every step a Teacher repeats is a step CAVELMS should remember.
2. Say it in the user's words: the glossary's terms, in the user's language.
3. Never invent facts: AI output is built only from the standards, details and files the user gave.
4. Paying unlocks, never traps: a user's own work stays readable after their access ends.
