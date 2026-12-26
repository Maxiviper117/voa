---- MODULE AndroidOutputLock ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES owner, pc, lib, manifest, key, finalID, finalLib, finalKey, reference
vars == <<owner,pc,lib,manifest,key,finalID,finalLib,finalKey,reference>>
Init == /\ owner=0 /\ pc= << 0,0 >> /\ lib=0 /\ manifest=0
        /\ key=1 /\ finalID=0 /\ finalLib=0 /\ finalKey=1 /\ reference=0
Acquire == \E i \in 1..2:
            /\ pc[i]=0 /\ (owner=0 \/ Mode=1)
            /\ owner'=i /\ pc'=[pc EXCEPT ![i]=1]
            /\ UNCHANGED <<lib,manifest,key,finalID,finalLib,finalKey,reference>>
Build == \E i \in 1..2:
          /\ pc[i]=1 /\ (owner=i \/ Mode=1)
          /\ lib'=i /\ pc'=[pc EXCEPT ![i]=2]
          /\ owner'=IF Mode=2 THEN 0 ELSE owner
          /\ UNCHANGED <<manifest,key,finalID,finalLib,finalKey,reference>>
Verify == \E i \in 1..2:
           /\ pc[i]=2 /\ (owner=i \/ Mode=1 \/ Mode=2)
           /\ manifest'=i /\ pc'=[pc EXCEPT ![i]=3]
           /\ key'=IF Mode=5 THEN 2 ELSE key
           /\ UNCHANGED <<owner,lib,finalID,finalLib,finalKey,reference>>
Publish == \E i \in 1..2:
            /\ (pc[i]=3 \/ (Mode=3 /\ pc[i]=2))
            /\ (owner=i \/ Mode=1 \/ Mode=2)
            /\ finalID'=manifest /\ finalLib'=lib /\ finalKey'=key
            /\ reference'=i /\ pc'=[pc EXCEPT ![i]=4] /\ owner'=0
            /\ UNCHANGED <<lib,manifest,key>>
Fail == \E i \in 1..2:
         /\ pc[i] \in 1..3 /\ (owner=i \/ Mode=1 \/ Mode=2)
         /\ pc'=[pc EXCEPT ![i]=4] /\ owner'=0
         /\ finalID'=IF Mode=4 THEN i ELSE finalID
         /\ UNCHANGED <<lib,manifest,key,finalLib,finalKey,reference>>
Next == Acquire \/ Build \/ Verify \/ Publish \/ Fail \/ (pc= << 4,4 >> /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ finalID=reference /\ finalLib=reference /\ finalKey=1 /\ key=1
           /\ \A i \in 1..2: (pc[i] \in 1..3 => owner=i)
====
