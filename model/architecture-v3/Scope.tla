---- MODULE Scope ----
EXTENDS Naturals, Sequences
CONSTANT Mode
VARIABLES live, lifetime, key, wanted, active, queue, applied, preview, issued, bad
vars == <<live,lifetime,key,wanted,active,queue,applied,preview,issued,bad>>
None == <<0,0,0>>
Init ==
 /\ live = TRUE
 /\ lifetime = 1
 /\ key = 0
 /\ wanted = 0
 /\ active = None
 /\ queue = <<>>
 /\ applied = 0
 /\ preview = FALSE
 /\ issued = 0
 /\ bad = FALSE
Reconcile(k) ==
 /\ live
 /\ k \in 0..2
 /\ k # wanted
 /\ key < 3
 /\ wanted' = k
 /\ key' = key+1
 /\ active' = IF k = 0 THEN None ELSE <<lifetime,key+1,k>>
 /\ UNCHANGED <<live,lifetime,queue,applied,preview,issued,bad>>
Emit ==
 /\ active # None
 /\ Len(queue) < 2
 /\ queue' = Append(queue,active)
 /\ UNCHANGED <<live,lifetime,key,wanted,active,applied,preview,issued,bad>>
Receive ==
 /\ Len(queue) > 0
 /\ LET e == Head(queue)
        correct == live /\ active # None /\ e = active
        accept == IF Mode = 1 THEN live /\ active # None /\ e[3] = wanted ELSE correct
    IN /\ bad' = (bad \/ (accept /\ ~correct))
       /\ applied' = IF accept THEN 1-applied ELSE applied
 /\ queue' = Tail(queue)
 /\ UNCHANGED <<live,lifetime,key,wanted,active,preview,issued>>
Dispose ==
 /\ live
 /\ live' = FALSE
 /\ active' = IF Mode = 2 THEN active ELSE None
 /\ wanted' = 0
 /\ UNCHANGED <<lifetime,key,queue,applied,preview,issued,bad>>
Mount ==
 /\ ~live
 /\ lifetime < 2
 /\ live' = TRUE
 /\ lifetime' = lifetime+1
 /\ key' = 0
 /\ wanted' = 0
 /\ active' = None
 /\ UNCHANGED <<queue,applied,preview,issued,bad>>
Inspect ==
 /\ ~preview
 /\ preview' = TRUE
 /\ issued' = IF Mode = 3 THEN issued+1 ELSE issued
 /\ UNCHANGED <<live,lifetime,key,wanted,active,queue,applied,bad>>
Resume ==
 /\ preview
 /\ preview' = FALSE
 /\ UNCHANGED <<live,lifetime,key,wanted,active,queue,applied,issued,bad>>
Next == (\E k \in 0..2: Reconcile(k)) \/ Emit \/ Receive \/ Dispose \/ Mount \/ Inspect \/ Resume
Spec == Init /\ [][Next]_vars
FreshEvents == ~bad
Scoped == IF live /\ wanted # 0 THEN active = <<lifetime,key,wanted>> ELSE active = None
ReplayPure == issued = 0
====
