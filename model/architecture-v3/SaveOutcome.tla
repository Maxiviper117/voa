---- MODULE SaveOutcome ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES attempt, phase, writes, pending, applied, replies, lost, uncertain, cancelled
vars == <<attempt,phase,writes,pending,applied,replies,lost,uncertain,cancelled>>
Init ==
 /\ attempt = 0
 /\ phase = "ready"
 /\ writes = 0
 /\ pending = {}
 /\ applied = {}
 /\ replies = {}
 /\ lost = {}
 /\ uncertain = FALSE
 /\ cancelled = FALSE
Start ==
 /\ phase = "ready"
 /\ phase' = IF Mode = 2 THEN "saved" ELSE "inflight"
 /\ attempt' = 1
 /\ pending' = {1}
 /\ UNCHANGED <<writes,applied,replies,lost,uncertain,cancelled>>
ServerApply(i) ==
 /\ i \in pending
 /\ pending' = pending \ {i}
 /\ applied' = applied \cup {i}
 /\ replies' = replies \cup {i}
 /\ writes' = IF writes = 0 \/ Mode = 1 THEN writes+1 ELSE writes
 /\ UNCHANGED <<attempt,phase,lost,uncertain,cancelled>>
Deliver(i) ==
 /\ i \in replies
 /\ replies' = replies \ {i}
 /\ LET current == i = attempt /\ phase = "inflight"
    IN /\ phase' = IF current THEN "saved" ELSE phase
       /\ uncertain' = IF current THEN FALSE ELSE uncertain
 /\ UNCHANGED <<attempt,writes,pending,applied,lost,cancelled>>
Lose(i) ==
 /\ i \in replies
 /\ replies' = replies \ {i}
 /\ lost' = lost \cup {i}
 /\ UNCHANGED <<attempt,phase,writes,pending,applied,uncertain,cancelled>>
Timeout ==
 /\ phase = "inflight"
 /\ phase' = "unknown"
 /\ uncertain' = TRUE
 /\ UNCHANGED <<attempt,writes,pending,applied,replies,lost,cancelled>>
Cancel ==
 /\ phase = "inflight"
 /\ phase' = IF Mode = 3 THEN "failed" ELSE "unknown"
 /\ uncertain' = TRUE
 /\ cancelled' = TRUE
 /\ UNCHANGED <<attempt,writes,pending,applied,replies,lost>>
Retry ==
 /\ phase = "unknown"
 /\ attempt < 2
 /\ attempt' = attempt+1
 /\ pending' = pending \cup {attempt+1}
 /\ phase' = "inflight"
 /\ UNCHANGED <<writes,applied,replies,lost,uncertain,cancelled>>
Reconcile ==
 /\ phase = "unknown"
 /\ writes > 0
 /\ phase' = "saved"
 /\ uncertain' = FALSE
 /\ UNCHANGED <<attempt,writes,pending,applied,replies,lost,cancelled>>
Next == Start \/ (\E i \in 1..2: ServerApply(i) \/ Deliver(i) \/ Lose(i)) \/ Timeout \/ Cancel \/ Retry \/ Reconcile
Spec == Init /\ [][Next]_vars
AtMostOneWrite == writes <= 1
HonestSuccess == phase = "saved" => writes = 1
HonestUnknown == uncertain => phase # "failed"
====
