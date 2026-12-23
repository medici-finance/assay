### Fixed
- `statusgen verifyflip` and `brief --check-verified` read a row's hold state from the leading word of its Result cell in more Evidence row layouts, execution witness rows included; `docs/witness-readers.md` states the rule by layout. A row that cannot be read that way refuses as could-not-check. Rows `verifyrun` writes read as before (#9653).
