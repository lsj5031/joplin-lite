//go:build uicheck

package main

// runUIRules runs every rule of uicheck-rules.md over the trees of one sweep:
// the spacing, alignment, type, colour and target rules first, then the
// layout, state, motion and copy rules. A rule that cannot be measured marks
// itself unmeasured instead of guessing.
func runUIRules(trees []uiTree, tokens uiTokens, probes []uiProbe) uiRuleResult {
	res := uiRuleResult{Unmeasured: map[string]string{}}
	runUIRulesAE(trees, tokens, &res)
	runUIRulesFI(trees, tokens, &res)
	runUIRulesState(trees, tokens, probes, &res)
	return res
}
