---- MODULE IMEComposition ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES gen, active, serial, allowed, preedit, writes, expectedWrites
vars == <<gen,active,serial,allowed,preedit,writes,expectedWrites>>
Init == /\ gen=1 /\ active=TRUE /\ serial=0 /\ allowed=FALSE
        /\ preedit=FALSE /\ writes=0 /\ expectedWrites=0
Focus == /\ ~active /\ gen<3 /\ gen'=gen+1 /\ active'=TRUE /\ serial'=0 /\ preedit'=FALSE
         /\ \E opt \in BOOLEAN: allowed'=opt
         /\ UNCHANGED <<writes,expectedWrites>>
Blur == /\ active /\ active'=FALSE /\ preedit'=FALSE
        /\ UNCHANGED <<gen,serial,allowed,writes,expectedWrites>>
External == /\ active /\ gen<3 /\ gen'=gen+1 /\ serial'=0 /\ preedit'=FALSE
            /\ UNCHANGED <<active,allowed,writes,expectedWrites>>
Batch == /\ active /\ writes<3 /\ expectedWrites<3
         /\ \E g,s \in 1..3, edit,del,approved,draft \in BOOLEAN:
              LET valid == g=gen /\ s>serial
                  permitted == ~del \/ allowed
                  accepted == valid /\ permitted /\ edit /\ approved
                  mutant == (Mode=1 /\ valid /\ ~edit) \/
                            (Mode=2 /\ g#gen /\ edit /\ approved) \/
                            (Mode=3 /\ s<=serial /\ g=gen /\ edit /\ approved) \/
                            (Mode=4 /\ valid /\ del /\ ~allowed /\ edit /\ approved) \/
                            (Mode=5 /\ valid /\ edit /\ ~approved)
              IN /\ writes'=(IF accepted \/ mutant THEN writes+1 ELSE writes)
                 /\ expectedWrites'=(IF accepted THEN expectedWrites+1 ELSE expectedWrites)
                 /\ IF valid THEN
                       IF (~permitted \/ (edit /\ ~approved)) THEN
                          /\ preedit'=FALSE /\ active'=(gen<3)
                          /\ gen'=(IF gen<3 THEN gen+1 ELSE gen) /\ serial'=0
                       ELSE /\ preedit'=draft /\ serial'=s /\ UNCHANGED <<gen,active>>
                    ELSE UNCHANGED <<gen,active,serial,preedit>>
                 /\ UNCHANGED allowed
Next == Focus \/ Blur \/ External \/ Batch \/ (gen=3 /\ ~active /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ writes=expectedWrites /\ (~active => ~preedit)
====
