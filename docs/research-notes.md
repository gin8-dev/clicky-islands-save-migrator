# Save format research notes (2026-11-30)

Evidence base: 1 live save + 11 rotating backups (post-repair timeline) + 11 backups from the
pre-repair, demo-derived timeline. Game build: Godot 4.5.2.stable (from game logs).
Rounds 2 and 3 added the untouched demo save, the fresh full-version reference, the original Python
repair scripts and their outputs, and the game's own save scripts. Later rounds supersede earlier statements.

## Format

- File = `store_var` output: u32 LE payload length, then one Godot 4.x binary Variant.
- All 23 files parse completely with a structural reader (length matches, no trailing bytes).
- All 23 files share one identical root signature: an untyped-value `Dictionary[String, Variant]`
  (header `0x1001b`) with 22 keys, in this order for demo-derived saves (other saves differ; see Round 2):
  `stock_discover, islands_played, demo_finished, demo_modal_showed, time_played_in_secs,
  unlocked_skills, total_reputation, shop_available, fossils, slots, unlocked_artifacts,
  artifacts_pool, selected_artifacts_dict, tutorial_progress, finished_tutorials,
  achievements_status, max_current_achievements, _stats_history, achievements_progress,
  achievements_meta, backup_index, island_snapshot`.
- Variant types actually present anywhere: NIL, BOOL, INT (32 and 64), FLOAT (32 and 64), STRING,
  VECTOR2, VECTOR2I, DICTIONARY (untyped or builtin-typed key/value), ARRAY (builtin-typed).
  No class/script-typed containers, no objects, no packed arrays.
- Header bits: low byte = type; bit 16 = 64-bit flag for INT/FLOAT; for containers bits 16-17
  (key/element) and 18-19 (value) = typed-container kind (1 = builtin, followed by u32 type).
- `island_snapshot` is NIL when no island is active, otherwise a large nested structure (~0.8-1.1 MB).

## Mechanics established from the backup timelines

- **`artifacts_pool` is a draw bag without replacement.** Each opened fossil removes exactly one pool
  entry (8 fossils: pool 51 -> 43). Drawing an already-owned ID gives a duplicate. An empty pool
  gives only duplicates (pre-repair timeline: 12 fossils opened, pool 0, owned unchanged at 10).
- After owning all 45 artifacts, the pool still held 43 entries (22 distinct IDs, all owned).
  Repeated entries are therefore extra draws (weighting/duplicates), not "remaining unlocks".
- The prototype rule "add reference entries only for IDs absent from owned ∪ pool" is consistent
  with this model. For an exhausted demo pool, it is equivalent to "the demo bag was fully drawn,
  and the full-only artifacts' entries are still undrawn". It is idempotent on repaired saves,
  because every ID is then owned or in the pool. A natural full save never needs it, because an
  unowned ID can't have lost entries from the pool.
- **`achievements_status` is populated lazily by the game.** Values observed: 0, 1, 3. The count of
  value-1 entries matches `max_current_achievements` (3), so 1 is most likely "currently active".
  The game itself appended `the_metropolitan`, `everything_must_go` and `jackpot` (29 -> 32) to the
  demo-derived save. Key order in the live save also suggests it appended `country_road` and
  `all_you_can_eat` itself (32 -> 34) before the repair appended the other 11.
  Several of the "missing" achievements later unlocked on Steam (log). Round 3 confirms from the game's
  scripts that the missing entries are harmless.
- **`total_reputation` and `fossils` are spendable**, so they can decrease (71157 -> 12757 between
  consecutive backups). `time_played_in_secs` and `islands_played` increase monotonically, so they
  are the usable recency/progress indicators.
- **Rotating backups are a ring buffer keyed by `backup_index`.** The slot number does not indicate
  recency. The live file is byte-identical to the newest backup except for `backup_index`
  (incremented). Installing an older save restores an older `backup_index`. The game then
  overwrites ring slots that may hold newer progress, so the whole `saves_backup` folder must be
  snapshotted before any install or rollback.
- Filename prefix = SteamID64 = `76561197960265728 + accountid` from `steam_autocloud.vdf`
  (Steam Auto-Cloud is active for the `saves` folder). `_1_0_0` likely a save-schema version.

## Round 2 findings (fresh reference, demo save, repair history)

