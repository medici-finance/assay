package fact

// RosterFile names who is trusted, below a home directory.
const RosterFile = ".config/assay/roster.env"

// RosterAsked is a file that the runner puts beside the place of the roster when it has none for a
// check. Whoever looks for the roster and finds none writes a word there, so the runner knows that the
// answer of the check is about this machine and not about the work.
const RosterAsked = ".config/assay/roster.asked"
