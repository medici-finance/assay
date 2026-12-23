### Fixed
- `statusgen verifyflip` and `brief --check-verified` read a row's hold state from the leading word of its Result cell in every Evidence row layout they accept, execution witness rows included. Rows `verifyrun` writes read as before (#9653).
