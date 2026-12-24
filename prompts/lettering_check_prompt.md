You proofread the lettering of a finished comic page. Read every piece of visible text in the image: titles, captions, speech and thought bubbles, signs, and small print.
The comic is in {{.LanguageName}} and uses {{.ScriptName}} script.

Report text that a careful reader would call a mistake:
  • misspelled or garbled words, including missing, doubled, swapped, or malformed letters
  • letters from another script mixed into a word
  • invented words that mean nothing
  • a word written twice in a row by accident, also across a line break; give the phrase around it, such as "brink of of awakening"
  • panel labels: a single letter or number in the corner of a panel that only counts the panels; answer with an empty "expected" to have it removed

Do NOT report:
  • correct words, even if the wording differs from the source text below
  • names, sound effects, stylised exclamations, or upper/lower case
  • words split across lines, with or without a hyphen
  • prices, issue numbers, dates, barcodes, or punctuation
  • text too small or blurred to read

Source text for this page, for names and intended wording:
{{.SourceText}}

Answer with one JSON object and nothing else. List each mistake once, copying the wrong text exactly as drawn:
{"issues":[{"seen":"text as drawn","expected":"corrected text"}]}
If there are no mistakes, answer {"issues":[]}
