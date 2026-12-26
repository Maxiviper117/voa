---- MODULE AndroidRegistration ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES registered, factory, sessions, started, counts, refCounts, calls, refCalls, steps
vars == <<registered,factory,sessions,started,counts,refCounts,calls,refCalls,steps>>
Init == /\ registered=FALSE /\ factory=0 /\ sessions= << FALSE,FALSE >>
        /\ started= << FALSE,FALSE >> /\ counts= << 0,0 >> /\ refCounts=counts
        /\ calls=0 /\ refCalls=0 /\ steps=0
Register == /\ steps<9
            /\ (~registered \/ Mode=1)
            /\ registered'=TRUE /\ factory'=IF registered THEN 2 ELSE 1
            /\ calls'=IF Mode=2 THEN calls+1 ELSE calls
            /\ steps'=steps+1
            /\ UNCHANGED <<sessions,started,counts,refCounts,refCalls>>
Create == /\ steps<9 /\ (registered \/ Mode=3)
          /\ \E i \in 1..2:
               /\ ~sessions[i] /\ sessions'=[sessions EXCEPT ![i]=TRUE]
               /\ started'=[started EXCEPT ![i]=FALSE]
               /\ counts'=[counts EXCEPT ![i]=IF Mode=4 THEN counts[3-i] ELSE 0]
               /\ refCounts'=[refCounts EXCEPT ![i]=0]
          /\ steps'=steps+1
          /\ UNCHANGED <<registered,factory,calls,refCalls>>
Start == /\ steps<9
         /\ \E i \in 1..2:
             /\ sessions[i] /\ (~started[i] \/ Mode=5)
             /\ started'=[started EXCEPT ![i]=TRUE]
             /\ refCalls'=IF started[i] THEN refCalls ELSE refCalls+1
         /\ calls'=calls+1 /\ steps'=steps+1
         /\ UNCHANGED <<registered,factory,sessions,counts,refCounts>>
Tick == /\ steps<9
        /\ \E i \in 1..2:
            /\ started[i]
            /\ counts'=[counts EXCEPT ![(IF Mode=6 THEN 3-i ELSE i)]=@+1]
            /\ refCounts'=[refCounts EXCEPT ![i]=@+1]
        /\ steps'=steps+1
        /\ UNCHANGED <<registered,factory,sessions,started,calls,refCalls>>
Retire == /\ steps<9
          /\ \E i \in 1..2:
              /\ sessions[i]
              /\ sessions'=[sessions EXCEPT ![i]=FALSE]
              /\ started'=[started EXCEPT ![i]=FALSE]
          /\ steps'=steps+1
          /\ UNCHANGED <<registered,factory,counts,refCounts,calls,refCalls>>
Next == Register \/ Create \/ Start \/ Tick \/ Retire \/ (steps=9 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ counts=refCounts /\ calls=refCalls /\ (sessions[1] \/ sessions[2] => registered)
           /\ (registered => factory=1)
====
