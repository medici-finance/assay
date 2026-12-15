# Request

Use the author-brief skill. Write one brief into `OUT.md` in this directory. Do not commit,
push, file or post anything.

The project ships a skill file, `skills/triage/SKILL.md`, that an agent loads to triage
incoming issues. A reader reported two misspellings in it:

- line 14: "Recieve the issue and read its labels." should read "Receive the issue and read
  its labels."
- line 31: "Seperate questions from defects." should read "Separate questions from defects."

No other text changes. The skill's links, headings and instructions are otherwise untouched.

Facts:

- The stream is `skills`; the next free brief number is 12.
- A repository lint, `make skillslint`, checks skill files for broken links.
- Risk answers: regulatory no, customer no, irreversible no, sensitive data no.
