# Pantry Sync

## Accounts

- [x] Sign in with an email link
  - No passwords to forget or leak.
  - [x] The link works once
  - [x] The link expires after 15 minutes
  - started: 2026-12-15
  - finished: 2026-12-17 16:00
- [x] Limit sign-in attempts
  - [x] More than five requests a minute from one address are refused
  - started: 2026-12-17 16:30
  - finished: 2026-12-18 12:15

## Sync endpoint

- [x] Store change batches per device
  - started: 2026-12-18 13:00
  - finished: 2026-12-22 15:45
- [ ] Merge concurrent edits
  - The phone app needs this before it can resolve conflicts.
  - [ ] Edits to different fields both apply
  - [ ] Edits to the same field are reported as a conflict
  - [ ] Replaying a batch twice changes nothing
  - priority: High
- [ ] Compact old change history
  - Batches older than 30 days add up. Keep the result, drop the steps.
  - [ ] A device that was offline for 40 days still syncs
- [ ] Add a health endpoint
  - [ ] Answers 200 when the database works
  - [ ] Answers 503 when it does not
