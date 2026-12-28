### Fixed
- On GitLab a brief can reach `verified`. `deskread` now says of the author of every comment, change, issue and commit whether that is a person or a bot. GitLab's comments do not say it, so it comes from the account's own record, asked once per account; an account whose record cannot be read stays unknown, and unknown approves nothing.
- `deskread comments` gives GitLab's times to the millisecond, so an edit within the second counts as one, and marks an internal note with `"internal": true`. For `statusgen` an internal note never says yes; a no in one still counts.
- On GitLab a review note that approves counts only as it was posted. After an edit it is a comment; a note that rejects counts either way.
