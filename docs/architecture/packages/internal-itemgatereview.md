# internal/itemgatereview

> Design: [throughput-t4b.md](../throughput-t4b.md) (D5 to D12). The decider: [internal-itemgate](internal-itemgate.md). Shadow-stage rules: [shadow-stage-contract.md](../shadow-stage-contract.md). Policy: [policy-config.md](../policy-config.md#item-gate-workflowitem_gate).

## Purpose

`internal/itemgatereview` is the triage reviewer that applies `itemgate` to each committed card. In slice 1 it only records. It writes no file, and it always approves.

## Design

- **Position.** `cmd/evolve` builds the triage reviewers with `triageReviewers`. The item gate reviewer is the last element of the chain, after the handoff judge. `core.ChainReviewers` stops at the first refusal, so the reviewer sees only a report that each earlier reviewer approved.
- **When it acts.** Only for the phase `triage`, only for a response with the verdict `PASS`, and only when at least one rule is not `off`. Another verdict gets no decision, because the report is not accepted.
- **The cards.** `triagecap.CommittedCards` reads the cards in the order of `top_n`. A `triage-decision.json` that parses and has the key `top_n` is the truth, also when the list is empty after a route. The report prose is the fallback only when the key or the file is absent. `triagecap.CapReviewer` already warns about a malformed companion, so this reviewer adds no second warning.
- **The items.** `inboxbatch.ScanOpenAndClaimed` loads the open items and the items of `processing/cycle-N`. The first item with an id backs the card. A warning of the scan goes to the log as a WARN line. When the inbox cannot be read, the reviewer prints one WARN line, records nothing and approves.
- **The decisions.** For each card, `emitSpecDecision` emits `TRIAGE_SPEC_GATE` and `emitSizeDecision` emits `TRIAGE_SIZE_GATE`. Each is a separate function, because the stage registry needs one emit site for each code. The severity is INFO for a pass and WARN for a fail. The kind is `gate.passed`. `sent_back` is always `false` in slice 1.
- **A card with no item.** The spec signal has `item_found=false` and `would_send_back=false`. The reviewer prints one WARN line. The size rule judges the card alone.

## Invariants

- **The reviewer approves in every case.** At `shadow` it changes no file. Pinned by `TestReviewer_AtShadowTwoCardsGiveTwoSpecAndTwoSizeSignalsInTopNOrderAndChangeNothing`.
- **A routed card has no decision.** Pinned by `TestReviewer_ACompanionWithAnEmptyTopNGivesNoDecisionWhateverTheProseSays`.
- **The codes are registered for the module `triage`.** The origin of the events is `Reviewer.Review`, because the signal center accepts one dot at most in an origin.
- **The fields of each emit function are the fields of its registry row.** `TestShadowSignalCarriesWouldFields` in `gateregistry` checks each field as a string literal in the function body.
