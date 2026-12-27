Merge this only after #9795.

## What this changes

104 checks in 47 delivered briefs get a new command or a new condition. Some could never pass although nothing is broken, some could pass although something is, and some wait for a tool, a page or a line that has moved. None asks for less than before. No brief changes its status.

- **desk-tools/61:** its check 3 no longer fits the time that a check gets. It is split into three (3, 3b and 3c), which together still run the whole list.
- **desk-tools/25:** its check 15 ran two whole lists of planted faults and never asked whether they were caught. Now it runs the seven faults that its text names, and all seven have to be caught. A run over the whole lists takes hours.
- **desk-supervision/01, /02 and /05:** checks 10, 9 and 7 pass, but they don't prove the briefs' `consumers:` entries. A run against the delivery disproves one entry in 01, one in 02 and two in 05. Their `unmatched` lines name them, and correcting them is left for a later pull request.
- **Time limits:** check 8 of desktools-v2/10 and check 14 of desktools-v2/12 may take 45 minutes instead of 10. They ask for the same as before.
- **After the merge** each changed check counts again only once it has passed in its new wording.

The tables below name every changed check. The reason for each one is in the messages of the two commits, and in its record.

## Who approves

A changed check of a delivered brief counts only when somebody else has read it and says so in a comment. The comment holds the line below and nothing else, except the `On-behalf-of:` line that an app adds. `statusgen-lint` stays red until all 47 are there. A comment doesn't start it, so somebody runs it again after the last one.

**A person: 12 checks in 5 briefs**

| Brief | Checks | Comment on | Line |
|---|---|---|---|
| desk-tools/29 | 4, 13 | #2362 | `approve desk-tools/29 check-change efaa4f47d34e321385a61c5834a334265e52d512` |
| desk-tools/61 | 3, 3b, 3c | #6804 | `approve desk-tools/61 check-change 523ee9d66144d5fcaf25dff1216c4fe962460ec6` |
| desktools-go-git/02 | 1, 2, 5, 6 | #193 | `approve desktools-go-git/02 check-change 78af1c1f4e0a9c5539298d0aeee85c604fe5fc33` |
| desktools-v2/16 | 2 | #2240 | `approve desktools-v2/16 check-change 38a1e8002e02e9e0a9a508009f8c62eab0efa64b` |
| windows-port/01 | 1, 6 | #452 | `approve windows-port/01 check-change 306db2d1221d9578dedc8c9938f69972c92dcc8b` |

**A second agent, that made neither the change nor the work: 92 checks in 42 briefs**

<details><summary>The 42 lines</summary>

