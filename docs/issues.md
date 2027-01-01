# Issues

An issue moves through `inbox`, `ready`, `running`, `needs you` and `done` (or `dropped`).

## While an agent works

A running issue shows the checks that say when it is finished, the tests the agent ran, what it did so far, what it cost, and which issues it blocks. Write a note for the agent at any time; it reads it on its next step.

<Shot name="17-issue-running" alt="Issue in progress" />

## Waiting for an answer

When an agent is unsure it asks you one question with a recommended answer. The issue pauses until you answer.

<Shot name="10-issue-question" alt="Question" />

## Review

When every check passes, the agent submits the issue for review. Review steps are the things only you can do, such as opening the app. You approve or ask for changes. Only you can mark an issue done.

<Shot name="11-issue-review" alt="Review" />

## Description and topic

An issue has a short **why** and a **description** in markdown for the full task: goal, files to read first, what is out of scope. The issue page renders it; the pencil opens the editor. A **topic** is a label such as `guards`. Agents can fix both with `update_issue`, and reword checks with `edit_check`.

To import a task file, send it to `POST /api/import` (with a `source` path if you like). It starts with a table, then sections:

```
| id | E3 |
| --- | --- |
| title | Scenario runner |
| topic | guards |
| status | todo |
| needs | E1 |

## Goal
...
## Done when
- One check per bullet
```

Every section except "Done when" becomes the description. Importing again fills what is missing and keeps a description you edited.
