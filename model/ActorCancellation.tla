---- MODULE ActorCancellation ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES parent,worker,phase,late
vars == <<parent,worker,phase,late>>
Init == /\ parent=TRUE /\ worker=TRUE /\ phase="idle" /\ late=FALSE
Start == /\ parent /\ phase="idle" /\ phase'="stage"
         /\ UNCHANGED <<parent,worker,late>>
Stop == /\ parent /\ parent'=FALSE
        /\ UNCHANGED <<worker,phase,late>>
Propagate == /\ ~parent /\ worker /\ worker'=FALSE
             /\ UNCHANGED <<parent,phase,late>>
Publish == /\ phase="stage" /\ (IF Mode=1 THEN worker ELSE parent)
           /\ phase'="committed" /\ late'=~parent
           /\ UNCHANGED <<parent,worker>>
Abort == /\ phase="stage" /\ ~parent /\ phase'="aborted"
         /\ UNCHANGED <<parent,worker,late>>
Next == Start \/ Stop \/ Propagate \/ Publish \/ Abort \/
        ((phase="committed" \/ phase="aborted" \/ (~parent /\ phase="idle")) /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == ~late
====
