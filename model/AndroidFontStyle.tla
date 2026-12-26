---- MODULE AndroidFontStyle ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
\* Style tokens stand for distinct normalized family/axis vectors.
VARIABLES pending,request,face,familyOK,tableOK,axesOK,ids,refIDs,runs,refRuns,steps
vars == <<pending,request,face,familyOK,tableOK,axesOK,ids,refIDs,runs,refRuns,steps>>
Init == /\ pending=FALSE /\ request=0 /\ face=0 /\ familyOK=FALSE /\ tableOK=FALSE /\ axesOK=FALSE
        /\ ids={} /\ refIDs={} /\ runs={} /\ refRuns={} /\ steps=0
Stage == /\ steps<8 /\ ~pending
         /\ \E k \in 1..3:
             /\ request'=k /\ face'=IF Mode=1 /\ k=2 THEN 1 ELSE k
         /\ familyOK' \in BOOLEAN /\ tableOK' \in BOOLEAN /\ axesOK' \in BOOLEAN
         /\ pending'=TRUE /\ steps'=steps+1
         /\ UNCHANGED <<ids,refIDs,runs,refRuns>>
Finish == /\ steps<8 /\ pending
          /\ LET good == familyOK /\ tableOK /\ axesOK
                  accept == (familyOK \/ Mode=4) /\ (tableOK \/ Mode=2) /\ (axesOK \/ Mode=3)
                  entry == << (IF Mode=6 THEN 1 ELSE request),face >>
             IN /\ ids'=IF accept \/ Mode=5 THEN ids \cup {face} ELSE ids
                /\ refIDs'=IF good THEN refIDs \cup {request} ELSE refIDs
                /\ runs'=IF accept THEN runs \cup {entry} ELSE runs
                /\ refRuns'=IF good THEN refRuns \cup {<<request,request>>} ELSE refRuns
          /\ pending'=FALSE /\ steps'=steps+1
          /\ UNCHANGED <<request,face,familyOK,tableOK,axesOK>>
Evict == /\ steps<8 /\ runs#{} /\ runs'={} /\ refRuns'={}
         /\ steps'=steps+1 /\ UNCHANGED <<pending,request,face,familyOK,tableOK,axesOK,ids,refIDs>>
Next == Stage \/ Finish \/ Evict \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ ids=refIDs /\ runs=refRuns
           /\ \A pair \in runs: pair[1]=pair[2] /\ pair[2] \in ids
====
