# Architecture v3 and the Go runtime

Run `bash model/architecture-v3/verify.sh` with npm tla 0.0.24 on PATH.
Set LOG_DIR outside the checkout for full traces. Compare the output to
results-v24.txt. Also run `bash model/verify-program.sh` for the scheduler
and template refinements. The addendum and results are original design
artifacts. The following mapping describes the implementation.

| Model and bounds | Concrete actions and regression tests |
| --- | --- |
| Requests, three requests, two epochs | scheduler.issue and accept use monotonically unique IDs and live mount ownership instead of resetting generation numbers. TestLatestABA and TestRapidInputAndRemount cover late events. |
| Publish, three commits, two snapshots in flight | actor.transition stages selectors, view and Mailbox.Stage before publication. The renderer takes the latest revision. TestStageBeforeBatch, TestCommitFaultAndReplay and TestTemplateInvalidatesStructureWithLabel cover faults and coherence. |
| Scope, two lifetimes, three changes and two messages | reconcile and accept compare listener identity and owner. TestSubscriptionReplacementAndRetirement and TestReplayEviction cover replacement and inert previews. |
| Effects, three IDs | transition issues after publish. TestCommitFaultAndReplay checks mailbox visibility on service entry. TestNoQueuedStartUntilOwnerCommit checks the successor. The model assumes admission. Go additionally handles bounded rejection. |
| Features, two children, two generations, two sends | Tree.Dispose, Route and Lift validate ancestry. TestAncestryAndCommittedFacts checks committed parent delivery after child disposal. |
| Ingress, two workers and one slot per lane | worker send, receive and actor.close retire results on cancellation. TestBlockedProducerShutdown and TestNativeActor exercise the capacity-one case. A canceled producer can leave an unread result on an abandoned channel. The actor never admits it after shutdown. |
| Progress, two completions and continuously refillable input | receive alternates preference. TestFairUnderSustainedInput and TestActorCapacityOne cover progress. Weak fairness assumes scheduled workers and a returning reducer. Parent facts add a separate bounded turn in Go. |
| SaveOutcome, one logical operation with two attempts | Workspace detail and store.persist separate request identity from ledger identity. TestLostAckAndIdempotentRetry reopens the file and rejects conflicting data. The local store serializes a single writer. Multi-process transactional storage and arbitrary remote cancellation are outside this test. |

Run `go test -race ./app ./cmd/workspace`. To include TestNativeActor set
VOA_ACTOR_NATIVE to cpu or gpu and use `-tags=sdl3gpu,blend2d` with native
dependencies installed. Its gated trace fills both slots, advances a motion
track on the render thread, then either resumes with a remount and duplicate
terminal or cancels with two returning workers. The eight bounded searches
are independent and do not prove the implementation.
