# Bug report draft for Karrot Games

For the Clicky Islands Steam discussion forum or Discord. Post it from your own account; edit freely.

---

**Demo saves transferred to the full game only ever give duplicate artifacts (artifact pool not topped up)**

**Summary:** When a demo save is used in the full game, fossils stop giving new artifacts once the demo's artifacts
have been collected. Every further fossil gives a duplicate, although the full game has 45 artifacts.

**Steps to reproduce:**

1. Play the demo and open some fossils.
2. Copy the demo save to the full game's save folder, using the full-game filename.
3. Play the full game and open fossils.

**Expected:** Full-game artifacts can be discovered.
**Actual:** Only the demo's 10 artifacts can ever be found. After that, only duplicates.

**Cause (from inspecting the save data):** `artifacts_pool` from the demo save is loaded as-is. It holds only the
demo artifacts, at the demo's weights. The pool is only generated when the key is missing, and it's never topped up
with artifacts the save doesn't know about yet.

**Suggested fix:** After loading, for every artifact that is neither in `unlocked_artifacts` nor in `artifacts_pool`,
append its normal rarity-weighted number of copies. That is a no-op for saves that started in the full game, and it
would also cover artifacts added in future updates.

The missing entries in `achievements_status` seem harmless, because the game adds them as achievements are started.

Thanks for the great game!
