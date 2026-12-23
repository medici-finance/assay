### Fixed

- The consumer-routing Verify row of agent-execution/07 now names the delivery merge and its first parent, requires HEAD to contain that delivery and two delivered files, and asserts the exact summary and every declared site. The old merge-base form found an empty diff on merged main and could not be graded there. The amended row takes effect only after a maintainer approves it as an acceptance transition.
