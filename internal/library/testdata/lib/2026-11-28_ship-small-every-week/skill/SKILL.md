---
name: ship-small-every-week
description: >
  Plan and run a weekly release of a small slice of work, and turn each
  result into a written lesson. Use when a project keeps waiting for the
  right moment, a feature is too big to finish, or the user asks how to
  ship more often.
metadata:
  source: https://example.com/videos/example0001
  video_id: example0001
  speaker: sample-speaker
---

# Ship small every week

## Goal

The user ships one small slice of their stalled work this week and learns from
the result by comparing it with what they expected.

## When to use

- A feature or project has been "almost ready" for weeks.
- The user is waiting for someone's approval before starting.
- The user asks how to learn faster from what they build.

## Principles

### Shipping teaches faster than planning

- Belief: You learn faster by shipping than by thinking
- Evidence: "The best way to learn is to ship something small every single week." [00:12]
  The slide frame_00m14s shows a "WEEKLY SHIPPING LOG" table.
- Holds when: trying three designs on real users beats debating them for a month.
- Fails when: one failure is not allowed, such as medical devices.

### Permission does not come

- Belief: Whoever waits never gets a turn
- Evidence: 「nobody is coming to give it to you」 [01:05]; frame_01m10s is an empty waiting room.
- Holds when: nobody owns an improvement, so you start it yourself.
- Fails when: the permission itself matters, as with legal or safety sign-off.

## Steps

1. Cut the work to a slice that can ship within this week, and write it as one row
   of a weekly shipping log: what ships, the date, what you expect.
   Source: frame_00m14s
2. Before shipping, write down what you expect to happen.
   Source: "Failure is just data if you write down what you expected." [02:10]
3. Ship it without waiting for approval nobody owns.
   Source: 「nobody is coming to give it to you」 [01:05]
4. Next week, compare the result with what you wrote in the log, then pick the next slice.
   Source: frame_00m14s
5. Keep the slice behind a feature flag if it must not reach every user yet.
   Source: https://example.com/docs/feature-flags

## Example

The user says: "Our export feature has been almost done for six weeks."

The agent cuts it to "CSV export of the current page only", adds the log row
`2026-12-04 | CSV export, current page | expect 10 exports in the first week`,
and asks the user to ship it on Friday without waiting for sign-off.

## Pitfalls

- Shipping without a written expectation: the result teaches nothing.
  Source: "Failure is just data if you write down what you expected." [02:10]
- Waiting for permission that no one is going to give.
  Source: frame_01m10s

## Checks

- Something shipped this week, and it has a row in the log.
- Each row has an expectation written before shipping and a result written after.
