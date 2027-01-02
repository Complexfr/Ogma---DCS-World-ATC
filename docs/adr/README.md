# Decisions of architecture

Why the code is the way it is, and what keeps it that way. How to write one: [0001](0001-decision-records.md). The rules in short are
in [AGENTS.md](../../AGENTS.md).

| Record | Decision | Guard |
|---|---|---|
| [0001](0001-decision-records.md) | Write down the decisions of architecture | `check` |
| [0002](0002-layers.md) | Ports and adapters, dependencies point inwards | `check`, compiler |
| [0003](0003-components.md) | Components connected in one place | compiler, `TestResetKeepsPorts` |
| [0004](0004-lock.md) | One lock, always released | `check`, race detector |
| [0005](0005-background-work.md) | Background work belongs to Life | `check`, tests of the closing |
| [0006](0006-positions.md) | One place converts the positions | `TestPositionsListed`, `TestPositionsStay` |
| [0007](0007-pilot-transitions.md) | The pilot stays the same, each change says what it forgets | `TestChangeField` |
| [0008](0008-engine-birth.md) | Making an engine and keeping it up to date are two things | `TestShare`, `TestRenew` |
| [0009](0009-request-catalogue.md) | A catalogue of the requests | `TestIntentsAnswered`, `TestIntentNames` |
| [0010](0010-dcs-messages.md) | Each DCS message has a name | `TestMessageKind`, `TestScriptMessages` |
| [0011](0011-flight-phases.md) | The phases are documented, not enforced | every simulated flight |
| [0012](0012-model-proposes.md) | A language model proposes, the pilot confirms | `TestDoubt*`, `TestAid*` |
| [0013](0013-bridge.md) | Another program may lend its microphone, Ogma says who a message is for | `TestConcerns*`, `TestBridge*` |
| [0014](0014-utterance.md) | One sentence is one utterance, with one owner; VAIVOX may read it | `TestBridge*`, `TestClassify*`, `TestReading*` |
| [0015](0015-when-in-doubt.md) | When in doubt, ATC does not act | `TestGuarded`, `TestWeigh*`, `TestSaysYes`, `tools/weigh` |
