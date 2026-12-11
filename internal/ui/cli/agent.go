package cli

import (
	"github.com/spf13/cobra"
)

// newOpenCodeCmd provisions only the OpenCode agent.
func newOpenCodeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "opencode",
		Short: "Provision only the OpenCode agent (configs, plugins, memory seeds, skills)",
		Long: `Provisions everything OpenCode consumes, and nothing else:

  ~/.config/opencode/opencode.json   agent/MCP/plugin config (native V2)
  ~/.config/opencode/AGENTS.md       global rules (auto-loaded every turn)
  ~/.config/opencode/SKILL-INDEX.md  skill index, consulted on demand
  ~/.config/opencode/REFERENCE.md    operating detail, consulted on demand
  ~/.config/opencode/package.json    plugin dependency declaration
  ~/.config/opencode/memory/         lessons/patterns seeds
  ~/.config/opencode/skills/         skill tree

Machine-level layers (packages, toolchains, shell/git config) stay
with 'envctl run all'.`,
		Run: func(cmd *cobra.Command, args []string) {
			PrintBanner()
			runAgentProvisioning("opencode", "OpenCode", "")
		},
	}
}
