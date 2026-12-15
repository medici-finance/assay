### Fixed

- The consumer-routing Verify row of agent-execution/02 now pins the delivery merge and its first parent, requires HEAD to contain that delivery, and asserts the exact summary and every declared site. It can now pass on merged main, where the old merge-base form found an empty diff and refused, and a run against the pre-delivery tree or an unrelated commit fails instead of passing.
