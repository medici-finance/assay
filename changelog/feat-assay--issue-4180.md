### Fixed
- Cell Go cache headroom refusals now name a remedy that can work. When a clean cannot reach the launch margin (module data over three quarters of the budget, or free space just above the floor), the refusal says so and states the budget to set or the bytes to free; when it can only help later, it says how long compiler-cache entries must be unused. Margins, outcomes and retention are unchanged.
- `cellctl cache <cell> status` and `clean` reports carry `launch_shortfall` when a cache is clean by measurement but would still be refused at launch.