| Brief | Checks | Comment on | Line |
|---|---|---|---|
| apps-installer/01 | 2, 3, 8 | #608 | `approve apps-installer/01 check-change 179c000bbf91e36de856b84cd8805194f5330a6e` |
| apps-installer/05 | 2, 3, 4 | #620 | `approve apps-installer/05 check-change 5fe7f8de2864a06580f40d1306a6970cc035ef1e` |
| build-less-brittle/04 | 4 | #1876 | `approve build-less-brittle/04 check-change 4663aad182311aa9df981a7308885acb21b08505` |
| build-less-brittle/06 | 5 | #1879 | `approve build-less-brittle/06 check-change bbe8b51e49a8af576e5a863a84f6940ca8abcdf4` |
| build-less-brittle/10 | 7 | #1930 | `approve build-less-brittle/10 check-change 24112b6a8e4e8883f944ce40c695c3d23027b5e0` |
| build-less-brittle/11 | 12 | #2366 | `approve build-less-brittle/11 check-change 2440393f9d3bd0e6914fb8848207caf9baaa5191` |
| composability/00 | 7 | #679 | `approve composability/00 check-change 233a062c0afd7bf36dacb04f6b63f4e8c3f6d359` |
| contributor-trust/04 | 3, 12 | #1367 | `approve contributor-trust/04 check-change d0d706f255e644ad73e642b5c8c3db7667319d7c` |
| derived-board/02 | 4, 5 | #80 | `approve derived-board/02 check-change 561554aa0a8632914148ff17486680b952135538` |
| desk-containers/03 | 4 | #1025 | `approve desk-containers/03 check-change 5543fc0aca421b0f5045c25b5b142e92f475fc4e` |
| desk-containers/04 | 4, 5 | #5152 | `approve desk-containers/04 check-change 9236a5d0d7c159b00c4a0eb180a4dd5da9369816` |
| desk-supervision/01 | 4, 5, 7, 10 | #369 | `approve desk-supervision/01 check-change 266293acaecbe376b26e971e816c12a1d6b9bf1f` |
| desk-supervision/02 | 3, 4, 5, 6, 8, 9 | #450 | `approve desk-supervision/02 check-change 988f56802cada3363e186494be34e88eb680e357` |
| desk-supervision/03 | 3, 4, 5, 6, 7, 9 | #606 | `approve desk-supervision/03 check-change 0eee2913319963f598eb51731aee9d78a47123ed` |
| desk-supervision/05 | 2, 3, 4, 7 | #368 | `approve desk-supervision/05 check-change da64711b5e02189539f2537555c689e0171fdaf7` |
| desk-supervision/06 | 2, 3, 4, 5, 6, 8 | #366 | `approve desk-supervision/06 check-change ea7ee4b261d8a14fb19c84389741e00d755a0851` |
| desk-supervision/07 | 3, 5, 8 | #448 | `approve desk-supervision/07 check-change 011d752efbb8413226a80a0d1adb38eff243a558` |
| desk-supervision/16 | 5 | #1396 | `approve desk-supervision/16 check-change 9d2ebf5a88c74c71cecab6b3689a5cd14df877bd` |
| desk-tools/12 | 8 | #447 | `approve desk-tools/12 check-change 90ed27426373397fdb7e5154d2d2a9b00d848570` |
| desk-tools/24 | 10 | #1061 | `approve desk-tools/24 check-change f82f08d0b48990e66765f0d2b93c934bf4a20e26` |
| desk-tools/25 | 15 | #1055 | `approve desk-tools/25 check-change eb424173c0f05cb018e33d99f3a6426036e977d2` |
| desktools-v2/04 | 3, 4 | #1320 | `approve desktools-v2/04 check-change aa9b5897799d4de63ebc59236c6d876eb8e05170` |
| desktools-v2/09 | 3, 4 | #1851 | `approve desktools-v2/09 check-change fbebfe0759e8ec9c5d576d8cd9bd5d8f0fa7e556` |
| desktools-v2/14 | 2, 9 | #2004 | `approve desktools-v2/14 check-change d89a7af48423b04609c3c6fc12a4d4770553c328` |
| desktools-v2/69 | 3, 4, 5, 6 | #3830 | `approve desktools-v2/69 check-change 4d0b1bcd25c51be068130599a679431fe50aae27` |
| forge-gitlab/07 | 2 | #214 | `approve forge-gitlab/07 check-change acf58eaf789f83c272f8ce0826806541949a9920` |
| forge-gitlab/09 | 2 | #846 | `approve forge-gitlab/09 check-change e7a5544439936b2c70e1004e20b1f3787b236d59` |
| graph-execution/01 | 4 | #1251 | `approve graph-execution/01 check-change 0b0f83df933f15b7357776ccd49dc18f9d93ee32` |
| harness-portability/11 | 4a, 6, 7 | #417 | `approve harness-portability/11 check-change 8afcd26c2e08f6250ddd4c55bf6db43170f7ab01` |
| mistake-proofing/01 | 1 | #153 | `approve mistake-proofing/01 check-change f8316e74e5a47c5acba66fcb75c16b55d31470e3` |
| mistake-proofing/03 | 1 | #324 | `approve mistake-proofing/03 check-change abe48578803542bdbd0bf1121aef7092c55758b2` |
| mistake-proofing/04 | 4 | #325 | `approve mistake-proofing/04 check-change 772fc31fbeb409626886191c59dc24968dfa165e` |
| mistake-proofing/05 | 1, 2 | #457 | `approve mistake-proofing/05 check-change 9b1b561125ec361e2005f781c09ce2b5a4d79c62` |
| mistake-proofing/06 | 1 | #456 | `approve mistake-proofing/06 check-change 7f5806cc4d196dfdf63f80f3006dcc28077c0a01` |
| quality/01 | 7 | #119 | `approve quality/01 check-change ccb08315a54ffcfb8d29be778c3251f491ef67c7` |
| spec-routing/01 | 1, 3 | #375 | `approve spec-routing/01 check-change 0328f079703bbf9482c4033c60f1c80e13d64e40` |
| statusgen/07 | 1, 3 | #204 | `approve statusgen/07 check-change d3a197f2c98c3bf620129ec04f23de6ff7484188` |
| windows-port/02 | 2, 6 | #323 | `approve windows-port/02 check-change 812ae33116862d92ed85c374bb366c60e4f09c65` |
| windows-port/06 | 7 | #893 | `approve windows-port/06 check-change 433e3361e91b97782a68443ca724e04a355602e5` |
| windows-port/09 | 2, 10 | #1680 | `approve windows-port/09 check-change ea6cba67cd2f9845c98a1eb880c48e40897c8a4e` |
| windows-port/11 | 2, 3, 4, 5, 6, 9, 10, 11 | #1640 | `approve windows-port/11 check-change 2162e629359962341bbcdbdc82416b75c20ebbed` |
| windows-port/13 | 2 | #1507 | `approve windows-port/13 check-change 0b61307d624801dc5a4b6e16a14be45589b0aff1` |

</details>

## Claims and how you verified them

- Claim: The changed checks pass, except two that couldn't run.
  How you verified it: Ran each of the 104 once with `statusgen verifyrun`, built with #9795, and without a network: 102 pass. Ten of them were reworded late and ran on this branch. The other 94 ran on an earlier state of it that had #9795 in it; their commands and conditions are the same.
- Not run: check 4 of desk-containers/03, because it needs containers, and check 2 of desktools-v2/16, because its test starts a sandbox and the machine couldn't make one.
- Claim: No check asks for less than before.
  How you verified it: Another agent, that didn't write the changes, compared each new command and condition with the old one and with the check's text. What a check leaves out of its text stands under `unmatched`.
- Claim: The lint finds nothing new.
  How you verified it: `statusgen --lint` of v1.0.109, on this branch with the records and on `main`: no new problem. That run did not read the forge, so it says of each of the 47 briefs that its approval was not read.
- Claim: With the 47 comments the lint passes.
  How you verified it: Ran v1.0.109 on a copy of the branch against a saved copy of the forge with made-up comments: 47 problems without them, none with them.
- Claim: No brief changes its status.
  How you verified it: Compared `statusgen export` of `main` and of the branch with the records: every status and every delivery is the same.

## Automated assistance

Yes. An agent in a session of the owner wrote the changes and this text, and pushed the two commits. The worker app added the records and opened this pull request. The output was checked against CONTRIBUTING's "What must not appear" list.

## Linked issue

This is about the same kind of fault as the issue below, but fixes none of the briefs it names, so the issue stays open.

Issue: #9063
