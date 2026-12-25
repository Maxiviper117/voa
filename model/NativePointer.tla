---- MODULE NativePointer ----
EXTENDS Naturals, FiniteSets, Sequences
CONSTANT Mode
Ids == {1,2}
VARIABLES held, primary, count, out, releases, cancels, mismatch
vars == <<held,primary,count,out,releases,cancels,mismatch>>
Init == /\ held={} /\ primary=0 /\ count=0 /\ out=0
        /\ releases=0 /\ cancels=0 /\ mismatch=FALSE
Active == count<6
Down(i) == /\ Active /\ i \in Ids \ held
           /\ held'=held \cup {i}
           /\ primary'=IF primary=0 THEN i ELSE primary
           /\ count'=count+1 /\ out'=out+1
           /\ UNCHANGED <<releases,cancels,mismatch>>
Up(i) == /\ Active /\ i \in Ids
         /\ held'=held \ {i}
         /\ primary'=IF primary=i THEN (IF Mode=2 /\ Cardinality(held)>1 THEN CHOOSE j \in held \ {i}:TRUE ELSE 0) ELSE primary
         /\ count'=count+1
         /\ out'=IF i \in held \/ Mode=1 THEN out+1 ELSE out
         /\ releases'=IF i \in held THEN releases+1 ELSE releases
         /\ mismatch'=(mismatch \/ (i \notin held /\ Mode=1) \/ (primary=i /\ primary' # 0))
         /\ UNCHANGED cancels
Cancel(i) == /\ Active /\ i \in Ids
             /\ held'=held \ {i} /\ primary'=IF primary=i THEN 0 ELSE primary
             /\ count'=count+1 /\ out'=IF i \in held \/ Mode=3 THEN out+1 ELSE out
             /\ cancels'=IF i \in held THEN cancels+1 ELSE cancels
             /\ mismatch'=(mismatch \/ (i \notin held /\ Mode=3))
             /\ UNCHANGED releases
Move(i) == /\ Active /\ i \in held
           /\ count'=count+1 /\ mismatch'=(mismatch \/ (Mode=4 /\ primary # 0 /\ i # primary))
           /\ UNCHANGED <<held,primary,out,releases,cancels>>
Next == (\E i \in Ids:Down(i) \/ Up(i) \/ Cancel(i) \/ Move(i)) \/ (~Active /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ ~mismatch /\ (primary=0 \/ primary \in held)
           /\ out=Cardinality(held)+2*(releases+cancels)
====
