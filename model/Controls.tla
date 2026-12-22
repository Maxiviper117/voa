---- MODULE Controls ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES focus,modal,disabled,checked,good
vars == <<focus,modal,disabled,checked,good>>
Init ==
 /\ focus=1
 /\ modal=FALSE
 /\ disabled=FALSE
 /\ checked=FALSE
 /\ good=TRUE
Tab ==
 /\ focus'=IF modal THEN 2 ELSE 1
 /\ UNCHANGED <<modal,disabled,checked,good>>
Open ==
 /\ ~modal
 /\ modal'=TRUE
 /\ focus'=2
 /\ UNCHANGED <<disabled,checked,good>>
Close ==
 /\ modal
 /\ modal'=FALSE
 /\ focus'=1
 /\ UNCHANGED <<disabled,checked,good>>
Disable ==
 /\ disabled'=~disabled
 /\ UNCHANGED <<focus,modal,checked,good>>
External ==
 /\ checked'=~checked
 /\ UNCHANGED <<focus,modal,disabled,good>>
Normal ==
 /\ (disabled=FALSE \/ Mode=1)
 /\ (modal=FALSE \/ Mode=2)
 /\ checked'=~checked
 /\ good'=(disabled=FALSE /\ modal=FALSE)
 /\ UNCHANGED <<focus,modal,disabled>>
Repeat ==
 /\ Mode=3
 /\ ~disabled
 /\ ~modal
 /\ checked'=~checked
 /\ good'=FALSE
 /\ UNCHANGED <<focus,modal,disabled>>
Next == Tab \/ Open \/ Close \/ Disable \/ External \/ Normal \/ Repeat
Spec == Init /\ [][Next]_vars
Safety == good /\ (modal => focus=2)
====
