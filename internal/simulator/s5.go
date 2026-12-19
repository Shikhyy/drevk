package simulator

import (
	"github.com/Shikhyy/drevk/internal/scenario"
)

// runS5 executes the S5 tool-delegation family using the shared local recovery
// rehearsal plus the recorded MCP tool-delegation observation. The oracle
// result comes from the deterministic S5 oracle, not a hardcoded constant.
func runS5(opts RunOptions, c scenario.Manifest, family scenario.Manifest) (*RunResult, error) {
	return runRecoveryRehearsal(opts, c, family, true)
}
