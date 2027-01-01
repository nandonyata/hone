---
name: add-topic
description: Review Hone's coverage and propose original challenges for any programming language, database, or specific topic. Use for requests like "add topics for Go", "add topics for Go channels", or "add topics for PostgreSQL".
---

# Add a topic to Hone

## Research and compare

1. Find the latest official documentation, tutorials, and reference for the named language or database. For broad requests, map its documented topics; for specific requests, map the topic and important subtopics. Include relevant testing techniques, idioms, and common patterns. Link to the specific official pages used. Note when a feature in the latest docs is newer than Hone's current track runtime.
2. Read `AGENTS.md` and the relevant `tracks/<id>/track.json`. Inspect instructions, examples, grading cases, and the adapter or test fixtures as needed. A concept is covered when a challenge actually exercises it; a mention in a title or description is not enough. If no track exists, say so and treat its topics as uncovered.
3. Compare by learning objective and behavior, even when the names differ. Use Hone's levels: Basic (fundamentals), Intermediate (combining concepts), Advanced (complex behavior and trade-offs), and Beyond (specialized or substantial real-world tasks).

## Propose and wait

- **Language or database named:** Show uncovered topics and missing parts of partially covered topics, grouped by level. Include official source links and ask which topics to add.
- **Specific topic, not covered:** Propose original challenges with a level and what each would test.
- **Specific topic, partly covered:** Name the existing challenges and what they exercise. Propose challenges only for the gaps.
- **Specific topic, fully covered:** Name the challenges that cover it. Ask whether to add distinct practice variations or leave it as is.

Use the user's question/approval tool when available. The initial request is not approval to edit. Do not create or modify any project files until the user approves specific additions. If an addition needs a new track, adapter change, or runtime upgrade, include that work in the proposal and get approval for it.

## Implement and verify approved additions

1. Follow the existing manifest and adapter format. Add a unique ID, title, concept, level, original instructions, starter code or SQL, public examples and grading cases, and hidden checks. Write fresh tasks and test data; use documentation for facts, without copying its exercises or solutions. Recheck for duplicate learning objectives and test scenarios.
2. Add a reference solution and a plausible incorrect solution to `internal/runner/runner_test.go` under the matching `track/challenge` key. Choose a wrong solution that runs but fails a meaningful check. Keep reference solutions and grading fixtures out of the public API. If a catalog test asserts the old challenge count, update the expectation for the approved additions.
3. Run `go test ./...` and verify both solutions through `TestChallengeSolutions` with `HONE_TEST_RUNTIME=runsc`, using the correct track image. If gVisor is unavailable, the checked-in fixtures may be tested with `HONE_TEST_RUNTIME=runc`; say explicitly that this did not verify gVisor. Do not claim that a skipped check passed or change the live worker to use `runc`.
4. Summarize what was added by level, the grading results, and which topics or subtopics are still missing.
