---- MODULE AndroidFont ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
\* Each identity includes face, size and phase. 1..4 differ in only one field.
Keys == 1..4
VARIABLES entries,retained,drawn,wanted,failed,steps
vars == <<entries,retained,drawn,wanted,failed,steps>>
Init == /\ entries={} /\ retained={} /\ drawn=0 /\ wanted=0
        /\ failed=FALSE /\ steps=0
Load == /\ steps<7
        /\ \E k \in Keys, ok \in BOOLEAN:
           LET entry == IF Mode=1 /\ k=2 THEN 1
                        ELSE IF Mode=2 /\ k=3 THEN 1
                        ELSE IF Mode=3 /\ k=4 THEN 1 ELSE k
               valid == ok \/ Mode=4
           IN /\ entries'=IF valid THEN (IF Cardinality(entries)=2 THEN {<<k,entry>>} ELSE entries \cup {<<k,entry>>}) ELSE entries
              /\ failed'=~ok /\ valid
              /\ steps'=steps+1
              /\ UNCHANGED <<retained,drawn,wanted>>
Evict == /\ steps<7 /\ entries#{} /\ entries'={}
         /\ retained'=IF Mode=5 THEN {} ELSE retained
         /\ steps'=steps+1 /\ UNCHANGED <<drawn,wanted,failed>>
Read == /\ steps<7
        /\ \E pair \in entries:
          /\ wanted'=pair[1] /\ drawn'=pair[2]
          /\ retained'=retained \cup {pair}
          /\ steps'=steps+1 /\ UNCHANGED <<entries,failed>>
Next == Load \/ Read \/ Evict \/ (steps=7 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ \A pair \in entries \cup retained: pair[1]=pair[2]
           /\ (drawn=0 \/ (drawn=wanted /\ <<wanted,drawn>> \in retained))
           /\ Cardinality(entries)<=2
           /\ ~failed
====