- Fresh full reference (`fresh.bin`, 130 s played): pool 210 entries / 45 IDs, multiplicities
  {10: 10 IDs, 5: 15 IDs, 2: 15 IDs, 1: 5 IDs}, stored grouped and alphabetically sorted;
  45 achievements, all 0; root has 22 keys but in a **different order** from demo-derived saves.
  The root key order is therefore not part of the schema; look keys up by name.
- Demo saves live in `%APPDATA%\Karrot Games\Clicky Islands Demo\saves\<SteamID64>_demo_save_game_1_0_0.bin`.
  The demo root has 18 keys and lacks `achievements_progress`, `achievements_meta`, `backup_index`,
  `island_snapshot`. Demo-derived full saves have exactly the demo's 18 keys in demo order, plus those 4
  appended, so the full game accepted the demo layout and added the missing keys itself.
- The demo uses **entirely different achievement IDs** (15 entries, e.g. `buildings_achievement`,
  `roads_achievement`), none of which exist among the full game's 45. The demo-derived full saves contain
  only full-game IDs, so the full game evidently dropped or replaced the demo IDs on load. That fits the
  lazy-population model.
- The demo save (8.8 h, 5 owned, pool 21 entries of the 10 demo IDs) is consistent with being the source
  of the transfer. Later in the full game the player drew the remaining 21 entries, got the other 5 demo
  artifacts, and then only duplicates. The demo bag's original multiplicities can't be recovered.
- Golden tests: the structural algorithm (pool: append reference entries for IDs absent from
  owned ∪ pool; achievements: append missing reference keys with default values, existing first) reproduces
  `original.bin -> repaired.bin` and `before_achievements_..._154755.bin -> achievements_repaired.bin`
  **byte for byte**, and is a no-op on repaired and progressed saves. It also leaves every untouched
  root value byte-identical.
- Applied to the raw demo save, pool only: 21 demo entries kept, plus 163 = 184 entries, 45 IDs.
- Game install: `Clicky Islands.exe` (Godot 4.5.2, PCK v3). Scripts are compiled `.gdc`
  (e.g. `res://globals/save_manager/save_manager.gdc`).

## Round 3: behaviour confirmed from the game's own scripts (full game 1.2.0)

Decoded locally from the installed game's compiled scripts, for interoperability research only. No game
code is stored in this repository; the following are our conclusions.

- **Save I/O**: `store_var(Dictionary)` to `user://saves/<steam_id>_full_save_game_1_0_0.bin`
  (`non_steam` if Steam is not initialised). The demo build uses `..._demo_save_game_1_0_0.bin` (in the demo's own
  user dir). Each save first writes a backup to slot `backup_index` and then increments the index (wrapping after 10).
  Resetting the game writes `..._backup_reset_<YYYY-MM-DD-HH-MM-SS>.bin` to `saves_backup`. There's no migration or
  versioning logic. Every subsystem reads its fields with `get(key, default)`, so missing keys are tolerated.
- **Artifact pool, root cause of the bug**: the pool is generated only when the save has no `artifacts_pool` key.
  Copies per artifact depend on rarity: full game Common 10 / Rare 5 / Epic 2 / Legendary 1, over all artifacts. The demo
  uses Common 5 / Rare 3 / Epic 2 / Legendary 1, over demo artifacts only. A loaded pool is used as-is. It's regenerated
  only if it contains an ID the game doesn't know, and never topped up with new content. Drawing shuffles the pool and pops
  one entry. An empty pool gives a random already-owned artifact (a duplicate).
  - The demo bag for the 10 demo artifacts had 29 entries; the full bag has 47 for the same IDs. The chosen rule (add
    entries only for IDs that are neither owned nor in the pool) therefore gives slightly fewer duplicate draws than a
    natural full-game run would.
- **Achievements**: status enum 0 NotStarted, 1 InProgress, 2 Failed, 3 Finished. The full list comes from the game's
  resources, not the save. On load the saved dict is used as-is and unknown IDs (e.g. demo achievements) are erased.
  The achievements UI iterates the full resource list and treats a missing entry as NotStarted. Starting an achievement
  adds its entry. **Missing entries have no functional effect, so the achievement "repair" is unnecessary.**
  Finished achievements are re-synced to Steam on load.
- **Direct demo import**: the full game accepts a demo-layout save (missing keys fall back to defaults, demo
  achievements are dropped). The only defect is the verbatim demo pool, so import = copy and rename + pool repair.
