# Pantry

## Recipe library

- [x] Store recipes on the device
  - Recipes are the whole point of the app, so they have to be there without a network.
  - [x] Recipes survive an app restart
  - [x] 500 recipes open in under a second
  - started: 2026-12-14
  - finished: 2026-12-16 10:20
- [x] Import a recipe from a shared link
  - Most recipes arrive as a link from a friend or a website.
  - [x] A link to a recipe page becomes a recipe
  - [x] A link that is not a recipe shows a clear message
  - started: 2026-12-16 13:00
  - finished: 2026-12-18 14:05
- [x] Add photos to recipes
  - priority: Low
  - [x] A photo can be taken or picked from the gallery
  - started: 2026-12-18 15:30
  - finished: 2026-12-21 17:40
- [x] Tag recipes and filter by tag
  - [x] A recipe can have several tags
  - [x] The list filters by one tag
  - started: 2026-12-21 18:00
  - finished: 2026-12-22 09:30

## Offline sync

- [x] Detect when the phone goes offline
  - started: 2026-12-22 10:00
  - finished: 2026-12-23 11:00
- [ ] Queue changes while offline
  - Edits made without a network must not be lost, and must reach the server in the order they were made.
  - [ ] Saving works in airplane mode
  - [ ] Changes sync in order when back online
  - [ ] The queue survives an app restart
  - priority: High
- [ ] Resolve sync conflicts
  - Two phones edit the same recipe while offline. The person should never lose text without being told.
  - [ ] The newest edit wins for single fields
  - [ ] Both versions are kept when text differs
  - blocked by: Queue changes while offline
  - priority: High
- [ ] Show sync status in the header
  - [ ] Shows "Offline", "Syncing" or "Up to date"
  - blocked by: Queue changes while offline
- [ ] Sync recipe photos on Wi-Fi only
  - priority: Low
  - [ ] Photos wait for Wi-Fi unless the person chooses otherwise
  - blocked by: Resolve sync conflicts

## Public beta

- [?] Build the invite screen
  - Ten friends get the beta. They need a simple way in.
  - review step: Open the app and send yourself an invite
  - review step: Check the link opens on a phone
  - started: 2026-12-28
  - finished: 2026-12-29 11:00
- [ ] Add a privacy page
  - The store asks for one, and friends will ask what happens to their recipes.
  - [ ] The page opens from Settings
  - [ ] The text says what is stored and where
  - priority: High
- [ ] Write release notes
  - blocked by: Build the invite screen
- [ ] Set up crash reporting
  - We will not know what breaks for the friends without it.
  - [ ] A test crash shows up in the dashboard
  - [ ] No recipe text is sent with a report
- [ ] Build the onboarding tour
  - priority: Low
  - blocked by: Add a privacy page

## Shopping list

- [ ] Turn a recipe into a shopping list
  - priority: High
  - [ ] Ingredients are added with their amounts
  - [ ] Items already on the list are merged
- [ ] Group shopping items by aisle
  - blocked by: Turn a recipe into a shopping list
- [ ] Share a shopping list as text
  - [ ] The share sheet opens with one item per line
- [ ] Remember items that were checked off
  - priority: Low
