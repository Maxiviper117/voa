---- MODULE Effects ----
EXTENDS Naturals, Sequences, FiniteSets
CONSTANT Mode
VARIABLES nextID, staged, committed, outbox, started, finished, replaying
vars == <<nextID,staged,committed,outbox,started,finished,replaying>>
Init ==
 /\ nextID = 1
 /\ staged = 0
 /\ committed = {}
 /\ outbox = {}
 /\ started = <<>>
 /\ finished = {}
 /\ replaying = FALSE
Begin ==
 /\ staged = 0
 /\ nextID <= 3
 /\ staged' = nextID
 /\ nextID' = nextID+1
 /\ UNCHANGED <<committed,outbox,started,finished,replaying>>
Abort ==
 /\ staged # 0
 /\ staged' = 0
 /\ UNCHANGED <<nextID,committed,outbox,started,finished,replaying>>
Commit ==
 /\ staged # 0
 /\ committed' = committed \cup {staged}
 /\ outbox' = outbox \cup {staged}
 /\ staged' = 0
 /\ UNCHANGED <<nextID,started,finished,replaying>>
Launch(i) ==
 /\ i \in outbox
 /\ outbox' = outbox \ {i}
 /\ started' = Append(started,i)
 /\ UNCHANGED <<nextID,staged,committed,finished,replaying>>
LaunchEarly ==
 /\ Mode = 1
 /\ staged # 0
 /\ Len(started)<3
 /\ started' = Append(started,staged)
 /\ UNCHANGED <<nextID,staged,committed,outbox,finished,replaying>>
Finish(i) ==
 /\ i \in {started[j]: j \in 1..Len(started)}
 /\ i \notin finished
 /\ finished' = finished \cup {i}
 /\ UNCHANGED <<nextID,staged,committed,outbox,started,replaying>>
Inspect ==
 /\ ~replaying
 /\ replaying' = TRUE
 /\ outbox' = IF Mode = 2 /\ Len(started)>0 THEN outbox \cup {Head(started)} ELSE outbox
 /\ UNCHANGED <<nextID,staged,committed,started,finished>>
Resume ==
 /\ replaying
 /\ replaying' = FALSE
 /\ UNCHANGED <<nextID,staged,committed,outbox,started,finished>>
Next == Begin \/ Abort \/ Commit \/ (\E i \in outbox: Launch(i)) \/ LaunchEarly \/ (\E i \in 1..3: Finish(i)) \/ Inspect \/ Resume
Spec == Init /\ [][Next]_vars
IssuedAfterCommit == \A i \in 1..Len(started): started[i] \in committed
AtMostOnce == Cardinality({started[i]: i \in 1..Len(started)}) = Len(started)
Outstanding == committed = (outbox \cup {started[i]: i \in 1..Len(started)})
====
