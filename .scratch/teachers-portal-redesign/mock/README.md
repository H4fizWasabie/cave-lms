# PROTOTYPE: Teachers Portal redesign mock (#664)

Throwaway. Answers "what should the new Teachers Portal look like" for #662. Sample data only; nothing saves.

Run from the repo root: `python3 .scratch/teachers-portal-redesign/mock/build.py` (from inside this folder), then
`python3 -m http.server 8077 --directory .scratch/teachers-portal-redesign/mock` and open http://localhost:8077.
`static` links to the app's real `internal/app/static`, so the header, fonts, buttons and icons are CAVELMS's own.

Pages: week (index), year, class route, RPH editor, My schedule. OPR, DSKP anda, Profil guru and Keahlian saya are placeholders.
