---- MODULE AndroidBundledFonts ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES registry,refRegistry,frozen,snapshot,admitted,refAdmitted,steps
vars == <<registry,refRegistry,frozen,snapshot,admitted,refAdmitted,steps>>
Init == /\ registry={} /\ refRegistry={} /\ frozen=FALSE
        /\ snapshot={} /\ admitted={} /\ refAdmitted={} /\ steps=0
Register == /\ steps<7
            /\ \E id \in 1..3, valid \in BOOLEAN:
                LET good == ~frozen /\ valid /\ id \notin refRegistry /\ Cardinality(refRegistry)<2
                    accept == (~frozen \/ Mode=1) /\ (valid \/ Mode=2) /\ id \notin registry /\ (Cardinality(registry)<2 \/ Mode=3)
                IN /\ registry'=IF accept THEN registry \cup {id} ELSE registry
                   /\ refRegistry'=IF good THEN refRegistry \cup {id} ELSE refRegistry
            /\ steps'=steps+1 /\ UNCHANGED <<frozen,snapshot,admitted,refAdmitted>>
Freeze == /\ steps<7 /\ ~frozen /\ frozen'=TRUE /\ snapshot'=registry
          /\ steps'=steps+1 /\ UNCHANGED <<registry,refRegistry,admitted,refAdmitted>>
Install == /\ steps<7 /\ frozen
           /\ \E good \in BOOLEAN:
               /\ admitted'=IF good THEN snapshot ELSE IF Mode=4 THEN snapshot ELSE {}
               /\ refAdmitted'=IF good THEN snapshot ELSE {}
           /\ steps'=steps+1 /\ UNCHANGED <<registry,refRegistry,frozen,snapshot>>
Next == Register \/ Freeze \/ Install \/ (steps=7 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ registry=refRegistry /\ (frozen => snapshot=registry)
           /\ admitted=refAdmitted /\ admitted \subseteq snapshot
====
