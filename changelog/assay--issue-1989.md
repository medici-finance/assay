### Fixed

- The outbound check finds three things it let through. `deskdigest --post` and `deskdisposition set` now run it before they write, and take `--force-scan-override`. An e-mail address followed by `:text`, or placed in a URL as `https://user@host`, is refused unless what follows looks like a git repository: a git account name such as `git@`, a name that ends in `.git`, or an owner and a repository on a public forge. A telephone number with its area code in parentheses is refused as well.
