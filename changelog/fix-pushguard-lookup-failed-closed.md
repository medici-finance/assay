### Fixed
- `deskpushguard` reports a failed PR lookup as a distinct LOOKUP-FAILED state (a loud notice and a could-not-check audit line) instead of a one-line "fail-open" notice. An unparseable or empty lookup answer is LOOKUP-FAILED too, no longer read as "no PR". The push is still allowed in that state for now; a fallback lookup path and refusing the state with exit 6 are later steps.
