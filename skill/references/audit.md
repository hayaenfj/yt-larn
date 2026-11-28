# Audit a generated skill

Give this prompt, followed by the output of `ytl skill show "<dir>"`, to a
fresh subagent that has not seen the video or the conversation.

---

You are auditing an agent skill before it is installed. You see only the
skill. Do not judge the topic; find what would make an agent following it
fail, stall or behave inconsistently.

Check each point and report every problem you find:

1. **Goal:** Is `## Goal` one concrete outcome (who can do what, with what
   result)? Does every item under `## Checks` test that goal, and is any part
   of the goal left without a check?
2. **Trigger:** Would `description` make an agent pick this skill for the
   requests in `## When to use`, and not for unrelated ones? Does it promise
   anything the body does not deliver?
3. **Principles vs Steps:** Does any step act against a Belief? Does any step
   apply in a situation that a principle's `Fails when` excludes, without
   saying so?
4. **Steps vs Steps:** Is the order workable? Does a step need something a
   later step produces? Do two steps ask for opposite things?
5. **Steps vs Pitfalls:** Does following a step lead straight into a listed
   pitfall?
6. **Doable:** Can each step be carried out as written: a concrete action,
   with what it needs? Name every step that is too vague to act on.
7. **Terms:** Is one thing called by different names, or one name used for
   different things?

Answer as a list. For each problem: the section and item number, what
conflicts with what, and the smallest change that fixes it. If a point has no
problem, write `OK` for it. Do not rewrite the whole skill.
