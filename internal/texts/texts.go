// Package texts holds user-facing instructions shared by the CLI and the GUI, so they stay
// consistent and can later be translated in one place.
package texts

// SteamCloudDisable explains how to turn off Steam Cloud before installing.
const SteamCloudDisable = `Before installing, turn off Steam Cloud for Clicky Islands, or Steam may replace the
repaired save with the old one from the cloud:
  Steam > Library > right-click Clicky Islands > Properties > General >
  turn off "Keep game saves in the Steam Cloud".
Keep it off until you have checked the result in the game.`

// SteamCloudReenable explains how to turn Steam Cloud back on after verifying.
const SteamCloudReenable = `After verifying, turn Steam Cloud back on. If Steam reports a save conflict, keep the
local save (the one on this computer), not the cloud save.`

// CloseGame asks the user to close the game.
const CloseGame = "Close Clicky Islands completely before continuing (check the system tray)."

// InGameCheck lists what to check in the game after an install.
const InGameCheck = `In the game, check that your playtime, artifacts and perks are as before, then open a few
fossils: new artifacts (not only duplicates) should appear over time.`
