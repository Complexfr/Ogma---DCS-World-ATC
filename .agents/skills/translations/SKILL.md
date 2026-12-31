---
name: translations
description: Add or change a text shown in Ogma's window, guide, notifications or subtitles, in the five languages. Use when a user-visible text changes.
---

# Texts of the window

English is the default language, but the source texts in the pages and the Go code are in French:
they are the lookup keys.

1. Write the French text in the page or in the Go code.
2. Add the same text as one line of `assets/i18n/fr.txt`.
3. Add its translation on the **same line number** of `en.txt`, `de.txt`, `es.txt` and `zh.txt`.
   Keep `%s`, HTML tags and links identical.
4. Changing a French text means changing its line in `fr.txt` too, or the translations are lost.
5. `go test -run 'TestI18n|TestGuide' ./internal/app`

What ATC says on the radio is separate: English in the code, French in `assets/french.txt` and
`assets/french-tactical.txt`, first matching line wins. Try it with `go test -run TestFrench ./internal/domain/...`
