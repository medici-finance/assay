# Assay 1.0.97 scripts/assay-inbox.sh walk classifier with batch input and compact output.
def clean: gsub("\\p{Cc}"; "");
def lines: (. // "") | gsub("\r"; "") | split("\n");
def strip: sub("^[[:space:]]+"; "") | sub("[[:space:]]+$"; "");
def nonblank: map(select(test("[^[:space:]]")));
def isheading: test("^[[:space:]]*#{1,6}[[:space:]]");
def demd: gsub("\\*\\*"; "") | gsub("`"; "");
# HTML comments are cut but their line breaks are kept, so the text either side of a
# multi-line comment stays on its own line (deskkit's per-line scan reads it the same way).
def visiblelines($text):
  ($text // "") | gsub("\r"; "")
  | gsub("<!--(?<c>[\\s\\S]*?)-->"; (.c | gsub("[^\n]"; "")))
  | sub("<!--(?<c>[\\s\\S]*)$"; (.c | gsub("[^\n]"; ""))) | split("\n");
def sectionin($ls; $re):
  ($ls | to_entries | map(select(.value | test($re; "i"))) | first) as $h
  | if $h == null then []
    else ($ls[($h.key + 1):]) as $rest
      | ($rest | map(isheading) | index(true)) as $stop
      | (if $stop == null then $rest else $rest[:$stop] end)
    end;
def optionsin($ls):
  sectionin($ls; "^[[:space:]]*#{1,6}[[:space:]]*Options?\\b") | nonblank | map(strip)
  | map(select(test("^(?:[-*][[:space:]]*)?(?:\\*\\*)?[A-Da-d1-4][.)][[:space:]]")))
  | map(capture("^(?:[-*][[:space:]]*)?(?:\\*\\*)?(?<let>[A-Da-d1-4])[.)][[:space:]]*(?<txt>.+)$"))
  | .[0:4];
# The standalone marker: `(recommended)` in any case, opening the text or after one space or
# tab, and ending the text or followed by a space, a tab or one of .,;:!? (a lookahead, so
# adjacent markers each count). A match also takes a `—`/`–`/`-` separator directly before
# it when whitespace precedes that separator, so cutting it leaves no dangling dash.
# ASCII whitespace only: deskkit.decMarkerSpans implements this same grammar.
def recmark: "(?:[ \\t]+[—–-])?(?:^|[ \\t])\\(recommended\\)(?=$|[ \\t.,;:!?])";
def markcount:
  demd | clean | [scan(recmark; "i")] | length;
def exact_recommendation($opts):
  ($opts | to_entries | map(. + {markCount: (.value.txt | markcount)})) as $marked
  | ([$marked[].markCount] | add // 0) as $count
  | if $count == 1 then ($marked | map(select(.markCount == 1)) | first) else null end;
def cleanoption:
  demd | clean | strip | gsub(recmark; ""; "i") | strip;
 .roster as $roster
| $roster.ratifier as $ratifier
| $roster.apps as $apps
| $roster.trusted as $trusted
| .issues[]
| .[0] as $it
| .[1] as $draw
# A detail fetch that "succeeded" but did not return an object (a stub, or a future gh
# regression) must never crash the render — it is read exactly like a failed fetch: blind.
| (($draw | type) != "object") as $shapeBlind
| (if $shapeBlind then {} else $draw end) as $d
| ($shapeBlind or ($d.detailUnavailable // false)) as $blind
# HTML comments are the marker channel the desk tools write into issue bodies; they are not
# prose for the driver, so they never become Context.
| ((($d.body // "") | lines | map(select(test("^[[:space:]]*<!--") | not)))) as $bl
| (visiblelines($d.body)) as $optionLines
| (($d.comments // []) | map(select(.body != null))) as $cs
| (sectionin($optionLines; "^[[:space:]]*#{1,6}[[:space:]]*Options?\\b")) as $osec
| (optionsin($optionLines)) as $oraw
# One exact marker controls both display order and command authority; zero or multiple
# markers leave every option unlabelled and preserve source order.
| (exact_recommendation($oraw)) as $rec
| ($oraw | to_entries
   | sort_by(if ($rec != null) and (.key == $rec.key) then 0 else 1 end, .key)
   | map(.key as $sourceIndex | (.value.txt | cleanoption) as $txt
         | select($txt != "") | {sourceIndex:$sourceIndex, text:$txt})
   | to_entries
   | map(.key as $i | .value as $opt
         | {letter: (["A", "B", "C", "D"] | .[$i]), text: $opt.text,
            recommended: (($rec != null) and ($opt.sourceIndex == $rec.key))})
  ) as $opts
| (if ($opts | length) > 0 then $opts
   else [{letter: "A", text: "options not yet stated — desk to fill", recommended: false}]
   end) as $options
| (($opts | length) > 0) as $stated
# ------------------------------------------------------------- the screen (attention-budget/15) --
# Four classes, tested in THIS order; the first that holds on POSITIVE evidence wins,
# otherwise the item is genuine. An unread item is always genuine (rendered
# could-not-check above already) — screening never fires on the absence of evidence, and
# never on evidence written by someone the roster does not trust.

# Who wrote the BODY. Only a trusted author's body is evidence for no-fork /
# reversible-default (see resolve_roster for why the body's editor needs no second check).
| ((($d.author.login // "") | ascii_downcase)) as $bodyAuthor
| (($bodyAuthor != "") and ($trusted | any(. == $bodyAuthor))) as $bodyTrusted

# --- 1. already-ruled ----------------------------------------------------------------------
# The ANCHOR is the newest ask: the last comment by a roster App (a relay, or the options put
# again), else — when no App ever commented — the body itself, and only if the body states
# options. No anchor, no ruling. to_entries FIRST, so `.key` is the comment's ORIGINAL
# position in $cs — filtering before entering would renumber the survivors and misplace it.
| def isapp: ((. // "") | ascii_downcase) as $l
    | ($apps | any(. as $s | $l == $s or $l == ($s + "[bot]") or $l == ("app/" + $s)));
  (($cs | to_entries | map(select(.value.author.login | isapp)) | last | .key) // null) as $appAnchor
| (if $appAnchor != null then $appAnchor elif $stated then -1 else null end) as $anchor
# The letters a ruling may name: the body's own option letters AND the walk's re-lettering
# (the recommended option is promoted to A), so either reading of "B" is recognised.
| ((($oraw | map(.let | ascii_upcase)) + ($options | map(.letter))) | unique) as $offered
# A ruling is POSITIVE content, and nothing else: its first line names one offered option
# ("A", "B.", "Option C — …") or ratifies ("ratified", "I ratify", "approved"). A question,
# a refusal or a hold ("?", no/not/hold/wait/…), or a comment edited after posting, is not
# a ruling, whatever else it says.
| def isruling:
    ((.body // "") | lines | map(select(test("^[[:space:]]*<!--") | not))
      | nonblank | map(strip | demd | clean)) as $ls
    | ($ls | join(" ")) as $all
    | ($ls[0] // "") as $first
    | ([$first | capture("^(?:[Oo]ption[[:space:]]+)?(?<l>[A-D1-4])(?:$|[.)!:,]|[[:space:]]*[—–-])")]
        | first | .l?) as $letter
    | ((.includesCreatedEdit // false) == true) as $edited
    | ($all | test("\\?")) as $asks
    | ($all | test("\\b(?:no|not|don'?t|didn'?t|won'?t|hold|wait|later|undecided|unsure|pending)\\b|n't\\b"; "i")) as $negates
    | (($edited or $asks or $negates) | not)
      and ((($letter != null) and $stated and ($offered | any(. == $letter)))
           or ($first | test("^(?:i[[:space:]]+)?(?:ratif(?:y|ied)|approved?)\\b"; "i")));
  (if ($ratifier == "") or ($ratifier | test("\\[bot\\]$|^app/")) or ($anchor == null) then []
   else ($cs | to_entries | map(select(.key > $anchor))
         | map(select(((.value.author.login // "") | ascii_downcase) == $ratifier)))
   end) as $ratifierAfter
# The ratifier's LATEST word after the anchor decides: "A" followed by "actually, hold" is
# not a ruling.
| (($ratifierAfter | last | .value) // null) as $lastRatifier
| (($lastRatifier != null) and ($lastRatifier | isruling)) as $isRuled
| (if $isRuled then $lastRatifier else null end) as $rulingComment

# --- 2. no-fork ----------------------------------------------------------------------------
# An Options section that parses to ONE entry and holds no second list line, or — only when
# there is NO Options section — a fork-test block with exactly one `option:` line. A stray
# "Option:" prose line never overrides a parsed Options section.
| (($optionLines | map(select(test("^[[:space:]]*#{1,6}[[:space:]]*Options?\\b"; "i"))) | length) > 0) as $hasOptionsHeading
| ($osec | nonblank | map(strip)
   | map(select(test("^(?:[-*+][[:space:]]|(?:\\*\\*)?[A-Za-z0-9][.)])"))) | length) as $osecListLines
| ($hasOptionsHeading and (($opts | length) == 1) and ($osecListLines <= 1)) as $optionsSingle
| ($optionLines | nonblank | map(strip | demd | clean) | map(select(test("^option:"; "i"))) | length) as $forkOptionCount
| (($hasOptionsHeading | not) and ($forkOptionCount == 1)) as $forkSingle
| ($bodyTrusted and ($optionsSingle or $forkSingle)) as $isNoFork

# --- 3. reversible-default -----------------------------------------------------------------
| ($bl | nonblank | map(strip | demd | clean)) as $blc
| ($blc | map(select(test("^caught-by:"; "i"))) | .[0:1]) as $caughtByLines
| ((($caughtByLines[0] // "") | sub("^caught-by:[[:space:]]*"; ""; "i") | .[0:60])) as $caughtByValue
| ((($caughtByLines | length) > 0) and ($caughtByValue != "")
   and (($caughtByValue | test("^nothing\\b"; "i")) | not)) as $hasCaughtByNonNothing
| ($blc | map(select(test("^default:"; "i"))) | .[0:1]) as $defaultLines
| ((($defaultLines[0] // "") | sub("^default:[[:space:]]*"; ""; "i") | .[0:60])) as $defaultValue
| ((($defaultLines | length) > 0) and ($defaultValue != "")) as $hasDefaultLine
| (($blc | map(select(test("^class:"; "i"))) | length) == 0) as $noClassLine
| (($bl | join(" ") | test("\\b(one-way|irreversible)\\b"; "i")) | not) as $noOneWayTerm
| ($bodyTrusted and $hasCaughtByNonNothing and $hasDefaultLine and $noClassLine and $noOneWayTerm) as $isReversibleDefault

| (if $blind then "genuine"
   elif $isRuled then "already-ruled"
   elif $isNoFork then "no-fork"
   elif $isReversibleDefault then "reversible-default"
   else "genuine"
   end) as $class
| {url:$it.url, class:$class, trusted:$bodyTrusted, ruling:($rulingComment.url // ""),
    replied:($lastRatifier != null), choices:($opts | map(.text))}
