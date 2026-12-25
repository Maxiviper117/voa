---- MODULE PortableIME ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES value, caret, gen, writes, expected, rejected
vars == <<value,caret,gen,writes,expected,rejected>>
(* Finite document: one astral scalar occupies UTF-16 offsets 1 and 2 in
   the inserted string; 2 is the deliberately invalid half-pair boundary. *)
Init == /\ value=1 /\ caret=0 /\ gen=1 /\ writes=0 /\ expected=0 /\ rejected=FALSE
Edit == /\ writes<3 /\ expected<3 /\ gen<3
        /\ \E present,empty,approved,current,context,needsContext \in BOOLEAN, offset \in 0..4:
             LET validOffset == offset#2
                 allowed == ~needsContext \/ context
                 accepted == present /\ approved /\ current /\ allowed /\ validOffset
                 mutate == (Mode=1 /\ present /\ approved /\ current /\ allowed /\ ~validOffset) \/
                           (Mode=2 /\ ~present /\ empty /\ approved /\ current /\ allowed /\ validOffset) \/
                           (Mode=3 /\ present /\ ~approved /\ current /\ allowed /\ validOffset) \/
                           (Mode=4 /\ present /\ approved /\ ~current /\ allowed /\ validOffset) \/
                           (Mode=5 /\ present /\ approved /\ current /\ ~allowed /\ validOffset)
             IN /\ writes'=IF accepted \/ mutate THEN writes+1 ELSE writes
                /\ expected'=IF accepted THEN expected+1 ELSE expected
                /\ value'=IF accepted \/ mutate THEN (IF empty THEN 0 ELSE 2) ELSE value
                /\ caret'=IF accepted \/ mutate THEN (IF empty THEN 0 ELSE offset) ELSE caret
                /\ rejected'=(present /\ ~accepted)
                /\ gen'=IF present /\ current /\ ~accepted THEN gen+1 ELSE gen
Next == Edit \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars
Correct == /\ writes=expected /\ caret#2
====
