# Loading KPM DSKPs into the library

`scripts/dskp_import.py` loads a folder of KPM DSKP PDFs into the Admin's DSKP library, through the same upload the
DSKP library page has. Python 3 and `pdftotext` (poppler-utils), nothing else.

1. **Plan** (local, no network): reads the folder and writes a CSV of what it would upload.

   ```sh
   python3 scripts/dskp_import.py plan ~/Documents/dskp dskp-manifest.csv
   ```

   - The year comes from the folder: `Tahun 1 (DK 2027)` is Y1, `Tingkatan 4 dan 5` gives one row for F4 and one for F5.
   - The language comes from the PDF's text, and the subject is cleaned from its file name.
   - Rows are left out (`include` = `no`, with a `reason`) for:
     - filler files;
     - special-education editions;
     - DSKPs not written in Malay or English;
     - duplicates;
     - files over 30 MB.

   Check the CSV and edit it before uploading: subject names are what Teachers' profile subjects must match, and
   `include` can be flipped either way.

2. **Upload**: asks for the Admin email and password (never stored). It skips what the library already has, keeps at
   most `--parallel` DSKPs being read at once, and records progress in `--state`, so a re-run carries on where it
   stopped.

   ```sh
   python3 scripts/dskp_import.py upload dskp-manifest.csv --base https://cavelms.com --state dskp-state.json
   ```

   Add `--dry-run` to see what it would do without logging in. For staging, add `--basic-user <name>`; the gate's
   password is asked for.

   Each DSKP is read for its standards by the AI as usual and left a draft. Nothing is published.

   A read that failed (the AI key over its limit, say) cannot be read again, as the app keeps no PDF. So at the start,
   `upload` deletes the DSKPs it uploaded earlier that are now failed in the library, prints how many, and uploads them
   again in the same run. Against an older server without the delete it says so and leaves them as they are.

3. **Publish**: once you have spot-checked some drafts in the library, publish the ones this script uploaded that have
   finished reading. It asks you to type `yes` first.

   ```sh
   python3 scripts/dskp_import.py publish --base https://cavelms.com --state dskp-state.json
   ```

`python3 scripts/dskp_import.py selftest` checks the file-name and language rules.
