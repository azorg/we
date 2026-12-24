Command coveragegate verifies Go statement coverage against the hard minimum
(80% by default) and the ratchet baseline. Every package must reach the
threshold unless it is registered in the baseline together with a technical
debt ID; baseline entries may only improve and must be removed once the package
reaches the threshold.
