### Fixed
- The writeguard's gh output filter check no longer refuses a quoted jq object, such as `--jq '[.r[]|{a:.x,s:.state}]'`, that it reads out of step after a quote elsewhere in the call, when a `-` and a q come later in the call. A brace word is now treated as a possible filter flag only when a `-` comes first in it or right after a brace or a comma, with a q after it.
- The same check now refuses a brace range of characters that zsh expands into a filter flag, such as `{+../}qenv`, which it used to allow.
- The ambient credential and gh output filter refusals now state exactly what counts: which commands, flags and mint forms are listed reads, that a field path such as `.status` is not the word status, and which brace forms are refused without being worked out.
